package service

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	billingcontract "halo-canvas/internal/module/billing/contract"
	contentcontract "halo-canvas/internal/module/content/contract"
	filecontract "halo-canvas/internal/module/file/contract"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	"halo-canvas/internal/module/gateway/provider"
	iamcontract "halo-canvas/internal/module/iam/contract"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/i18n"
	"halo-canvas/internal/shared/uuidv7"
)

var beijingZone = time.FixedZone("CST", 8*3600)

const placeholderSeedKey = "sk-seed-placeholder-configure-in-admin"

type Deps struct {
	Store    Store
	Quotes   QuoteClient
	Vault    *crypto.AESVault
	Cfg      config.Config
	Billing  billingcontract.Service
	Safety   contentcontract.SafetyChecker
	Files    filecontract.Service
	Users    iamcontract.Directory
	Settings systemcontract.SettingsReader
	Audit    systemcontract.AuditRecorder
	Clock    func() time.Time
}

type runtimeHealth struct {
	successCount   int64
	failureCount   int64
	consecFailures int
	avgLatencyMs   int
	cooldownUntil  *time.Time
	keyCursor      uint64
}

type Service struct {
	store    Store
	quotes   QuoteClient
	vault    *crypto.AESVault
	cfg      config.Config
	billing  billingcontract.Service
	safety   contentcontract.SafetyChecker
	files    filecontract.Service
	users    iamcontract.Directory
	settings systemcontract.SettingsReader
	audit    systemcontract.AuditRecorder
	clock    func() time.Time

	mu          sync.RWMutex
	benchmarks  map[string]PublicModelBenchmark
	healthByAcc map[string]*runtimeHealth
	rrCounter   uint64
}

func New(deps Deps) (*Service, error) {
	v := deps.Vault
	if v == nil {
		masterHex := strings.TrimSpace(deps.Cfg.MasterAESKeyHex)
		if masterHex == "" {
			masterHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		}
		var err error
		v, err = crypto.NewAESVaultFromHex(masterHex)
		if err != nil {
			return nil, err
		}
	}
	clk := deps.Clock
	if clk == nil {
		clk = time.Now
	}
	bm := make(map[string]PublicModelBenchmark)
	for _, b := range InitialPublicBenchmarks() {
		bm[strings.ToLower(b.ModelKey)] = b
	}
	return &Service{
		store:       deps.Store,
		quotes:      deps.Quotes,
		vault:       v,
		cfg:         deps.Cfg,
		billing:     deps.Billing,
		safety:      deps.Safety,
		files:       deps.Files,
		users:       deps.Users,
		settings:    deps.Settings,
		audit:       deps.Audit,
		clock:       clk,
		benchmarks:  bm,
		healthByAcc: make(map[string]*runtimeHealth),
	}, nil
}

func (s *Service) now() time.Time {
	return s.clock().UTC()
}

func splitPlainKeys(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ','
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func maskKeyPool(keys []string) string {
	if len(keys) == 0 {
		return "****"
	}
	first := keys[0]
	masked := "****"
	if len(first) > 8 {
		masked = first[:4] + "****" + first[len(first)-4:]
	}
	if len(keys) > 1 {
		return masked + " (共" + strconv.Itoa(len(keys)) + "把轮询)"
	}
	return masked
}

func inferModalityFromProtocol(proto string) string {
	for _, p := range BuiltinProtocols {
		if p.Code == proto {
			return p.Modality
		}
	}
	switch {
	case strings.Contains(proto, "video") || strings.Contains(proto, "seedance"):
		return "video"
	case strings.Contains(proto, "image") || strings.Contains(proto, "flux") || strings.Contains(proto, "wanx"):
		return "image"
	case strings.Contains(proto, "asr") || strings.Contains(proto, "transcri"):
		return "asr"
	case strings.Contains(proto, "suno") || strings.Contains(proto, "music") || strings.Contains(proto, "audio_gen"):
		return "music"
	case strings.Contains(proto, "tts") || strings.Contains(proto, "speech"):
		return "tts"
	default:
		return "text"
	}
}

func (s *Service) applyRuntimeHealth(acc *ProviderAccount, now time.Time) {
	if !acc.IsActive {
		acc.HealthStatus = "disabled"
		return
	}
	s.mu.RLock()
	h := s.healthByAcc[acc.ID]
	s.mu.RUnlock()
	if h != nil {
		acc.SuccessCount = h.successCount
		acc.FailureCount = h.failureCount
		if h.avgLatencyMs > 0 {
			acc.AvgLatencyMs = h.avgLatencyMs
		}
		acc.CooldownUntil = h.cooldownUntil
		if h.cooldownUntil != nil && now.Before(*h.cooldownUntil) {
			acc.HealthStatus = "cooldown"
			return
		}
	}
	acc.HealthStatus = "healthy"
}

func (s *Service) decryptKeyPool(acc ProviderAccount) []string {
	if strings.TrimSpace(acc.EncryptedAPIKey) == "" {
		return nil
	}
	plain, err := s.vault.Decrypt(acc.EncryptedAPIKey)
	if err != nil {
		return nil
	}
	return splitPlainKeys(plain)
}

func (s *Service) pickNextKey(acc ProviderAccount) (string, bool) {
	keys := s.decryptKeyPool(acc)
	if len(keys) == 0 {
		return "", false
	}
	isLive := keys[0] != placeholderSeedKey && strings.HasPrefix(strings.TrimSpace(acc.BaseURL), "http")
	s.mu.Lock()
	h, ok := s.healthByAcc[acc.ID]
	if !ok {
		h = &runtimeHealth{}
		s.healthByAcc[acc.ID] = h
	}
	idx := int(atomic.AddUint64(&h.keyCursor, 1)-1) % len(keys)
	s.mu.Unlock()
	return keys[idx], isLive
}

func (s *Service) GetPricingSyncConfig(ctx context.Context) PricingSyncConfig {
	if cfg, ok := s.store.LoadPricingConfig(ctx); ok {
		if !cfg.GlobalMultiplier.IsPositive() {
			cfg.GlobalMultiplier = dec("2.00")
		}
		if !cfg.UsdToCnyRate.IsPositive() {
			cfg.UsdToCnyRate = dec("7.25")
		}
		if cfg.PriceSource == "" {
			cfg.PriceSource = "hybrid"
		}
		return cfg
	}
	return DefaultPricingSyncConfig()
}

func (s *Service) decorateModel(item ModelCatalogItem, providers []ProviderAccount, pCfg PricingSyncConfig, now time.Time) ModelCatalogItem {
	cp := item
	if NormalizeModality(cp.MediaType) == "text" || cp.PricingRule.Mode == "token" {
		cw := cp.ContextWindowTokens
		if cw <= 0 {
			cw = cp.PricingRule.ContextWindowTokens
		}
		if cw <= 0 {
			cw = DefaultContextWindowTokens
		}
		mo := cp.MaxOutputTokensCap
		if mo <= 0 {
			mo = cp.PricingRule.MaxOutputCap
		}
		if mo <= 0 {
			mo = min(DefaultMaxOutputTokensCap, cw)
		}
		if mo > cw {
			mo = cw
		}
		cp.ContextWindowTokens = cw
		cp.ContextWindow = FormatContextWindow(cw)
		cp.MaxOutputTokensCap = mo
		cp.PricingRule.ContextWindowTokens = cw
		cp.PricingRule.MaxOutputCap = mo
		if cp.ReasoningEffort != "low" && cp.ReasoningEffort != "high" {
			cp.ReasoningEffort = "medium"
		}
		if len(cp.Capabilities.TextCapabilities) == 0 {
			_, inferredCaps := provider.InferModelModalityAndCaps(cp.ModelKey)
			cp.Capabilities.TextCapabilities = inferredCaps
		}
	}
	if cp.RPMLimit <= 0 {
		cp.RPMLimit = 120
	}
	eff := EffectiveModelMultiplier(pCfg, cp)
	if cp.IndependentPricing {
		cp.EffectiveMultiplier = "locked"
	} else {
		cp.EffectiveMultiplier = eff.StringFixed(2)
	}

	bound := make([]BoundChannelBrief, 0, 4)
	activeCnt := 0
	liveCnt := 0
	bestLiveProto := ""
	bestPri := -1 << 30
	bestWeight := -1 << 30

	for i := range providers {
		acc := providers[i]
		if !slices.Contains(acc.SupportedModels, cp.ModelKey) {
			continue
		}
		s.applyRuntimeHealth(&acc, now)
		proto := strings.TrimSpace(acc.Protocol)
		if proto == "" {
			proto = strings.TrimSpace(acc.ProviderCode)
		}
		if acc.IsActive {
			activeCnt++
			keys := s.decryptKeyPool(acc)
			if len(keys) > 0 && keys[0] != placeholderSeedKey && strings.HasPrefix(acc.BaseURL, "http") {
				liveCnt++
				if acc.Priority > bestPri || (acc.Priority == bestPri && acc.Weight > bestWeight) {
					bestPri = acc.Priority
					bestWeight = acc.Weight
					bestLiveProto = proto
				}
			}
		}
		cf := acc.CostFactor
		if !cf.IsPositive() {
			cf = dec("1.00")
		}
		bound = append(bound, BoundChannelBrief{
			ID:           acc.ID,
			Name:         acc.Name,
			Protocol:     proto,
			Priority:     acc.Priority,
			Weight:       acc.Weight,
			CostFactor:   cf,
			HealthStatus: acc.HealthStatus,
		})
	}
	slices.SortFunc(bound, func(a, b BoundChannelBrief) int {
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		return b.Weight - a.Weight
	})
	cp.BoundChannels = bound
	cp.ActiveChannelCount = activeCnt
	cp.HasLiveChannel = liveCnt > 0
	if bestLiveProto != "" {
		cp.ProviderCode = bestLiveProto
		cp.Protocol = bestLiveProto
	} else if len(bound) > 0 {
		if cp.ProviderCode == "" {
			cp.ProviderCode = bound[0].Protocol
		}
		cp.Protocol = bound[0].Protocol
	} else {
		cp.Protocol = cp.ProviderCode
	}
	if strings.TrimSpace(cp.ScriptID) == "" {
		cp.ScriptID = NativeScriptID(cp.Protocol, cp.MediaType)
	}
	return cp
}

// ListClientModels 返回客户端可用模型完整目录（保留 capabilities / script_id / pricing_rule 等全部字段）。
func (s *Service) ListClientModels(ctx context.Context, locale string, userTier int, userPlanCode string) ([]ModelCatalogItem, error) {
	if s.settings != nil && !s.settings.GetSystemSettings(ctx).OfficialChannelEnabled {
		return []ModelCatalogItem{}, nil
	}
	models, err := s.store.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	providers, err := s.store.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	pCfg := s.GetPricingSyncConfig(ctx)
	now := s.now()

	out := make([]ModelCatalogItem, 0, len(models))
	for _, m := range models {
		if !m.IsActive {
			continue
		}
		cp := s.decorateModel(m, providers, pCfg, now)
		if cp.ActiveChannelCount == 0 {
			continue
		}
		cp.DisplayName = i18n.ResolveLocalizedField(cp.DisplayNameI18n, locale, cp.DisplayName)
		cp.LockedByTier = !IsTierAllowed(cp, userTier, userPlanCode)
		out = append(out, cp)
	}
	slices.SortFunc(out, func(a, b ModelCatalogItem) int { return a.SortOrder - b.SortOrder })
	return out, nil
}

// ListModelsForUser 实现 gatewaycontract.Service 接口。
func (s *Service) ListModelsForUser(ctx context.Context, locale string, userTier int, userPlanCode string) ([]gatewaycontract.ModelSummary, error) {
	items, err := s.ListClientModels(ctx, locale, userTier, userPlanCode)
	if err != nil {
		return nil, err
	}
	out := make([]gatewaycontract.ModelSummary, 0, len(items))
	for _, it := range items {
		out = append(out, gatewaycontract.ModelSummary{
			ID:                  it.ID,
			ModelKey:            it.ModelKey,
			DisplayName:         it.DisplayName,
			MediaType:           it.MediaType,
			ProviderCode:        it.ProviderCode,
			Protocol:            it.Protocol,
			ScriptID:            it.ScriptID,
			ContextWindow:       it.ContextWindow,
			ContextWindowTokens: it.ContextWindowTokens,
			MaxOutputTokensCap:  it.MaxOutputTokensCap,
			MinTierLevel:        it.MinTierLevel,
			LockedByTier:        it.LockedByTier,
			HasLiveChannel:      it.HasLiveChannel,
			IndependentPricing:  it.IndependentPricing,
			PricingRule:         it.PricingRule,
		})
	}
	return out, nil
}

func (s *Service) ListModelsAdmin(ctx context.Context, modality string) ([]ModelCatalogItem, error) {
	models, err := s.store.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	providers, err := s.store.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	pCfg := s.GetPricingSyncConfig(ctx)
	now := s.now()
	filterMod := strings.TrimSpace(modality)
	if filterMod != "" {
		filterMod = NormalizeModality(filterMod)
	}

	out := make([]ModelCatalogItem, 0, len(models))
	for _, m := range models {
		if filterMod != "" && NormalizeModality(m.MediaType) != filterMod {
			continue
		}
		out = append(out, s.decorateModel(m, providers, pCfg, now))
	}
	slices.SortFunc(out, func(a, b ModelCatalogItem) int { return a.SortOrder - b.SortOrder })
	return out, nil
}

func (s *Service) GetModel(ctx context.Context, modelKey string) (*ModelCatalogItem, bool) {
	return s.store.GetModel(ctx, strings.TrimSpace(modelKey))
}

func isZeroCapabilities(c ModelCapabilities) bool {
	return len(c.Resolutions) == 0 &&
		len(c.DurationsSec) == 0 &&
		!c.FirstLastFrame &&
		c.MaxRefImages == 0 &&
		len(c.TextCapabilities) == 0
}

func (s *Service) UpsertModel(ctx context.Context, operatorID string, item ModelCatalogItem) (*ModelCatalogItem, error) {
	item.ModelKey = strings.TrimSpace(item.ModelKey)
	if item.ModelKey == "" {
		return nil, errs.BadRequest()
	}
	item.DisplayName = strings.TrimSpace(item.DisplayName)
	item.ScriptID = strings.TrimSpace(item.ScriptID)

	existing, hasExisting := s.store.GetModel(ctx, item.ModelKey)
	if hasExisting && existing != nil {
		item.ID = existing.ID
		if item.MediaType == "" {
			item.MediaType = existing.MediaType
		}
		if item.DisplayName == "" {
			item.DisplayName = existing.DisplayName
		}
		if len(item.DisplayNameI18n) == 0 && len(existing.DisplayNameI18n) > 0 {
			clonedI18n := make(map[string]string, len(existing.DisplayNameI18n))
			for k, v := range existing.DisplayNameI18n {
				clonedI18n[k] = v
			}
			item.DisplayNameI18n = clonedI18n
		}
		if item.DisplayName != "" {
			if item.DisplayNameI18n == nil {
				item.DisplayNameI18n = map[string]string{"zh-CN": item.DisplayName}
			} else if item.DisplayName != existing.DisplayName || strings.TrimSpace(item.DisplayNameI18n["zh-CN"]) == "" {
				item.DisplayNameI18n["zh-CN"] = item.DisplayName
			}
		}
		if item.AllowedPlanCodes == nil && len(existing.AllowedPlanCodes) > 0 {
			item.AllowedPlanCodes = slices.Clone(existing.AllowedPlanCodes)
		}
		if item.CustomMultiplier == nil && existing.CustomMultiplier != nil {
			v := *existing.CustomMultiplier
			item.CustomMultiplier = &v
		}
		if item.ScriptID == "" && strings.TrimSpace(existing.ScriptID) != "" {
			item.ScriptID = strings.TrimSpace(existing.ScriptID)
		}
		if isZeroCapabilities(item.Capabilities) && !isZeroCapabilities(existing.Capabilities) {
			item.Capabilities = existing.Capabilities
		} else {
			if item.Capabilities.Resolutions == nil && len(existing.Capabilities.Resolutions) > 0 {
				item.Capabilities.Resolutions = slices.Clone(existing.Capabilities.Resolutions)
			}
			if item.Capabilities.DurationsSec == nil && len(existing.Capabilities.DurationsSec) > 0 {
				item.Capabilities.DurationsSec = slices.Clone(existing.Capabilities.DurationsSec)
			}
			if item.Capabilities.TextCapabilities == nil && len(existing.Capabilities.TextCapabilities) > 0 {
				item.Capabilities.TextCapabilities = slices.Clone(existing.Capabilities.TextCapabilities)
			}
		}
		if item.SortOrder == 0 {
			item.SortOrder = existing.SortOrder
		}
		if item.ProviderCode == "" {
			item.ProviderCode = existing.ProviderCode
		}
		if item.ContextWindowTokens <= 0 && item.PricingRule.ContextWindowTokens <= 0 && existing.ContextWindowTokens > 0 {
			item.ContextWindowTokens = existing.ContextWindowTokens
		}
		if item.MaxOutputTokensCap <= 0 && item.PricingRule.MaxOutputCap <= 0 && existing.MaxOutputTokensCap > 0 {
			item.MaxOutputTokensCap = existing.MaxOutputTokensCap
		}
		if item.ReasoningEffort == "" && existing.ReasoningEffort != "" {
			item.ReasoningEffort = existing.ReasoningEffort
		}
		if item.RPMLimit <= 0 && existing.RPMLimit > 0 {
			item.RPMLimit = existing.RPMLimit
		}
		if item.IndependentPricing {
			item.PriceSyncSource = "manual_locked"
		} else if item.PriceSyncSource == "" {
			item.PriceSyncSource = existing.PriceSyncSource
		}
	} else {
		if item.ID == "" {
			item.ID = uuidv7.New()
		}
		if item.PriceSyncSource == "" {
			if item.IndependentPricing {
				item.PriceSyncSource = "manual_locked"
			} else {
				item.PriceSyncSource = "manual"
			}
		}
		if item.DisplayName != "" {
			if item.DisplayNameI18n == nil {
				item.DisplayNameI18n = map[string]string{"zh-CN": item.DisplayName}
			} else if strings.TrimSpace(item.DisplayNameI18n["zh-CN"]) == "" {
				item.DisplayNameI18n["zh-CN"] = item.DisplayName
			}
		}
	}

	item.MediaType = NormalizeModality(item.MediaType)
	if item.MediaType == "text" || item.PricingRule.Mode == "token" {
		if item.ContextWindowTokens > 0 {
			item.PricingRule.ContextWindowTokens = item.ContextWindowTokens
		}
		if item.MaxOutputTokensCap > 0 {
			item.PricingRule.MaxOutputCap = item.MaxOutputTokensCap
		}
		cw, mo, err := NormalizeTokenLimits(item.PricingRule.ContextWindowTokens, item.PricingRule.MaxOutputCap)
		if err != nil {
			return nil, err
		}
		item.ContextWindowTokens = cw
		item.ContextWindow = FormatContextWindow(cw)
		item.MaxOutputTokensCap = mo
		item.PricingRule.ContextWindowTokens = cw
		item.PricingRule.MaxOutputCap = mo
		if item.ReasoningEffort != "" && item.ReasoningEffort != "low" && item.ReasoningEffort != "medium" && item.ReasoningEffort != "high" {
			return nil, errs.BadRequest()
		}
		if item.ReasoningEffort == "" {
			item.ReasoningEffort = "medium"
		}
	}
	if item.RPMLimit <= 0 {
		item.RPMLimit = 120
	}
	pCfg := s.GetPricingSyncConfig(ctx)

	if !item.IndependentPricing {
		mult := EffectiveModelMultiplier(pCfg, item)
		item.PricingRule = ApplyMultiplierToRule(item.PricingRule, mult, false)
	}
	normRule, err := NormalizePricingRule(item.PricingRule)
	if err != nil {
		return nil, err
	}
	item.PricingRule = normRule
	now := s.now()
	item.PriceUpdatedAt = &now

	if err := s.store.SaveModel(ctx, item); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "model.upsert", "model", item.ModelKey, map[string]any{
		"independent_pricing": item.IndependentPricing,
		"pricing_mode":        item.PricingRule.Mode,
	})
	providers, _ := s.store.ListProviders(ctx)
	decorated := s.decorateModel(item, providers, pCfg, now)
	return &decorated, nil
}

func (s *Service) DeleteModel(ctx context.Context, operatorID, modelKey string) error {
	mk := strings.TrimSpace(modelKey)
	if _, ok := s.store.GetModel(ctx, mk); !ok {
		return errs.NotFound()
	}
	if err := s.store.DeleteModel(ctx, mk); err != nil {
		return err
	}
	if providers, err := s.store.ListProviders(ctx); err == nil {
		for _, acc := range providers {
			if slices.Contains(acc.SupportedModels, mk) {
				acc.SupportedModels = slices.DeleteFunc(acc.SupportedModels, func(m string) bool { return m == mk })
				delete(acc.ModelMapping, mk)
				_ = s.store.SaveProvider(ctx, acc)
			}
		}
	}
	s.recordAudit(ctx, operatorID, "model.delete", "model", mk, nil)
	return nil
}

// ---------------- Providers & Weighted Priority Routing ----------------

func (s *Service) ListProvidersAdmin(ctx context.Context, modality string) ([]ProviderAccount, error) {
	providers, err := s.store.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	filterMod := strings.TrimSpace(modality)
	if filterMod != "" {
		filterMod = NormalizeModality(filterMod)
	}
	out := make([]ProviderAccount, 0, len(providers))
	for _, acc := range providers {
		if acc.Protocol == "" {
			acc.Protocol = acc.ProviderCode
		}
		if acc.Modality == "" {
			acc.Modality = inferModalityFromProtocol(acc.Protocol)
		}
		if filterMod != "" && NormalizeModality(acc.Modality) != filterMod {
			continue
		}
		if acc.Priority == 0 {
			acc.Priority = 10
		}
		if acc.Weight <= 0 {
			acc.Weight = 100
		}
		if !acc.CostFactor.IsPositive() {
			acc.CostFactor = dec("1.00")
		}
		keys := s.decryptKeyPool(acc)
		acc.KeyCount = max(1, len(keys))
		if len(keys) > 0 && keys[0] != placeholderSeedKey {
			acc.MaskedAPIKey = maskKeyPool(keys)
		} else if acc.MaskedAPIKey == "" {
			acc.MaskedAPIKey = "****"
		}
		s.applyRuntimeHealth(&acc, now)
		out = append(out, acc)
	}
	slices.SortFunc(out, func(a, b ProviderAccount) int {
		if a.Modality != b.Modality {
			return strings.Compare(a.Modality, b.Modality)
		}
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

func (s *Service) UpsertProvider(ctx context.Context, operatorID string, acc ProviderAccount, plainAPIKey string) (*ProviderAccount, error) {
	acc.Name = strings.TrimSpace(acc.Name)
	acc.BaseURL = strings.TrimSpace(acc.BaseURL)
	acc.ProviderCode = strings.TrimSpace(acc.ProviderCode)
	acc.Protocol = strings.TrimSpace(acc.Protocol)
	if acc.ProviderCode == "" && acc.Protocol != "" {
		acc.ProviderCode = acc.Protocol
	}
	if acc.Protocol == "" {
		acc.Protocol = acc.ProviderCode
	}
	if acc.Name == "" || acc.BaseURL == "" || acc.ProviderCode == "" {
		return nil, errs.BadRequest()
	}
	if acc.Modality == "" {
		acc.Modality = inferModalityFromProtocol(acc.Protocol)
	} else {
		acc.Modality = NormalizeModality(acc.Modality)
	}
	if acc.Priority == 0 {
		acc.Priority = 10
	}
	if acc.Weight <= 0 {
		acc.Weight = 100
	}
	if acc.QPSLimit <= 0 {
		acc.QPSLimit = 20
	}
	if !acc.CostFactor.IsPositive() {
		acc.CostFactor = dec("1.00")
	}
	if acc.ModelMapping == nil {
		acc.ModelMapping = map[string]string{}
	}

	var existing *ProviderAccount
	if acc.ID != "" {
		if ex, ok := s.store.GetProvider(ctx, acc.ID); ok {
			existing = ex
		}
	} else {
		acc.ID = uuidv7.New()
	}

	trimmedPlain := strings.TrimSpace(plainAPIKey)
	if trimmedPlain != "" {
		keys := splitPlainKeys(trimmedPlain)
		if len(keys) == 0 {
			return nil, errs.BadRequest()
		}
		enc, err := s.vault.Encrypt(strings.Join(keys, "\n"))
		if err != nil {
			return nil, err
		}
		acc.EncryptedAPIKey = enc
		acc.KeyCount = len(keys)
		acc.MaskedAPIKey = maskKeyPool(keys)
	} else if existing != nil {
		acc.EncryptedAPIKey = existing.EncryptedAPIKey
		keys := s.decryptKeyPool(*existing)
		acc.KeyCount = max(1, len(keys))
		acc.MaskedAPIKey = maskKeyPool(keys)
	} else {
		return nil, errs.BadRequest()
	}

	if err := s.store.SaveProvider(ctx, acc); err != nil {
		return nil, err
	}

	// 自动为该渠道支持的模型补齐模型目录记录
	pCfg := s.GetPricingSyncConfig(ctx)
	now := s.now()
	for _, mk := range acc.SupportedModels {
		cleanMK := strings.TrimSpace(mk)
		if cleanMK == "" {
			continue
		}
		if _, exists := s.store.GetModel(ctx, cleanMK); exists {
			continue
		}
		autoItem := s.buildAutoModelFromBenchmark(cleanMK, acc, pCfg, now)
		_ = s.store.SaveModel(ctx, autoItem)
	}

	s.applyRuntimeHealth(&acc, now)
	s.recordAudit(ctx, operatorID, "provider.upsert", "provider", acc.ID, map[string]any{
		"name":     acc.Name,
		"protocol": acc.ProviderCode,
	})
	return &acc, nil
}

func (s *Service) buildAutoModelFromBenchmark(modelKey string, acc ProviderAccount, pCfg PricingSyncConfig, now time.Time) ModelCatalogItem {
	mod := NormalizeModality(acc.Modality)
	mult := pCfg.MultiplierForModality(mod)
	if b, ok := s.findBenchmark(modelKey); ok {
		rule := MergeBenchmarkIntoRule(gatewaycontract.PricingRule{Mode: b.PricingMode}, b, mult, false)
		return ModelCatalogItem{
			ID:                      uuidv7.New(),
			ModelKey:                modelKey,
			DisplayName:             b.DisplayName,
			DisplayNameI18n:         map[string]string{"zh-CN": b.DisplayName},
			MediaType:               mod,
			ProviderCode:            acc.ProviderCode,
			Protocol:                acc.ProviderCode,
			ScriptID:                NativeScriptID(acc.ProviderCode, mod),
			PricingRule:             rule,
			FollowDefaultMultiplier: true,
			PriceSyncSource:         b.Source,
			PriceUpdatedAt:          &now,
			SortOrder:               100,
			IsActive:                true,
		}
	}
	defaultRule := gatewaycontract.PricingRule{
		Mode:              "fixed",
		BasePriceYuan:     dec("0.10"),
		UpstreamCostYuan:  dec("0.05"),
		FallbackPriceYuan: dec("0.02"),
	}
	if mod == "text" {
		defaultRule = gatewaycontract.PricingRule{
			Mode:                       "token",
			UpstreamInputCostPerMYuan:  dec("1.00"),
			UpstreamOutputCostPerMYuan: dec("4.00"),
			InputPricePerMYuan:         dec("1.00").Mul(mult).Round(4),
			OutputPricePerMYuan:        dec("4.00").Mul(mult).Round(4),
			FallbackPriceYuan:          dec("0.02"),
			BasePriceYuan:              dec("0.02"),
			MaxOutputCap:               8192,
		}
	}
	return ModelCatalogItem{
		ID:                      uuidv7.New(),
		ModelKey:                modelKey,
		DisplayName:             modelKey,
		DisplayNameI18n:         map[string]string{"zh-CN": modelKey},
		MediaType:               mod,
		ProviderCode:            acc.ProviderCode,
		Protocol:                acc.ProviderCode,
		ScriptID:                NativeScriptID(acc.ProviderCode, mod),
		PricingRule:             defaultRule,
		FollowDefaultMultiplier: true,
		PriceSyncSource:         "auto",
		PriceUpdatedAt:          &now,
		SortOrder:               100,
		IsActive:                true,
	}
}

func (s *Service) DeleteProvider(ctx context.Context, operatorID, id string) error {
	cleanID := strings.TrimSpace(id)
	if err := s.store.DeleteProvider(ctx, cleanID); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "provider.delete", "provider", cleanID, nil)
	return nil
}

func (s *Service) ProbeProvider(ctx context.Context, id string) (*ProviderProbeResult, error) {
	acc, ok := s.store.GetProvider(ctx, strings.TrimSpace(id))
	if !ok {
		return nil, errs.NotFound()
	}
	key, isLive := s.pickNextKey(*acc)
	if !isLive {
		return &ProviderProbeResult{
			ChannelID:   acc.ID,
			ChannelName: acc.Name,
			Protocol:    acc.ProviderCode,
			Reachable:   false,
			LatencyMs:   0,
			StatusText:  "API key placeholder not configured",
		}, nil
	}
	out := provider.ProbeEndpoint(ctx, acc.BaseURL, key, acc.ProviderCode)
	return &ProviderProbeResult{
		ChannelID:   acc.ID,
		ChannelName: acc.Name,
		Protocol:    acc.ProviderCode,
		Reachable:   out.Reachable,
		StatusCode:  out.StatusCode,
		LatencyMs:   out.LatencyMs,
		StatusText:  RedactUpstreamSecrets(out.StatusText),
	}, nil
}

func sameURLHost(a, b string) bool {
	ua, errA := url.Parse(strings.TrimRight(strings.TrimSpace(a), "/"))
	ub, errB := url.Parse(strings.TrimRight(strings.TrimSpace(b), "/"))
	if errA != nil || errB != nil || ua.Hostname() == "" {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}

func (s *Service) resolveDiscoveryTarget(ctx context.Context, in ProviderDiscoveryInput) (protocol, baseURL, apiKey, channelName string, err error) {
	protocol = strings.TrimSpace(in.Protocol)
	baseURL = strings.TrimSpace(in.BaseURL)
	plain := strings.TrimSpace(in.APIKey)
	if strings.TrimSpace(in.ProviderID) != "" {
		acc, ok := s.store.GetProvider(ctx, strings.TrimSpace(in.ProviderID))
		if !ok {
			return "", "", "", "", errs.NotFound()
		}
		channelName = acc.Name
		if protocol == "" {
			protocol = acc.Protocol
			if protocol == "" {
				protocol = acc.ProviderCode
			}
		}
		if baseURL == "" {
			baseURL = acc.BaseURL
		}
		if plain == "" {
			// 禁止将已保存渠道的加密密钥发送到修改后的不同主机（防 SSRF 窃取密钥）
			if !sameURLHost(baseURL, acc.BaseURL) {
				return "", "", "", "", errs.BadRequest()
			}
			key, isLive := s.pickNextKey(*acc)
			if !isLive {
				return "", "", "", "", errs.BadRequest()
			}
			plain = key
		}
	}
	if plain != "" {
		keys := splitPlainKeys(plain)
		if len(keys) > 0 {
			apiKey = keys[0]
		}
	}
	if protocol == "" || baseURL == "" || apiKey == "" {
		return "", "", "", "", errs.BadRequest()
	}
	return protocol, baseURL, apiKey, channelName, nil
}

// DiscoverProviderModels 在线拉取上游网关支持的真实模型列表（编辑渠道时支持复用原加密密钥，新建时使用表单输入密钥）。
func (s *Service) DiscoverProviderModels(ctx context.Context, in ProviderDiscoveryInput) (*ProviderDiscoveryResult, error) {
	proto, baseURL, apiKey, _, err := s.resolveDiscoveryTarget(ctx, in)
	if err != nil {
		return nil, err
	}
	models, status, latency, dErr := provider.DiscoverUpstreamModels(ctx, baseURL, apiKey, proto)
	if dErr != nil {
		return nil, errs.New(errs.CodeUpstreamDiscoveryFailed, 502, map[string]string{"reason": RedactUpstreamSecrets(dErr.Error())})
	}
	items := make([]DiscoveredModelItem, 0, len(models))
	for _, m := range models {
		items = append(items, DiscoveredModelItem{
			ID:           m.ID,
			DisplayName:  m.DisplayName,
			Modality:     m.Modality,
			Capabilities: m.Capabilities,
		})
	}
	return &ProviderDiscoveryResult{
		StatusCode: status,
		LatencyMs:  latency,
		Models:     items,
	}, nil
}

// ProbeProviderConnection 在渠道弹窗内实测连接并在支持 /models 的协议上逐一核验所选模型是否存在。
func (s *Service) ProbeProviderConnection(ctx context.Context, in ProviderDiscoveryInput) (*ProviderProbeResult, error) {
	proto, baseURL, apiKey, chName, err := s.resolveDiscoveryTarget(ctx, in)
	if err != nil {
		return nil, err
	}
	if provider.CanDiscoverModels(proto) {
		models, status, latency, dErr := provider.DiscoverUpstreamModels(ctx, baseURL, apiKey, proto)
		if dErr == nil {
			discoveredSet := make(map[string]bool, len(models))
			for _, m := range models {
				discoveredSet[strings.ToLower(m.ID)] = true
			}
			checks := make([]ProviderModelCheck, 0, len(in.ModelKeys))
			for _, mk := range in.ModelKeys {
				clean := strings.TrimSpace(mk)
				if clean == "" {
					continue
				}
				checks = append(checks, ProviderModelCheck{
					ModelKey: clean,
					Verified: discoveredSet[strings.ToLower(clean)],
				})
			}
			return &ProviderProbeResult{
				ChannelID:       strings.TrimSpace(in.ProviderID),
				ChannelName:     chName,
				Protocol:        proto,
				Reachable:       true,
				StatusCode:      status,
				LatencyMs:       latency,
				StatusText:      fmt.Sprintf("OK (HTTP %d · 发现 %d 个模型)", status, len(models)),
				DiscoveredCount: len(models),
				Checks:          checks,
			}, nil
		}
	}
	out := provider.ProbeEndpoint(ctx, baseURL, apiKey, proto)
	return &ProviderProbeResult{
		ChannelID:   strings.TrimSpace(in.ProviderID),
		ChannelName: chName,
		Protocol:    proto,
		Reachable:   out.Reachable,
		StatusCode:  out.StatusCode,
		LatencyMs:   out.LatencyMs,
		StatusText:  RedactUpstreamSecrets(out.StatusText),
	}, nil
}

func (s *Service) ResolveRoutes(ctx context.Context, modelKey string, allowedProtocols ...string) ([]RouteCandidate, error) {
	mk := strings.TrimSpace(modelKey)
	providers, err := s.store.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	healthy := make([]RouteCandidate, 0, 4)
	cooldownFallback := make([]RouteCandidate, 0, 2)

	for _, acc := range providers {
		if !acc.IsActive || !slices.Contains(acc.SupportedModels, mk) {
			continue
		}
		proto := strings.TrimSpace(acc.Protocol)
		if proto == "" {
			proto = strings.TrimSpace(acc.ProviderCode)
		}
		if len(allowedProtocols) > 0 && !slices.Contains(allowedProtocols, proto) {
			continue
		}
		key, isLive := s.pickNextKey(acc)
		if !isLive {
			continue
		}
		upModel := mk
		if mapped, ok := acc.ModelMapping[mk]; ok && strings.TrimSpace(mapped) != "" {
			upModel = strings.TrimSpace(mapped)
		}
		cf := acc.CostFactor
		if !cf.IsPositive() {
			cf = dec("1.00")
		}
		s.applyRuntimeHealth(&acc, now)
		cand := RouteCandidate{
			ChannelID:       acc.ID,
			ChannelName:     acc.Name,
			Protocol:        proto,
			Priority:        acc.Priority,
			Weight:          max(1, acc.Weight),
			BaseURL:         acc.BaseURL,
			APIKey:          key,
			UpstreamModelID: upModel,
			CostFactor:      cf,
			IsLive:          true,
		}
		if acc.HealthStatus == "cooldown" {
			cooldownFallback = append(cooldownFallback, cand)
		} else {
			healthy = append(healthy, cand)
		}
	}

	sortAndRotateRoutes(healthy, atomic.AddUint64(&s.rrCounter, 1))
	return append(healthy, cooldownFallback...), nil
}

func sortAndRotateRoutes(list []RouteCandidate, seed uint64) {
	if len(list) <= 1 {
		return
	}
	slices.SortFunc(list, func(a, b RouteCandidate) int {
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		return b.Weight - a.Weight
	})
	// Within the top priority tier, rotate starting position weighted by Weight
	topPri := list[0].Priority
	tierEnd := 1
	totalWeight := list[0].Weight
	for tierEnd < len(list) && list[tierEnd].Priority == topPri {
		totalWeight += list[tierEnd].Weight
		tierEnd++
	}
	if tierEnd > 1 && totalWeight > 0 {
		pick := int(seed % uint64(totalWeight))
		accW := 0
		chosen := 0
		for i := 0; i < tierEnd; i++ {
			accW += list[i].Weight
			if pick < accW {
				chosen = i
				break
			}
		}
		if chosen > 0 {
			list[0], list[chosen] = list[chosen], list[0]
		}
	}
}

func (s *Service) ResolveChannelByID(ctx context.Context, channelID string) (*RouteCandidate, bool) {
	acc, ok := s.store.GetProvider(ctx, strings.TrimSpace(channelID))
	if !ok {
		return nil, false
	}
	key, isLive := s.pickNextKey(*acc)
	cf := acc.CostFactor
	if !cf.IsPositive() {
		cf = dec("1.00")
	}
	proto := strings.TrimSpace(acc.Protocol)
	if proto == "" {
		proto = acc.ProviderCode
	}
	return &RouteCandidate{
		ChannelID:   acc.ID,
		ChannelName: acc.Name,
		Protocol:    proto,
		Priority:    acc.Priority,
		Weight:      max(1, acc.Weight),
		BaseURL:     acc.BaseURL,
		APIKey:      key,
		CostFactor:  cf,
		IsLive:      isLive,
	}, true
}

func (s *Service) RecordRouteOutcome(channelID string, succeeded bool, latencyMs int) {
	if channelID == "" {
		return
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.healthByAcc[channelID]
	if !ok {
		h = &runtimeHealth{}
		s.healthByAcc[channelID] = h
	}
	if latencyMs > 0 {
		if h.avgLatencyMs <= 0 {
			h.avgLatencyMs = latencyMs
		} else {
			h.avgLatencyMs = (h.avgLatencyMs*4 + latencyMs) / 5
		}
	}
	if succeeded {
		h.successCount++
		h.consecFailures = 0
		h.cooldownUntil = nil
	} else {
		h.failureCount++
		h.consecFailures++
		if h.consecFailures >= 2 {
			until := now.Add(30 * time.Second)
			h.cooldownUntil = &until
		}
	}
}

// ---------------- External Quote Sync & Lock-Price Governance ----------------

func (s *Service) GetPresets(modality string) PresetsCatalog {
	return GetPresetsCatalog(modality)
}

func (s *Service) ListPublicBenchmarks(modality string) []PublicModelBenchmark {
	s.mu.RLock()
	defer s.mu.RUnlock()
	filterMod := strings.TrimSpace(modality)
	if filterMod != "" {
		filterMod = NormalizeModality(filterMod)
	}
	out := make([]PublicModelBenchmark, 0, len(s.benchmarks))
	for _, b := range s.benchmarks {
		if filterMod != "" && NormalizeModality(b.Modality) != filterMod {
			continue
		}
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b PublicModelBenchmark) int {
		if a.Modality != b.Modality {
			return strings.Compare(a.Modality, b.Modality)
		}
		return strings.Compare(a.ModelKey, b.ModelKey)
	})
	return out
}

func benchmarkMatchesSource(bmSource, requestedSource string) bool {
	req := strings.ToLower(strings.TrimSpace(requestedSource))
	src := strings.ToLower(strings.TrimSpace(bmSource))
	switch req {
	case "", "hybrid", "all":
		return true
	case "models_dev", "models.dev":
		return src == "models.dev" || src == "models_dev"
	case "litellm":
		return src == "litellm"
	case "custom_newapi", "newapi":
		return src == "custom_newapi" || src == "newapi"
	case "builtin_cn_catalog", "builtin":
		return src == "builtin_cn_catalog"
	default:
		return src == req
	}
}

func findBenchmarkInMap(bmMap map[string]PublicModelBenchmark, modelKey string) (PublicModelBenchmark, bool) {
	norm := strings.ToLower(strings.TrimSpace(modelKey))
	if norm == "" || len(bmMap) == 0 {
		return PublicModelBenchmark{}, false
	}
	if b, ok := bmMap[norm]; ok {
		return b, true
	}
	short := norm
	if idx := strings.LastIndex(norm, "/"); idx >= 0 && idx+1 < len(norm) {
		short = norm[idx+1:]
		if b, ok := bmMap[short]; ok {
			return b, true
		}
	}
	for _, b := range bmMap {
		for _, al := range b.Aliases {
			alLow := strings.ToLower(strings.TrimSpace(al))
			if alLow == norm || alLow == short {
				return b, true
			}
		}
	}
	return PublicModelBenchmark{}, false
}

func (s *Service) snapshotScopedBenchmarks(remote []PublicModelBenchmark, requestedSource string) map[string]PublicModelBenchmark {
	s.mu.RLock()
	scoped := make(map[string]PublicModelBenchmark, len(s.benchmarks)+len(remote))
	for k, b := range s.benchmarks {
		if benchmarkMatchesSource(b.Source, requestedSource) {
			scoped[k] = b
		}
	}
	s.mu.RUnlock()
	for _, b := range remote {
		if b.ModelKey != "" && benchmarkMatchesSource(b.Source, requestedSource) {
			scoped[strings.ToLower(b.ModelKey)] = b
		}
	}
	return scoped
}

func (s *Service) findBenchmark(modelKey string) (PublicModelBenchmark, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return findBenchmarkInMap(s.benchmarks, modelKey)
}

func (s *Service) UpdatePricingSyncConfig(ctx context.Context, operatorID string, in PricingSyncConfig, recalculateFollowing bool) (PricingSyncConfig, int, error) {
	cur := s.GetPricingSyncConfig(ctx)
	if in.PriceSource == "" {
		in.PriceSource = cur.PriceSource
	}
	if !in.UsdToCnyRate.IsPositive() {
		in.UsdToCnyRate = cur.UsdToCnyRate
	}
	if !in.GlobalMultiplier.IsPositive() {
		in.GlobalMultiplier = cur.BaseGlobalMultiplier()
	}
	// 允许分类倍率设为 0 以恢复「继承全局倍率」语义；负数则拒绝
	for _, d := range []decimal.Decimal{in.TextMultiplier, in.ImageMultiplier, in.VideoMultiplier, in.TTSMultiplier, in.MusicMultiplier, in.ASRMultiplier} {
		if d.IsNegative() {
			return cur, 0, errs.BadRequest()
		}
	}
	if !in.TTSMultiplier.IsPositive() && in.AudioMultiplier.IsPositive() {
		in.TTSMultiplier = in.AudioMultiplier
	}
	in.AudioMultiplier = in.TTSMultiplier
	in.LastSyncedAt = cur.LastSyncedAt
	in.LastSyncedCount = cur.LastSyncedCount
	in.LastSyncMessage = cur.LastSyncMessage

	if err := s.store.SavePricingConfig(ctx, in); err != nil {
		return cur, 0, err
	}

	updated := 0
	if recalculateFollowing {
		models, err := s.store.ListModels(ctx)
		if err == nil {
			now := s.now()
			for _, m := range models {
				if m.IndependentPricing || !m.FollowDefaultMultiplier {
					continue
				}
				mult := in.MultiplierForModality(m.MediaType)
				m.PricingRule = ApplyMultiplierToRule(m.PricingRule, mult, false)
				m.PriceUpdatedAt = &now
				if s.store.SaveModel(ctx, m) == nil {
					updated++
				}
			}
		}
	}
	s.recordAudit(ctx, operatorID, "pricing_config.update", "pricing_config", in.PriceSource, map[string]any{
		"global_multiplier": in.GlobalMultiplier.StringFixed(2),
		"updated_models":    updated,
	})
	return in, updated, nil
}

func (s *Service) fetchRemoteBenchmarks(ctx context.Context, pCfg PricingSyncConfig) []PublicModelBenchmark {
	if s.quotes == nil {
		return nil
	}
	remote, err := s.quotes.FetchBenchmarks(ctx, pCfg.PriceSource, pCfg.CustomPricingURL, pCfg.UsdToCnyRate)
	if err != nil || len(remote) == 0 {
		return nil
	}
	return remote
}

func (s *Service) refreshRemoteBenchmarks(ctx context.Context, pCfg PricingSyncConfig) ([]PublicModelBenchmark, int) {
	remote := s.fetchRemoteBenchmarks(ctx, pCfg)
	if len(remote) == 0 {
		return nil, 0
	}
	s.mu.Lock()
	for _, b := range remote {
		if b.ModelKey != "" {
			s.benchmarks[strings.ToLower(b.ModelKey)] = b
		}
	}
	s.mu.Unlock()
	return remote, len(remote)
}

func (s *Service) PreviewPublicPriceSync(ctx context.Context, refreshRemote bool) (*PricingSyncPreview, error) {
	return s.PreviewPublicPriceSyncWithOverride(ctx, PriceSyncOverrideInput{RefreshRemote: refreshRemote})
}

func (s *Service) PreviewPublicPriceSyncWithOverride(ctx context.Context, override PriceSyncOverrideInput) (*PricingSyncPreview, error) {
	pCfg := s.GetPricingSyncConfig(ctx)
	if strings.TrimSpace(override.PriceSource) != "" {
		pCfg.PriceSource = strings.TrimSpace(override.PriceSource)
	}
	if strings.TrimSpace(override.CustomPricingURL) != "" {
		pCfg.CustomPricingURL = strings.TrimSpace(override.CustomPricingURL)
	}
	if override.UsdToCnyRate.IsPositive() {
		pCfg.UsdToCnyRate = override.UsdToCnyRate
	}
	var remote []PublicModelBenchmark
	if override.RefreshRemote || strings.TrimSpace(override.PriceSource) != "" || strings.TrimSpace(override.CustomPricingURL) != "" || override.UsdToCnyRate.IsPositive() {
		// 预览操作严禁原地覆写 s.benchmarks 全局缓存，仅在本次预览局部快照中合并计算！
		remote = s.fetchRemoteBenchmarks(ctx, pCfg)
	}
	remoteCount := len(remote)
	scopedBM := s.snapshotScopedBenchmarks(remote, pCfg.PriceSource)
	totalBM := len(scopedBM)

	models, err := s.store.ListModels(ctx)
	if err != nil {
		return nil, err
	}

	filterMod := strings.TrimSpace(override.Modality)
	if filterMod != "" && filterMod != "all" {
		filterMod = NormalizeModality(filterMod)
	} else {
		filterMod = ""
	}

	diffs := make([]ModelPriceDiff, 0, len(models))
	skippedKeys := make([]string, 0, 8)
	conflicts := 0
	unchanged := 0
	unmatched := 0

	for _, m := range models {
		if filterMod != "" && NormalizeModality(m.MediaType) != filterMod {
			continue
		}
		b, found := findBenchmarkInMap(scopedBM, m.ModelKey)
		if !found {
			unmatched++
			skippedKeys = append(skippedKeys, m.ModelKey)
			continue
		}
		mult := EffectiveModelMultiplier(pCfg, m)
		newRule := MergeBenchmarkIntoRule(m.PricingRule, b, mult, m.IndependentPricing)
		oldCost, oldSale := SummarizeRuleCostAndSale(m.PricingRule)
		newCost, newSale := SummarizeRuleCostAndSale(newRule)
		if oldCost == newCost && oldSale == newSale {
			unchanged++
			continue
		}
		hasConflict := m.IndependentPricing
		reason := ""
		if hasConflict {
			conflicts++
			reason = "已开启独立锁价：同步仅更新上游采购成本，保留人工锁定销售单价"
		}
		appliedMult := mult.StringFixed(2)
		if m.IndependentPricing {
			appliedMult = "locked"
		}
		diffs = append(diffs, ModelPriceDiff{
			ModelKey:           m.ModelKey,
			DisplayName:        m.DisplayName,
			MediaType:          m.MediaType,
			PricingMode:        newRule.Mode,
			BenchmarkSource:    b.Source,
			AppliedMultiplier:  appliedMult,
			IndependentPricing: m.IndependentPricing,
			HasConflict:        hasConflict,
			ConflictReason:     reason,
			OldCostSummary:     oldCost,
			OldPriceSummary:    oldSale,
			NewCostSummary:     newCost,
			NewPriceSummary:    newSale,
			OldRule:            m.PricingRule,
			NewRule:            newRule,
		})
	}

	return &PricingSyncPreview{
		Diffs:            diffs,
		SkippedKeys:      skippedKeys,
		ConflictCount:    conflicts,
		UnchangedCount:   unchanged,
		UnmatchedCount:   unmatched,
		RemoteBenchmarks: remoteCount,
		TotalBenchmarks:  totalBM,
		SourceUsed:       pCfg.PriceSource,
		UsdToCnyRate:     pCfg.UsdToCnyRate.StringFixed(2),
		PreviewedAt:      s.now(),
	}, nil
}

func (s *Service) ApplyPublicPriceSync(ctx context.Context, operatorID string, selectedModelKeys []string) (*PricingSyncResult, error) {
	return s.ApplyPublicPriceSyncWithOptions(ctx, operatorID, selectedModelKeys, false)
}

func (s *Service) ApplyPublicPriceSyncWithOptions(ctx context.Context, operatorID string, selectedModelKeys []string, forceOverrideConflicts bool) (*PricingSyncResult, error) {
	return s.ApplyPublicPriceSyncWithOverride(ctx, operatorID, selectedModelKeys, forceOverrideConflicts, PriceSyncOverrideInput{})
}

func (s *Service) ApplyPublicPriceSyncWithOverride(ctx context.Context, operatorID string, selectedModelKeys []string, forceOverrideConflicts bool, override PriceSyncOverrideInput) (*PricingSyncResult, error) {
	pCfg := s.GetPricingSyncConfig(ctx)
	cfgChanged := false
	if strings.TrimSpace(override.PriceSource) != "" && override.PriceSource != pCfg.PriceSource {
		pCfg.PriceSource = strings.TrimSpace(override.PriceSource)
		cfgChanged = true
	}
	if strings.TrimSpace(override.CustomPricingURL) != "" && override.CustomPricingURL != pCfg.CustomPricingURL {
		pCfg.CustomPricingURL = strings.TrimSpace(override.CustomPricingURL)
		cfgChanged = true
	}
	if override.UsdToCnyRate.IsPositive() && !override.UsdToCnyRate.Equal(pCfg.UsdToCnyRate) {
		pCfg.UsdToCnyRate = override.UsdToCnyRate
		cfgChanged = true
	}
	var remote []PublicModelBenchmark
	remoteCount := 0
	srcLow := strings.ToLower(strings.TrimSpace(pCfg.PriceSource))
	if cfgChanged || override.RefreshRemote || srcLow == "custom_newapi" || srcLow == "newapi" {
		remote, remoteCount = s.refreshRemoteBenchmarks(ctx, pCfg)
	}
	scopedBM := s.snapshotScopedBenchmarks(remote, pCfg.PriceSource)
	totalBM := len(scopedBM)

	models, err := s.store.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	allowAll := len(selectedModelKeys) == 0
	selected := make(map[string]bool, len(selectedModelKeys))
	for _, k := range selectedModelKeys {
		selected[strings.TrimSpace(k)] = true
	}

	filterMod := strings.TrimSpace(override.Modality)
	if filterMod != "" && filterMod != "all" {
		filterMod = NormalizeModality(filterMod)
	} else {
		filterMod = ""
	}

	now := s.now()
	updated := 0
	for _, m := range models {
		if !allowAll && !selected[m.ModelKey] {
			continue
		}
		if filterMod != "" && NormalizeModality(m.MediaType) != filterMod {
			continue
		}
		b, found := findBenchmarkInMap(scopedBM, m.ModelKey)
		if !found {
			continue
		}
		keepSaleLocked := m.IndependentPricing && !forceOverrideConflicts
		mult := EffectiveModelMultiplier(pCfg, m)
		m.PricingRule = MergeBenchmarkIntoRule(m.PricingRule, b, mult, keepSaleLocked)
		if !keepSaleLocked {
			m.PriceSyncSource = b.Source
		}
		m.PriceUpdatedAt = &now
		if s.store.SaveModel(ctx, m) == nil {
			updated++
		}
	}

	pCfg.LastSyncedAt = &now
	pCfg.LastSyncedCount = updated
	pCfg.LastSyncMessage = fmt.Sprintf("已同步 %d 个模型报价（锁价模型仅更新成本）", updated)
	_ = s.store.SavePricingConfig(ctx, pCfg)

	s.recordAudit(ctx, operatorID, "pricing_sync.apply", "pricing_config", pCfg.PriceSource, map[string]any{
		"updated_models": updated,
	})
	return &PricingSyncResult{
		UpdatedModels:    updated,
		RemoteBenchmarks: remoteCount,
		TotalBenchmarks:  totalBM,
		SourceUsed:       pCfg.PriceSource,
		SyncedAt:         now,
		Message:          pCfg.LastSyncMessage,
	}, nil
}

// ---------------- Dashboard Stats ----------------

func (s *Service) DashboardStats(ctx context.Context, days int) (*gatewaycontract.GatewayStats, error) {
	if days <= 0 {
		days = 7
	}
	now := s.now().In(beijingZone)
	todayKey := now.Format("2006-01-02")
	daily := make(map[string]gatewaycontract.DailyCallStat, days)
	for i := days - 1; i >= 0; i-- {
		daily[now.AddDate(0, 0, -i).Format("2006-01-02")] = gatewaycontract.DailyCallStat{
			SaleYuan: decimal.Zero,
			CostYuan: decimal.Zero,
		}
	}

	calls, err := s.store.ListCalls(ctx, "", "", 5000)
	if err != nil {
		return nil, err
	}
	modMap := make(map[string]*gatewaycontract.ModalityStat)
	totalSale := decimal.Zero
	totalCost := decimal.Zero
	callsToday := 0
	succeeded := 0

	for _, c := range calls {
		dayKey := c.CreatedAt.In(beijingZone).Format("2006-01-02")
		if dayKey == todayKey {
			callsToday++
		}
		if c.Status == "succeeded" {
			succeeded++
		}
		totalSale = totalSale.Add(c.SettledYuan)
		totalCost = totalCost.Add(c.CostYuan)

		if ds, exists := daily[dayKey]; exists {
			ds.Calls++
			ds.SaleYuan = ds.SaleYuan.Add(c.SettledYuan)
			ds.CostYuan = ds.CostYuan.Add(c.CostYuan)
			daily[dayKey] = ds
		}
		mod := NormalizeModality(c.MediaType)
		ms, ok := modMap[mod]
		if !ok {
			ms = &gatewaycontract.ModalityStat{
				MediaType: mod,
				SaleYuan:  decimal.Zero,
				CostYuan:  decimal.Zero,
			}
			modMap[mod] = ms
		}
		ms.Calls++
		ms.SaleYuan = ms.SaleYuan.Add(c.SettledYuan)
		ms.CostYuan = ms.CostYuan.Add(c.CostYuan)
	}

	byMod := make([]gatewaycontract.ModalityStat, 0, len(modMap))
	for _, ms := range modMap {
		byMod = append(byMod, *ms)
	}
	slices.SortFunc(byMod, func(a, b gatewaycontract.ModalityStat) int { return b.Calls - a.Calls })

	providers, _ := s.ListProvidersAdmin(ctx, "")
	health := make([]gatewaycontract.ProviderHealth, 0, len(providers))
	for _, p := range providers {
		errPct := "0.0%"
		tot := p.SuccessCount + p.FailureCount
		if tot > 0 {
			pct := decimal.NewFromInt(p.FailureCount*100).DivRound(decimal.NewFromInt(tot), 1)
			errPct = pct.StringFixed(1) + "%"
		}
		health = append(health, gatewaycontract.ProviderHealth{
			ProviderCode: p.Name + " (" + p.ProviderCode + ")",
			AvgLatencyMs: p.AvgLatencyMs,
			ErrorRatePct: errPct,
			Status:       p.HealthStatus,
		})
	}

	return &gatewaycontract.GatewayStats{
		CallsTotal:     len(calls),
		CallsToday:     callsToday,
		SucceededTotal: succeeded,
		TotalSaleYuan:  totalSale.Round(6),
		TotalCostYuan:  totalCost.Round(6),
		DailyCalls:     daily,
		ByModality:     byMod,
		ProviderHealth: health,
	}, nil
}

func (s *Service) recordAudit(ctx context.Context, operatorID, action, targetType, targetID string, detail map[string]any) {
	if s.audit == nil || strings.TrimSpace(operatorID) == "" {
		return
	}
	phone := ""
	if s.users != nil {
		if u, err := s.users.FindUser(ctx, operatorID); err == nil && u != nil {
			phone = u.Phone
		}
	}
	s.audit.RecordAudit(ctx, operatorID, phone, action, targetType, targetID, "", detail)
}
