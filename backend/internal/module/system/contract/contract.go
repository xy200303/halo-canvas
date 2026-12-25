package contract

import (
	"context"

	"github.com/shopspring/decimal"
)

type SystemSettings struct {
	UploadMode                string          `json:"upload_mode"`
	OfficialChannelEnabled    bool            `json:"official_channel_enabled"`
	TopologyBackupDays        int             `json:"topology_backup_days"`
	MediaCacheTTLDays         int             `json:"media_cache_ttl_days"`
	MaxCanvasSnapshotMB       int             `json:"max_canvas_snapshot_mb"`
	OfflineLicenseTTLHours    int             `json:"offline_license_ttl_hours"`
	NewUserWelcomeYuan        decimal.Decimal `json:"new_user_welcome_yuan"`
	DefaultTrialYuan          decimal.Decimal `json:"default_trial_yuan"`
	BillingDisplayMode        string          `json:"billing_display_mode"` // "credits" | "cny"
	CreditsPerYuan            decimal.Decimal `json:"credits_per_yuan"`
	ModerationZeroCharge      bool            `json:"moderation_zero_charge"`
	AIGCWatermarkTraceEnabled bool            `json:"aigc_watermark_trace_enabled"`
	FreeTierBrandWatermark    bool            `json:"free_tier_brand_watermark"`
	LocalGatewayDefaultPort   int             `json:"local_gateway_default_port"`
	SupportContact            string          `json:"support_contact"`
	PluginRegistryURL         string          `json:"plugin_registry_url"`
	DocsURL                   string          `json:"docs_url"`
}

type SettingsReader interface {
	GetSystemSettings(ctx context.Context) SystemSettings
}

type AuditRecorder interface {
	RecordAudit(ctx context.Context, operatorID, operatorPhone, action, targetType, targetID, ip string, detail map[string]any)
}
