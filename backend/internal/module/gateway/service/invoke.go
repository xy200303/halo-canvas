package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	billingcontract "halo-canvas/internal/module/billing/contract"
	filecontract "halo-canvas/internal/module/file/contract"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/netguard"
	"halo-canvas/internal/shared/tokencount"
	"halo-canvas/internal/shared/uuidv7"
)

const maxAsyncVideoTaskAge = 3 * time.Hour

var (
	reBearerToken = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._\-+/=]{6,}`)
	reSKToken     = regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{6,}`)
	reGoogleKey   = regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{10,}`)
	reAPIKeyKV    = regexp.MustCompile(`(?i)(api[_-]?key|x-api-key|x-goog-api-key)\s*([:=])\s*["']?[A-Za-z0-9._\-]{8,}["']?`)
)

// RedactUpstreamSecrets 将上游错误文本或日志中可能回显的 Bearer / sk-* / API Key 凭据统一脱敏。
func RedactUpstreamSecrets(raw string) string {
	if raw == "" {
		return ""
	}
	s := reBearerToken.ReplaceAllString(raw, "Bearer [REDACTED]")
	s = reSKToken.ReplaceAllString(s, "sk-[REDACTED]")
	s = reGoogleKey.ReplaceAllString(s, "AIza[REDACTED]")
	s = reAPIKeyKV.ReplaceAllString(s, "$1$2[REDACTED]")
	return s
}

func redactAttempts(attempts []RouteAttempt) []RouteAttempt {
	if len(attempts) == 0 {
		return attempts
	}
	out := make([]RouteAttempt, len(attempts))
	for i, a := range attempts {
		a.Error = RedactUpstreamSecrets(a.Error)
		out[i] = a
	}
	return out
}

func (s *Service) IsAsyncCallExpired(rec ModelCallRecord) bool {
	return !rec.CreatedAt.IsZero() && s.now().Sub(rec.CreatedAt) > maxAsyncVideoTaskAge
}

type ReserveCallInput struct {
	UserID           string
	UserPhone        string
	RequestID        string
	ModelKey         string
	MediaType        string
	AllowedProtocols []string
	PromptForSafety  string
	FullPrompt       string
	ToolsPayload     any
	ImageCount       int
	Resolution       string
	DurationSec      int
	MaxTokens        int
	Units            decimal.Decimal
}

// EstimatePromptTokens 使用离线 tiktoken (o200k_base) 计算提示词、工具定义与多模态图片的真实输入 Token 预估值。
func EstimatePromptTokens(fullPrompt string, toolsPayload any, imageCount int) int {
	tokens := 64 + tokencount.Text(fullPrompt)
	if toolsPayload != nil {
		tokens += tokencount.JSON(toolsPayload)
	}
	if imageCount > 0 {
		tokens += imageCount * 768
	}
	return max(64, tokens)
}

type PreparedCall struct {
	CallID           string
	HoldID           string
	UserID           string
	UserPhone        string
	ModelKey         string
	MediaType        string
	PricingMode      string
	DiscountRate     string
	ReservedYuan     decimal.Decimal
	ClampedMaxTokens int
	Snapshot         billingcontract.PriceSnapshot
	Routes           []RouteCandidate
}

// PrepareCall 串行执行：内容安全前置拦截 -> 会员档位/折扣读取 -> 可用上游渠道筛选 -> 构建冻结价格快照 -> PreCharge 预冻结 -> BeginDispatch 认领一次性发送权。
func (s *Service) PrepareCall(ctx context.Context, in ReserveCallInput) (*PreparedCall, error) {
	uid := strings.TrimSpace(in.UserID)
	mk := strings.TrimSpace(in.ModelKey)
	if uid == "" || mk == "" {
		return nil, errs.BadRequest()
	}

	if s.safety != nil && strings.TrimSpace(in.PromptForSafety) != "" {
		dec, err := s.safety.CheckTextSafety(ctx, uid, in.UserPhone, in.PromptForSafety)
		if err != nil {
			return nil, err
		}
		if dec != nil && !dec.Allowed {
			return nil, errs.Forbidden(errs.CodeModerationBlocked, map[string]string{"reason": dec.Reason})
		}
	}

	item, exists := s.store.GetModel(ctx, mk)
	if exists && !item.IsActive {
		return nil, errs.NotFound()
	}
	if !exists {
		pCfg := s.GetPricingSyncConfig(ctx)
		now := s.now()
		autoItem := ModelCatalogItem{
			ID:        uuidv7.New(),
			ModelKey:  mk,
			MediaType: NormalizeModality(in.MediaType),
			PricingRule: MergeBenchmarkIntoRule(
				ModelCatalogItem{}.PricingRule,
				PublicModelBenchmark{PricingMode: "token", UpstreamInputCostPerMYuan: dec("1.00"), UpstreamOutputCostPerMYuan: dec("4.00")},
				pCfg.MultiplierForModality(in.MediaType),
				false,
			),
			IsActive: true,
		}
		autoItem.PriceUpdatedAt = &now
		item = &autoItem
	}
	mediaType := NormalizeModality(item.MediaType)
	if in.MediaType != "" && item.MediaType == "" {
		mediaType = NormalizeModality(in.MediaType)
	}

	userTier := 0
	planCode := "free"
	discountDec := decimal.NewFromInt(1)
	discountStr := "1.00"
	if s.billing != nil {
		if ent, err := s.billing.GetActiveEntitlement(ctx, uid); err == nil && ent != nil {
			userTier = ent.TierLevel
			planCode = ent.PlanCode
			if d, dErr := decimal.NewFromString(strings.TrimSpace(ent.Entitlements.ModelDiscountRate)); dErr == nil && d.IsPositive() {
				discountDec = d
				discountStr = d.StringFixed(2)
			}
		}
	}

	routes, err := s.ResolveRoutes(ctx, mk, in.AllowedProtocols...)
	if err != nil {
		return nil, err
	}

	costFactor := decimal.NewFromInt(1)
	if len(routes) > 0 && routes[0].CostFactor.IsPositive() {
		costFactor = routes[0].CostFactor
	}

	snap, units, err := BuildPriceSnapshot(*item, in.Resolution, in.DurationSec, in.Units, userTier, planCode, discountDec, costFactor)
	if err != nil {
		return nil, err
	}

	callID := uuidv7.New()
	reqKey := strings.TrimSpace(in.RequestID)
	if reqKey == "" {
		reqKey = callID
	}

	// 若未配置任何真实活渠道，不冻结用户资金，直接返回空 Routes 交由控制器返回标准未配置错误并落审计记录
	if len(routes) == 0 {
		return &PreparedCall{
			CallID:           callID,
			UserID:           uid,
			UserPhone:        in.UserPhone,
			ModelKey:         mk,
			MediaType:        mediaType,
			PricingMode:      item.PricingRule.Mode,
			DiscountRate:     discountStr,
			ReservedYuan:     decimal.Zero,
			ClampedMaxTokens: in.MaxTokens,
			Snapshot:         snap,
			Routes:           nil,
		}, nil
	}

	estPrompt := EstimatePromptTokens(in.FullPrompt, in.ToolsPayload, in.ImageCount)
	reqMaxTokens := in.MaxTokens
	if snap.Unit == "per_1m_tokens" {
		ctxWin := item.ContextWindowTokens
		if ctxWin <= 0 {
			ctxWin = item.PricingRule.ContextWindowTokens
		}
		if ctxWin <= 0 {
			ctxWin = DefaultContextWindowTokens
		}
		modelCap := item.MaxOutputTokensCap
		if modelCap <= 0 {
			modelCap = item.PricingRule.MaxOutputCap
		}
		if modelCap <= 0 {
			modelCap = DefaultMaxOutputTokensCap
		}
		remainingCtx := max(MinMaxOutputTokensCap, ctxWin-estPrompt)
		effectiveCap := min(modelCap, remainingCtx)
		snap.MaxOutputCap = effectiveCap
		if reqMaxTokens <= 0 || reqMaxTokens > effectiveCap {
			reqMaxTokens = effectiveCap
		}
	}

	var holdID string
	reservedYuan := decimal.Zero
	clampedMax := reqMaxTokens

	if s.billing != nil {
		holdRec, pErr := s.billing.PreCharge(ctx, billingcontract.PreChargeInput{
			UserID:          uid,
			RequestID:       reqKey,
			ModelKey:        mk,
			MediaType:       mediaType,
			EstimatedPrompt: estPrompt,
			MaxTokens:       reqMaxTokens,
			Units:           units,
			Snapshot:        snap,
		})
		if pErr != nil {
			return nil, pErr
		}
		holdID = holdRec.HoldID
		reservedYuan = holdRec.ReservedYuan
		clampedMax = holdRec.ClampedMaxTokens

		if holdRec.AlreadyDispatched {
			return nil, errs.Conflict(errs.CodeDispatchForbidden)
		}
		if dErr := s.billing.BeginDispatch(ctx, billingcontract.Dispatch{
			HoldID:     holdID,
			UserID:     uid,
			ModelKey:   mk,
			ClientKind: "gateway",
		}); dErr != nil {
			var appErr *errs.AppError
			if errors.As(dErr, &appErr) && appErr.Code == errs.CodeDispatchForbidden {
				return nil, errs.Conflict(errs.CodeDispatchForbidden)
			}
			cleanCtx, cancel := detachedSettleContext(ctx)
			_ = s.billing.CancelHold(cleanCtx, holdID)
			cancel()
			return nil, dErr
		}
	}

	return &PreparedCall{
		CallID:           callID,
		HoldID:           holdID,
		UserID:           uid,
		UserPhone:        in.UserPhone,
		ModelKey:         mk,
		MediaType:        mediaType,
		PricingMode:      item.PricingRule.Mode,
		DiscountRate:     discountStr,
		ReservedYuan:     reservedYuan,
		ClampedMaxTokens: clampedMax,
		Snapshot:         snap,
		Routes:           routes,
	}, nil
}

type SyncCallCompletion struct {
	Prepared         *PreparedCall
	UsedRoute        *RouteCandidate
	Attempts         []RouteAttempt
	LatencyMs        int
	UpstreamID       string
	PromptPreview    string
	MediaURL         string
	PromptTokens     int
	CompletionTokens int
	CachedTokens     int
	CharCount        int
	UsageUnits       decimal.Decimal
	UsageMissing     bool
	Failed           bool
	ErrorCode        string
	ErrorMessage     string
}

func detachedSettleContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(parent), 15*time.Second)
}

// FinishSyncCall 在同步请求结束后执行两步落账并写入 model_calls 明细（使用脱离客户端断连取消的独立超时上下文，防止客户端提前断开导致漏落账或冻结死锁）。
func (s *Service) FinishSyncCall(ctx context.Context, comp SyncCallCompletion) error {
	prep := comp.Prepared
	if prep == nil {
		return nil
	}
	sCtx, cancel := detachedSettleContext(ctx)
	defer cancel()

	now := s.now()
	settledYuan := decimal.Zero
	costYuan := decimal.Zero
	billingState := "cancelled"

	if s.billing != nil && prep.HoldID != "" {
		rec, err := s.billing.Settle(sCtx, billingcontract.SettleInput{
			HoldID:           prep.HoldID,
			UpstreamID:       comp.UpstreamID,
			LatencyMs:        comp.LatencyMs,
			PromptTokens:     comp.PromptTokens,
			CompletionTokens: comp.CompletionTokens,
			CachedTokens:     comp.CachedTokens,
			UsageUnits:       comp.UsageUnits,
			UsageMissing:     comp.UsageMissing,
			Failed:           comp.Failed,
		})
		if err == nil && rec != nil {
			settledYuan = rec.SettledYuan
			costYuan = rec.CostYuan
			billingState = rec.BillingState
		}
	}

	status := "succeeded"
	if comp.Failed {
		status = "failed"
	}
	var chID, chName, proto, upModel string
	if comp.UsedRoute != nil {
		chID = comp.UsedRoute.ChannelID
		chName = comp.UsedRoute.ChannelName
		proto = comp.UsedRoute.Protocol
		upModel = comp.UsedRoute.UpstreamModelID
	}

	return s.store.SaveCall(sCtx, ModelCallRecord{
		ID:               prep.CallID,
		UserID:           prep.UserID,
		UserPhone:        prep.UserPhone,
		HoldID:           prep.HoldID,
		IdempotencyKey:   prep.CallID,
		MediaType:        prep.MediaType,
		ModelKey:         prep.ModelKey,
		CallMode:         "sync",
		ChannelID:        chID,
		ChannelName:      chName,
		Protocol:         proto,
		UpstreamModelID:  upModel,
		UpstreamTaskID:   comp.UpstreamID,
		PromptPreview:    truncateRunes(comp.PromptPreview, 240),
		MediaURL:         comp.MediaURL,
		PromptTokens:     comp.PromptTokens,
		CompletionTokens: comp.CompletionTokens,
		CachedTokens:     comp.CachedTokens,
		CharCount:        comp.CharCount,
		UsageUnits:       comp.UsageUnits,
		LatencyMs:        comp.LatencyMs,
		DiscountRate:     prep.DiscountRate,
		PricingMode:      prep.PricingMode,
		ReservedYuan:     prep.ReservedYuan,
		SettledYuan:      settledYuan,
		CostYuan:         costYuan,
		Status:           status,
		BillingState:     billingState,
		ErrorCode:        comp.ErrorCode,
		ErrorMessage:     truncateRunes(RedactUpstreamSecrets(comp.ErrorMessage), 300),
		RouteAttempts:    redactAttempts(comp.Attempts),
		CreatedAt:        now,
		FinishedAt:       &now,
	})
}

func (s *Service) SubmitAsyncVideoCall(ctx context.Context, prep *PreparedCall, rt RouteCandidate, upstreamTaskID, promptPreview string, latencyMs int, attempts []RouteAttempt) error {
	sCtx, cancel := detachedSettleContext(ctx)
	defer cancel()
	now := s.now()
	return s.store.SaveCall(sCtx, ModelCallRecord{
		ID:              prep.CallID,
		UserID:          prep.UserID,
		UserPhone:       prep.UserPhone,
		HoldID:          prep.HoldID,
		IdempotencyKey:  prep.CallID,
		MediaType:       prep.MediaType,
		ModelKey:        prep.ModelKey,
		CallMode:        "async",
		ChannelID:       rt.ChannelID,
		ChannelName:     rt.ChannelName,
		Protocol:        rt.Protocol,
		UpstreamModelID: rt.UpstreamModelID,
		UpstreamTaskID:  upstreamTaskID,
		PromptPreview:   truncateRunes(promptPreview, 240),
		UsageUnits:      decimal.NewFromInt(1),
		LatencyMs:       latencyMs,
		DiscountRate:    prep.DiscountRate,
		PricingMode:     prep.PricingMode,
		ReservedYuan:    prep.ReservedYuan,
		SettledYuan:     decimal.Zero,
		CostYuan:        decimal.Zero,
		Status:          "running",
		BillingState:    "dispatched",
		RouteAttempts:   redactAttempts(attempts),
		CreatedAt:       now,
	})
}

func (s *Service) FindCallByUpstreamID(ctx context.Context, userID, upstreamID string) (*ModelCallRecord, bool) {
	return s.store.FindCallByUpstreamID(ctx, strings.TrimSpace(userID), strings.TrimSpace(upstreamID))
}

func (s *Service) BindAuxLookupID(ctx context.Context, callID, auxID string) {
	sCtx, cancel := detachedSettleContext(ctx)
	defer cancel()
	rec, ok := s.store.GetCall(sCtx, strings.TrimSpace(callID))
	if !ok || rec == nil {
		return
	}
	rec.AuxLookupID = strings.TrimSpace(auxID)
	_ = s.store.UpdateCall(sCtx, *rec)
}

func (s *Service) CompleteAsyncVideoCall(ctx context.Context, callID, mediaURL string) error {
	sCtx, cancel := detachedSettleContext(ctx)
	defer cancel()
	rec, ok := s.store.GetCall(sCtx, strings.TrimSpace(callID))
	if !ok || rec == nil {
		return errs.NotFound()
	}
	if rec.Status == "refunded" || rec.Status == "failed" {
		return nil
	}
	if rec.Status == "succeeded" {
		if mediaURL != "" && rec.MediaURL == "" {
			rec.MediaURL = mediaURL
			_ = s.store.UpdateCall(sCtx, *rec)
		}
		return nil
	}
	now := s.now()
	if s.billing != nil && rec.HoldID != "" {
		settleRec, err := s.billing.Settle(sCtx, billingcontract.SettleInput{
			HoldID:     rec.HoldID,
			UpstreamID: rec.UpstreamTaskID,
			UsageUnits: decimal.NewFromInt(1),
		})
		if err == nil && settleRec != nil {
			if settleRec.BillingState == "cancelled" {
				// 冻结单已被后台强制取消/退款或超时释放，禁止覆盖为 succeeded
				return nil
			}
			rec.SettledYuan = settleRec.SettledYuan
			rec.CostYuan = settleRec.CostYuan
			rec.BillingState = settleRec.BillingState
		}
	}
	rec.Status = "succeeded"
	if mediaURL != "" {
		rec.MediaURL = mediaURL
	}
	rec.FinishedAt = &now
	return s.store.UpdateCall(sCtx, *rec)
}

func (s *Service) FailAsyncVideoCall(ctx context.Context, callID, errCode, errMsg string) error {
	sCtx, cancel := detachedSettleContext(ctx)
	defer cancel()
	rec, ok := s.store.GetCall(sCtx, strings.TrimSpace(callID))
	if !ok || rec == nil {
		return errs.NotFound()
	}
	if rec.Status == "succeeded" || rec.Status == "failed" || rec.Status == "refunded" {
		return nil
	}
	now := s.now()
	if s.billing != nil && rec.HoldID != "" {
		if settleRec, err := s.billing.Settle(sCtx, billingcontract.SettleInput{
			HoldID: rec.HoldID,
			Failed: true,
		}); err == nil && settleRec != nil {
			rec.BillingState = settleRec.BillingState
		}
	}
	rec.Status = "failed"
	rec.ErrorCode = errCode
	rec.ErrorMessage = truncateRunes(RedactUpstreamSecrets(errMsg), 300)
	rec.FinishedAt = &now
	return s.store.UpdateCall(sCtx, *rec)
}

// SaveGeneratedMediaBytes30D 将已下载的多媒体字节落入云端 30 天缓存桶，返回完整可访问的签名 URL。
func (s *Service) SaveGeneratedMediaBytes30D(ctx context.Context, userID, baseURLOverride string, data []byte, contentType, ext string) string {
	if s.files == nil || len(data) == 0 {
		return ""
	}
	ttlDays := 30
	if s.settings != nil {
		if sys := s.settings.GetSystemSettings(ctx); sys.MediaCacheTTLDays > 0 {
			ttlDays = sys.MediaCacheTTLDays
		}
	}
	saved, err := s.files.SaveFile(ctx, filecontract.SaveFileInput{
		UserID:      userID,
		Scene:       filecontract.SceneTemp30D,
		FolderPath:  "/generated",
		FileName:    "gen_" + uuidv7.Compact() + "." + strings.TrimLeft(ext, "."),
		ContentType: contentType,
		Data:        data,
		TTL:         time.Duration(ttlDays) * 24 * time.Hour,
	})
	if err != nil || saved == nil {
		return ""
	}
	base := strings.TrimRight(strings.TrimSpace(baseURLOverride), "/")
	if base == "" {
		base = strings.TrimRight(s.cfg.AppBaseURL, "/")
	}
	return base + saved.SignedURL
}

// CacheRemoteMedia30D 将上游临时生成的原片 URL 下载并持久化至云端 30 天缓存桶，返回平台可访问的稳定签名 URL。
func (s *Service) CacheRemoteMedia30D(ctx context.Context, userID, remoteURL, authHdrKey, authHdrVal, contentType, ext string) string {
	return s.CacheRemoteMedia30DWithUpstream(ctx, userID, "", "", remoteURL, authHdrKey, authHdrVal, contentType, ext)
}

// CacheRemoteMedia30DWithBase 与 CacheRemoteMedia30D 相同，但优先采用当前网关请求域名构造可回源访问的签名链接（未显式指定同源 upstreamBaseURL 时绝不附带鉴权头）。
func (s *Service) CacheRemoteMedia30DWithBase(ctx context.Context, userID, baseURLOverride, remoteURL, authHdrKey, authHdrVal, contentType, ext string) string {
	return s.CacheRemoteMedia30DWithUpstream(ctx, userID, baseURLOverride, "", remoteURL, authHdrKey, authHdrVal, contentType, ext)
}

// CacheRemoteMedia30DWithUpstream 经 SSRF 防护客户端拉取远程媒体；仅当 remoteURL 与 upstreamBaseURL 协议及主机完全一致时才附带鉴权头，且跨域重定向自动剥离鉴权头。
func (s *Service) CacheRemoteMedia30DWithUpstream(ctx context.Context, userID, baseURLOverride, upstreamBaseURL, remoteURL, authHdrKey, authHdrVal, contentType, ext string) string {
	trimmed := strings.TrimSpace(remoteURL)
	if s.files == nil || (!strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://")) {
		return trimmed
	}
	allowPrivate := netguard.AllowPrivateFromEnv()
	if err := netguard.ValidateExternalURL(trimmed, allowPrivate); err != nil {
		return trimmed
	}
	reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, trimmed, nil)
	if err != nil {
		return trimmed
	}
	if authHdrKey != "" && authHdrVal != "" && strings.TrimSpace(upstreamBaseURL) != "" && netguard.SameSchemeAndHost(upstreamBaseURL, trimmed) {
		req.Header.Set(authHdrKey, authHdrVal)
	}
	resp, err := netguard.NewSafeHTTPClient(45*time.Second, allowPrivate).Do(req)
	if err != nil {
		return trimmed
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return trimmed
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 96<<20))
	if err != nil || len(data) == 0 {
		return trimmed
	}
	if cached := s.SaveGeneratedMediaBytes30D(ctx, userID, baseURLOverride, data, contentType, ext); cached != "" {
		return cached
	}
	return trimmed
}

// ---------------- Admin Task Monitor & Refund ----------------

func (s *Service) ListUserCalls(ctx context.Context, userID string, limit int) ([]ModelCallRecord, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	return s.store.ListCallsByUser(ctx, strings.TrimSpace(userID), limit)
}

func (s *Service) ListCallsAdmin(ctx context.Context, status, modality string) ([]ModelCallRecord, error) {
	normMod := ""
	if strings.TrimSpace(modality) != "" {
		normMod = NormalizeModality(modality)
	}
	rows, err := s.store.ListCalls(ctx, strings.TrimSpace(status), normMod, 2000)
	if err != nil {
		return nil, err
	}
	if s.users != nil && len(rows) > 0 {
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.UserPhone == "" && r.UserID != "" {
				ids = append(ids, r.UserID)
			}
		}
		if resolved, rErr := s.users.ResolveUsers(ctx, ids); rErr == nil {
			for i := range rows {
				if u, ok := resolved[rows[i].UserID]; ok {
					rows[i].UserPhone = u.Phone
				}
			}
		}
	}
	return rows, nil
}

func (s *Service) ForceRefundCallAdmin(ctx context.Context, operatorID, callID string) error {
	rec, ok := s.store.GetCall(ctx, strings.TrimSpace(callID))
	if !ok || rec == nil {
		return errs.NotFound()
	}
	if s.billing != nil && rec.HoldID != "" {
		if rec.BillingState == "settled" {
			if err := s.billing.RefundHold(ctx, operatorID, rec.HoldID, "admin force task refund"); err != nil {
				return err
			}
		} else {
			if cErr := s.billing.CancelHold(ctx, rec.HoldID); cErr != nil {
				if rErr := s.billing.RefundHold(ctx, operatorID, rec.HoldID, "admin force task refund"); rErr != nil {
					return rErr
				}
			}
		}
	}
	now := s.now()
	rec.Status = "refunded"
	rec.BillingState = "refunded"
	rec.FinishedAt = &now
	if err := s.store.UpdateCall(ctx, *rec); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "task.refund", "model_call", rec.ID, map[string]any{
		"hold_id": rec.HoldID,
	})
	return nil
}

func (s *Service) RetryAsyncCallAdmin(ctx context.Context, operatorID, callID string) (*ModelCallRecord, error) {
	rec, ok := s.store.GetCall(ctx, strings.TrimSpace(callID))
	if !ok || rec == nil {
		return nil, errs.NotFound()
	}
	if rec.CallMode != "async" || strings.TrimSpace(rec.UpstreamTaskID) == "" {
		return nil, errs.BadRequest()
	}
	if rec.Status == "refunded" || rec.BillingState == "cancelled" || rec.BillingState == "refunded" {
		return nil, errs.Conflict(errs.CodeResourceInUse)
	}
	rec.Status = "running"
	rec.ErrorCode = ""
	rec.ErrorMessage = ""
	rec.FinishedAt = nil
	if err := s.store.UpdateCall(ctx, *rec); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "task.retry", "model_call", rec.ID, map[string]any{
		"upstream_task_id": rec.UpstreamTaskID,
	})
	return rec, nil
}

// ReconcileRunningAsyncCalls 主动巡检客户端断连/关机遗留的异步视频任务（status=running 且超过 minAge）：
// 直接使用渠道密钥查询上游真实终态，成功则归档 30 天原片并完成实扣落账，失败则立即释放用户冻结余额，杜绝「生成完关客户端逃单」或「客户端崩溃永久锁死冻结额」。
func (s *Service) ReconcileRunningAsyncCalls(ctx context.Context, minAge time.Duration) (settledCount int, failedCount int, err error) {
	if minAge <= 0 {
		minAge = 15 * time.Second
	}
	running, err := s.store.ListCalls(ctx, "running", "video", 200)
	if err != nil {
		return 0, 0, err
	}
	cutoff := s.now().Add(-minAge)
	httpc := &http.Client{Timeout: 30 * time.Second}

	for _, callRec := range running {
		if callRec.CallMode != "async" || callRec.UpstreamTaskID == "" {
			continue
		}
		if s.IsAsyncCallExpired(callRec) {
			if s.FailAsyncVideoCall(ctx, callRec.ID, "ASYNC_TASK_TIMEOUT", "async video task exceeded 3h timeout") == nil {
				failedCount++
			}
			continue
		}
		if callRec.CreatedAt.After(cutoff) {
			continue
		}
		rt, ok := s.ResolveChannelByID(ctx, callRec.ChannelID)
		if !ok || rt == nil || !rt.IsLive {
			continue
		}
		outcome, mediaURL := s.pollUpstreamAsyncVideoOnce(ctx, httpc, callRec, *rt)
		switch outcome {
		case "succeeded":
			if s.CompleteAsyncVideoCall(ctx, callRec.ID, mediaURL) == nil {
				settledCount++
			}
		case "failed":
			if s.FailAsyncVideoCall(ctx, callRec.ID, "UPSTREAM_VIDEO_FAILED", "reconciled upstream video failure") == nil {
				failedCount++
			}
		}
	}
	return settledCount, failedCount, nil
}

func (s *Service) pollUpstreamAsyncVideoOnce(ctx context.Context, httpc *http.Client, rec ModelCallRecord, rt RouteCandidate) (outcome string, cachedURL string) {
	tid := strings.TrimSpace(rec.UpstreamTaskID)
	var endpoints []string
	authMode := "bearer"

	switch rec.Protocol {
	case "volc_seedance":
		endpoints = []string{NormalizeUpstreamRoot(rt.BaseURL, "/api/v3") + "/contents/generations/tasks/" + url.PathEscape(tid)}
	case "aliyun_wan_video":
		endpoints = []string{NormalizeUpstreamRoot(rt.BaseURL, "/api/v1") + "/tasks/" + url.PathEscape(tid)}
	case "kling_video":
		root := NormalizeUpstreamRoot(rt.BaseURL, "/v1")
		endpoints = []string{
			root + "/videos/text2video/" + url.PathEscape(tid),
			root + "/videos/image2video/" + url.PathEscape(tid),
		}
	case "vidu_video":
		authMode = "vidu_token"
		endpoints = []string{NormalizeUpstreamRoot(rt.BaseURL, "/ent/v2") + "/tasks/" + url.PathEscape(tid) + "/creations"}
	case "minimax_hailuo_video":
		endpoints = []string{NormalizeUpstreamRoot(rt.BaseURL, "/v1") + "/query/video_generation?task_id=" + url.QueryEscape(tid)}
	case "gemini_veo_video":
		authMode = "gemini"
		endpoints = []string{NormalizeUpstreamRoot(rt.BaseURL, "/v1beta") + "/" + strings.TrimLeft(tid, "/")}
	default: // openai_sora_video, openai_multimodal_video, grok_video, grok2api_video
		endpoints = []string{NormalizeUpstreamRoot(rt.BaseURL, "/v1") + "/videos/" + url.PathEscape(tid)}
	}

	var raw []byte
	sawNotFound := false
	sawOtherFailure := false
	for _, ep := range endpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
		if err != nil {
			sawOtherFailure = true
			continue
		}
		ApplyVideoAuthHeaders(req, authMode, rt.BaseURL, rt.APIKey)
		resp, doErr := httpc.Do(req)
		if doErr != nil {
			sawOtherFailure = true
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			sawNotFound = true
			continue
		}
		if resp.StatusCode >= 400 {
			return "running", ""
		}
		raw = body
		sawNotFound = false
		break
	}
	if len(raw) == 0 {
		if sawNotFound && !sawOtherFailure {
			return "failed", ""
		}
		return "running", ""
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) != nil || doc == nil {
		return "running", ""
	}

	cacheRemote := func(u string) string {
		if u == "" {
			return ""
		}
		hdrK, hdrV := "", ""
		if rec.Protocol == "gemini_veo_video" {
			hdrK, hdrV = "x-goog-api-key", rt.APIKey
		}
		return s.CacheRemoteMedia30DWithUpstream(ctx, rec.UserID, "", rt.BaseURL, u, hdrK, hdrV, "video/mp4", "mp4")
	}

	switch rec.Protocol {
	case "volc_seedance":
		st, _ := doc["status"].(string)
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "succeeded":
			if cObj, ok := doc["content"].(map[string]any); ok {
				if u, _ := cObj["video_url"].(string); u != "" {
					return "succeeded", cacheRemote(u)
				}
			}
			return "succeeded", ""
		case "failed", "cancelled", "canceled":
			return "failed", ""
		}

	case "aliyun_wan_video":
		if outObj, ok := doc["output"].(map[string]any); ok {
			st, _ := outObj["task_status"].(string)
			switch strings.ToUpper(strings.TrimSpace(st)) {
			case "SUCCEEDED":
				u, _ := outObj["video_url"].(string)
				return "succeeded", cacheRemote(u)
			case "FAILED", "CANCELED", "CANCELLED":
				return "failed", ""
			}
		}

	case "kling_video":
		if dObj, ok := doc["data"].(map[string]any); ok {
			st, _ := dObj["task_status"].(string)
			switch strings.ToLower(strings.TrimSpace(st)) {
			case "succeed":
				if tr, ok := dObj["task_result"].(map[string]any); ok {
					if vids, ok := tr["videos"].([]any); ok && len(vids) > 0 {
						if v0, ok := vids[0].(map[string]any); ok {
							u, _ := v0["url"].(string)
							return "succeeded", cacheRemote(u)
						}
					}
				}
				return "succeeded", ""
			case "failed":
				return "failed", ""
			}
		}

	case "vidu_video":
		st, _ := doc["state"].(string)
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "success":
			if cr, ok := doc["creations"].([]any); ok && len(cr) > 0 {
				if c0, ok := cr[0].(map[string]any); ok {
					u, _ := c0["url"].(string)
					return "succeeded", cacheRemote(u)
				}
			}
			return "succeeded", ""
		case "failed":
			return "failed", ""
		}

	case "minimax_hailuo_video":
		st, _ := doc["status"].(string)
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "success", "succeeded", "completed":
			if u, _ := doc["video_url"].(string); strings.HasPrefix(u, "http") {
				return "succeeded", cacheRemote(u)
			}
			fileID := AsStringID(doc["file_id"])
			if fileID == "" {
				fileID = rec.AuxLookupID
			}
			if fileID == "" {
				return "running", ""
			}
			s.BindAuxLookupID(ctx, rec.ID, fileID)
			retEP := NormalizeUpstreamRoot(rt.BaseURL, "/v1") + "/files/retrieve?file_id=" + url.QueryEscape(fileID)
			retReq, rErr := http.NewRequestWithContext(ctx, http.MethodGet, retEP, nil)
			if rErr != nil {
				return "running", ""
			}
			retReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(rt.APIKey))
			retResp, rDoErr := httpc.Do(retReq)
			if rDoErr != nil {
				return "running", ""
			}
			retRaw, _ := io.ReadAll(io.LimitReader(retResp.Body, 4<<20))
			_ = retResp.Body.Close()
			if retResp.StatusCode == http.StatusNotFound {
				return "failed", ""
			}
			if retResp.StatusCode >= 400 {
				return "running", ""
			}
			if IsVendorCreateErrorJSON(retRaw) {
				return "failed", ""
			}
			var retDoc map[string]any
			if json.Unmarshal(retRaw, &retDoc) == nil {
				if fObj, ok := retDoc["file"].(map[string]any); ok {
					if dl, _ := fObj["download_url"].(string); strings.HasPrefix(dl, "http") {
						return "succeeded", cacheRemote(dl)
					}
				}
			}
			return "running", ""
		case "fail", "failed", "error":
			return "failed", ""
		}

	case "gemini_veo_video":
		target := doc
		if inner, ok := doc["data"].(map[string]any); ok {
			target = inner
		}
		if target["error"] != nil {
			return "failed", ""
		}
		if done, _ := target["done"].(bool); done {
			if respObj, ok := target["response"].(map[string]any); ok {
				gvr, ok := respObj["generateVideoResponse"].(map[string]any)
				if !ok {
					gvr, _ = respObj["generateVideosResponse"].(map[string]any)
				}
				if gvr != nil {
					samples, ok := gvr["generatedSamples"].([]any)
					if !ok {
						samples, _ = gvr["generatedVideos"].([]any)
					}
					if len(samples) > 0 {
						if s0, ok := samples[0].(map[string]any); ok {
							if vidObj, ok := s0["video"].(map[string]any); ok {
								uri, _ := vidObj["uri"].(string)
								return "succeeded", cacheRemote(uri)
							}
						}
					}
				}
			}
			return "succeeded", ""
		}

	default:
		st, _ := doc["status"].(string)
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "completed", "succeeded", "success", "done":
			if vObj, ok := doc["video"].(map[string]any); ok {
				if u, _ := vObj["url"].(string); strings.HasPrefix(u, "http") {
					return "succeeded", cacheRemote(u)
				}
			}
			for _, k := range []string{"video_url", "result_url", "url"} {
				if u, _ := doc[k].(string); strings.HasPrefix(u, "http") {
					return "succeeded", cacheRemote(u)
				}
			}
			// OpenAI Sora /v1/videos/{id}/content binary stream fallback
			contentEP := NormalizeUpstreamRoot(rt.BaseURL, "/v1") + "/videos/" + url.PathEscape(tid) + "/content"
			cReq, cErr := http.NewRequestWithContext(ctx, http.MethodGet, contentEP, nil)
			if cErr == nil {
				cReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(rt.APIKey))
				if cResp, cDoErr := httpc.Do(cReq); cDoErr == nil {
					vidBytes, _ := io.ReadAll(io.LimitReader(cResp.Body, 96<<20))
					_ = cResp.Body.Close()
					if cResp.StatusCode < 300 && len(vidBytes) > 0 {
						return "succeeded", s.SaveGeneratedMediaBytes30D(ctx, rec.UserID, "", vidBytes, "video/mp4", "mp4")
					}
				}
			}
			return "succeeded", ""
		case "failed", "error", "cancelled", "canceled":
			return "failed", ""
		}
	}
	return "running", ""
}

func (s *Service) DeleteCallAdmin(ctx context.Context, operatorID, callID string) error {
	rec, ok := s.store.GetCall(ctx, strings.TrimSpace(callID))
	if !ok || rec == nil {
		return errs.NotFound()
	}
	if rec.Status == "running" || rec.Status == "queued" {
		return errs.Conflict(errs.CodeTaskStillRunning)
	}
	if err := s.store.DeleteCall(ctx, rec.ID); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "task.delete", "model_call", rec.ID, nil)
	return nil
}

func truncateRunes(raw string, maxRunes int) string {
	r := []rune(strings.TrimSpace(raw))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "..."
}
