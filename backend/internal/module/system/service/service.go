package service

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	billingcontract "halo-canvas/internal/module/billing/contract"
	contentcontract "halo-canvas/internal/module/content/contract"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	iamcontract "halo-canvas/internal/module/iam/contract"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

var emptyPluginIndexJSON = []byte(`{"version":1,"plugins":[]}`)

type Service struct {
	mu            sync.RWMutex
	store         Store
	pluginFetcher PluginFetcher
	iamDir        iamcontract.Directory
	billingSvc    billingcontract.Service
	gatewaySvc    gatewaycontract.Service
	contentStats  contentcontract.StatsReader

	settings systemcontract.SystemSettings

	pluginCacheMu  sync.RWMutex
	pluginCacheURL string
	pluginCacheRaw []byte
	pluginCacheExp time.Time
}

var (
	_ systemcontract.SettingsReader = (*Service)(nil)
	_ systemcontract.AuditRecorder  = (*Service)(nil)
)

func DefaultSystemSettings(uploadMode string) systemcontract.SystemSettings {
	mode := strings.ToLower(strings.TrimSpace(uploadMode))
	if mode != "local" && mode != "cos" && mode != "oss" {
		mode = "local"
	}
	return systemcontract.SystemSettings{
		UploadMode:                mode,
		OfficialChannelEnabled:    true,
		TopologyBackupDays:        14,
		MediaCacheTTLDays:         30,
		MaxCanvasSnapshotMB:       25,
		OfflineLicenseTTLHours:    72,
		NewUserWelcomeYuan:        decimal.RequireFromString("1.00"),
		DefaultTrialYuan:          decimal.RequireFromString("2.00"),
		BillingDisplayMode:        "credits",
		CreditsPerYuan:            decimal.RequireFromString("100"),
		ModerationZeroCharge:      true,
		AIGCWatermarkTraceEnabled: true,
		FreeTierBrandWatermark:    true,
		LocalGatewayDefaultPort:   19527,
		SupportContact:            "support@halocanvas.com",
		PluginRegistryURL:         "https://raw.githubusercontent.com/basketikun/infinite-canvas/plugins-dist-v1/index.json",
		DocsURL:                   "",
	}
}

func New(
	store Store,
	pluginFetcher PluginFetcher,
	defaultUploadMode string,
	iamDir iamcontract.Directory,
	billingSvc billingcontract.Service,
	gatewaySvc gatewaycontract.Service,
	contentStats contentcontract.StatsReader,
) *Service {
	defaults := DefaultSystemSettings(defaultUploadMode)
	s := &Service{
		store:         store,
		pluginFetcher: pluginFetcher,
		iamDir:        iamDir,
		billingSvc:    billingSvc,
		gatewaySvc:    gatewaySvc,
		contentStats:  contentStats,
		settings:      defaults,
	}

	ctx := context.Background()
	if store != nil {
		if loaded, ok, err := store.LoadSettings(ctx); err == nil && ok && loaded != nil {
			loaded.UploadMode = defaults.UploadMode
			s.settings = *loaded
		} else {
			_ = store.SaveSettings(ctx, s.settings)
		}
		s.seedBaselineDictionaries(ctx)
		s.seedBaselineReleases(ctx)
	}
	return s
}

// BindDashboardSources 允许在 bootstrap 中先实例化 system 再反向绑定各域统计读取契约，消除构造循环依赖。
func (s *Service) BindDashboardSources(
	iamDir iamcontract.Directory,
	billingSvc billingcontract.Service,
	gatewaySvc gatewaycontract.Service,
	contentStats contentcontract.StatsReader,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if iamDir != nil {
		s.iamDir = iamDir
	}
	if billingSvc != nil {
		s.billingSvc = billingSvc
	}
	if gatewaySvc != nil {
		s.gatewaySvc = gatewaySvc
	}
	if contentStats != nil {
		s.contentStats = contentStats
	}
}

func (s *Service) GetSystemSettings(_ context.Context) systemcontract.SystemSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Service) UpdateSystemSettings(ctx context.Context, in systemcontract.SystemSettings) (systemcontract.SystemSettings, error) {
	if reg := strings.TrimSpace(in.PluginRegistryURL); reg != "" {
		parsed, pErr := url.Parse(reg)
		if pErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.HasSuffix(strings.ToLower(parsed.Path), ".json") {
			return systemcontract.SystemSettings{}, errs.New(errs.CodePluginRegistryInvalid, http.StatusBadRequest, nil)
		}
	}
	if docURL := strings.TrimSpace(in.DocsURL); docURL != "" {
		parsed, pErr := url.Parse(docURL)
		if pErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
			return systemcontract.SystemSettings{}, errs.New(errs.CodeDocsURLInvalid, http.StatusBadRequest, nil)
		}
	}

	s.mu.Lock()
	if in.UploadMode == "local" || in.UploadMode == "cos" || in.UploadMode == "oss" {
		s.settings.UploadMode = in.UploadMode
	}
	s.settings.OfficialChannelEnabled = in.OfficialChannelEnabled
	if in.TopologyBackupDays > 0 {
		s.settings.TopologyBackupDays = in.TopologyBackupDays
	}
	if in.MediaCacheTTLDays > 0 {
		s.settings.MediaCacheTTLDays = in.MediaCacheTTLDays
	}
	if in.MaxCanvasSnapshotMB > 0 {
		s.settings.MaxCanvasSnapshotMB = in.MaxCanvasSnapshotMB
	}
	if in.OfflineLicenseTTLHours > 0 {
		s.settings.OfflineLicenseTTLHours = in.OfflineLicenseTTLHours
	}
	if !in.NewUserWelcomeYuan.IsNegative() {
		s.settings.NewUserWelcomeYuan = in.NewUserWelcomeYuan.Round(2)
	}
	if !in.DefaultTrialYuan.IsNegative() {
		s.settings.DefaultTrialYuan = in.DefaultTrialYuan.Round(2)
	}
	if in.BillingDisplayMode == "credits" || in.BillingDisplayMode == "cny" {
		s.settings.BillingDisplayMode = in.BillingDisplayMode
	}
	if in.CreditsPerYuan.GreaterThan(decimal.Zero) {
		s.settings.CreditsPerYuan = in.CreditsPerYuan.Round(4)
	}
	s.settings.ModerationZeroCharge = in.ModerationZeroCharge
	s.settings.AIGCWatermarkTraceEnabled = in.AIGCWatermarkTraceEnabled
	s.settings.FreeTierBrandWatermark = in.FreeTierBrandWatermark
	if in.LocalGatewayDefaultPort >= 1024 && in.LocalGatewayDefaultPort <= 65535 {
		s.settings.LocalGatewayDefaultPort = in.LocalGatewayDefaultPort
	}
	if strings.TrimSpace(in.SupportContact) != "" {
		s.settings.SupportContact = strings.TrimSpace(in.SupportContact)
	}
	s.settings.PluginRegistryURL = strings.TrimSpace(in.PluginRegistryURL)
	s.settings.DocsURL = strings.TrimSpace(in.DocsURL)
	saved := s.settings
	s.mu.Unlock()

	if s.store != nil {
		_ = s.store.SaveSettings(ctx, saved)
	}
	return saved, nil
}

func (s *Service) RecordAudit(ctx context.Context, operatorID, operatorPhone, action, targetType, targetID, ip string, detail map[string]any) {
	if s.store == nil {
		return
	}
	opID := strings.TrimSpace(operatorID)
	opPhone := strings.TrimSpace(operatorPhone)
	adminDisplay := opPhone
	if adminDisplay == "" {
		adminDisplay = opID
	}
	if detail == nil {
		detail = map[string]any{}
	}
	entry := AuditLog{
		ID:            uuidv7.New(),
		OperatorID:    opID,
		OperatorPhone: opPhone,
		AdminID:       adminDisplay,
		Action:        strings.TrimSpace(action),
		TargetType:    strings.TrimSpace(targetType),
		TargetID:      strings.TrimSpace(targetID),
		Detail:        detail,
		IP:            strings.TrimSpace(ip),
		CreatedAt:     time.Now(),
	}
	_ = s.store.InsertAuditLog(ctx, entry)
}

func (s *Service) ListAuditLogs(ctx context.Context, action, targetType, keyword string) ([]AuditLog, error) {
	if s.store == nil {
		return []AuditLog{}, nil
	}
	return s.store.ListAuditLogs(ctx, strings.TrimSpace(action), strings.TrimSpace(targetType), strings.TrimSpace(keyword), 1000)
}

func (s *Service) ListAuditLogsPage(ctx context.Context, action, targetType, keyword string, page, pageSize int) ([]AuditLog, int64, error) {
	if s.store == nil {
		return []AuditLog{}, 0, nil
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	return s.store.ListAuditLogsPage(ctx, strings.TrimSpace(action), strings.TrimSpace(targetType), strings.TrimSpace(keyword), page, pageSize)
}

func (s *Service) seedBaselineReleases(ctx context.Context) {
	if s.store == nil {
		return
	}
	existing, err := s.store.ListReleases(ctx)
	if err != nil || len(existing) > 0 {
		return
	}
	if !s.store.ClaimSeedOnce(ctx, "app_releases") {
		return
	}
	_ = s.store.SaveRelease(ctx, AppRelease{
		ID:           uuidv7.New(),
		Platform:     "win32",
		Channel:      "stable",
		Version:      "0.1.0",
		MinVersion:   "0.1.0",
		DownloadURL:  "https://github.com/xy200303/halo-canvas/releases/download/v0.1.0/HaloCanvas-Setup-0.1.0-win-x64.exe",
		SHA256:       "",
		ReleaseNotes: "Initial official release v0.1.0 with fullscreen infinite canvas & MCP gateway",
		IsMandatory:  false,
		IsActive:     true,
		PublishedAt:  time.Now(),
	})
}

func (s *Service) ListReleases(ctx context.Context) ([]AppRelease, error) {
	if s.store == nil {
		return []AppRelease{}, nil
	}
	list, err := s.store.ListReleases(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if strings.TrimSpace(list[i].Channel) == "" {
			list[i].Channel = "stable"
		}
	}
	slices.SortFunc(list, func(a, b AppRelease) int {
		return b.PublishedAt.Compare(a.PublishedAt)
	})
	return list, nil
}

func (s *Service) ListReleasesForPlatform(ctx context.Context, platform string) ([]AppRelease, error) {
	rels, err := s.ListReleases(ctx)
	if err != nil {
		return nil, err
	}
	active := make([]AppRelease, 0, len(rels))
	for _, r := range rels {
		if r.IsActive {
			active = append(active, r)
		}
	}
	plat := strings.ToLower(strings.TrimSpace(platform))
	if plat == "" {
		return active, nil
	}
	matched := make([]AppRelease, 0, len(active))
	for _, r := range active {
		rp := strings.ToLower(strings.TrimSpace(r.Platform))
		if rp == plat || rp == "all" || rp == "" {
			matched = append(matched, r)
		}
	}
	return matched, nil
}

func (s *Service) UpsertRelease(ctx context.Context, rel AppRelease) (AppRelease, error) {
	rel.Platform = strings.TrimSpace(rel.Platform)
	rel.Channel = strings.ToLower(strings.TrimSpace(rel.Channel))
	if rel.Channel == "" {
		rel.Channel = "stable"
	}
	rel.Version = strings.TrimSpace(rel.Version)
	rel.MinVersion = strings.TrimSpace(rel.MinVersion)
	rel.DownloadURL = strings.TrimSpace(rel.DownloadURL)
	rel.SHA256 = strings.TrimSpace(rel.SHA256)
	if rel.Platform == "" || rel.Version == "" || rel.DownloadURL == "" {
		return AppRelease{}, errs.BadRequest()
	}
	parsedURL, pErr := url.Parse(rel.DownloadURL)
	if pErr != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || strings.TrimSpace(parsedURL.Host) == "" {
		return AppRelease{}, errs.BadRequest()
	}
	if rel.MinVersion == "" {
		rel.MinVersion = rel.Version
	}
	rel.ID = strings.TrimSpace(rel.ID)
	if !uuidv7.IsValid(rel.ID) {
		rel.ID = uuidv7.New()
	}
	if rel.PublishedAt.IsZero() {
		rel.PublishedAt = time.Now()
	}
	if s.store != nil {
		if existing, err := s.store.ListReleases(ctx); err == nil {
			for _, cur := range existing {
				if cur.ID == rel.ID || (cur.Platform == rel.Platform && cur.Version == rel.Version) {
					rel.ID = cur.ID
					break
				}
			}
		}
		if err := s.store.SaveRelease(ctx, rel); err != nil {
			return AppRelease{}, err
		}
	}
	return rel, nil
}

func (s *Service) DeleteRelease(ctx context.Context, id string) error {
	if s.store == nil {
		return errs.NotFound()
	}
	return s.store.DeleteRelease(ctx, strings.TrimSpace(id))
}

func (s *Service) GetPluginRegistryIndex(ctx context.Context) []byte {
	regURL := strings.TrimSpace(s.GetSystemSettings(ctx).PluginRegistryURL)
	if regURL == "" {
		return emptyPluginIndexJSON
	}

	now := time.Now()
	s.pluginCacheMu.RLock()
	cachedURL := s.pluginCacheURL
	cachedRaw := s.pluginCacheRaw
	cachedExp := s.pluginCacheExp
	s.pluginCacheMu.RUnlock()

	if cachedURL == regURL && len(cachedRaw) > 0 && now.Before(cachedExp) {
		return cachedRaw
	}

	if s.pluginFetcher != nil {
		if normalized, err := s.pluginFetcher.FetchNormalizedIndex(ctx, regURL); err == nil && len(normalized) > 0 {
			s.pluginCacheMu.Lock()
			s.pluginCacheURL = regURL
			s.pluginCacheRaw = normalized
			s.pluginCacheExp = now.Add(5 * time.Minute)
			s.pluginCacheMu.Unlock()
			return normalized
		}
	}

	if cachedURL == regURL && len(cachedRaw) > 0 {
		return cachedRaw
	}
	return emptyPluginIndexJSON
}
