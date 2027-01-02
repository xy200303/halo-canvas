package dto

import (
	"time"

	"github.com/shopspring/decimal"
)

type UpdateSystemSettingsRequest struct {
	UploadMode                string           `json:"upload_mode"`
	OfficialChannelEnabled    *bool            `json:"official_channel_enabled"`
	TopologyBackupDays        int              `json:"topology_backup_days"`
	MediaCacheTTLDays         int              `json:"media_cache_ttl_days"`
	MaxCanvasSnapshotMB       int              `json:"max_canvas_snapshot_mb"`
	OfflineLicenseTTLHours    int              `json:"offline_license_ttl_hours"`
	NewUserWelcomeYuan        *decimal.Decimal `json:"new_user_welcome_yuan"`
	DefaultTrialYuan          *decimal.Decimal `json:"default_trial_yuan"`
	BillingDisplayMode        string           `json:"billing_display_mode"`
	CreditsPerYuan            *decimal.Decimal `json:"credits_per_yuan"`
	ModerationZeroCharge      *bool            `json:"moderation_zero_charge"`
	AIGCWatermarkTraceEnabled *bool            `json:"aigc_watermark_trace_enabled"`
	FreeTierBrandWatermark    *bool            `json:"free_tier_brand_watermark"`
	LocalGatewayDefaultPort   int              `json:"local_gateway_default_port"`
	SupportContact            *string          `json:"support_contact"`
	PluginRegistryURL         *string          `json:"plugin_registry_url"`
	DocsURL                   *string          `json:"docs_url"`
}

type UpsertDictTypeRequest struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsActive    *bool  `json:"is_active"`
	SortOrder   int    `json:"sort_order"`
}

type UpsertDictItemRequest struct {
	ID        string `json:"id"`
	DictCode  string `json:"dict_code"`
	ItemValue string `json:"item_value"`
	ItemLabel string `json:"item_label"`
	TagColor  string `json:"tag_color"`
	SortOrder int    `json:"sort_order"`
	IsActive  *bool  `json:"is_active"`
	Remark    string `json:"remark"`
}

type UpsertReleaseRequest struct {
	ID           string    `json:"id"`
	Platform     string    `json:"platform"`
	Channel      string    `json:"channel"`
	Version      string    `json:"version"`
	MinVersion   string    `json:"min_version"`
	DownloadURL  string    `json:"download_url"`
	SHA256       string    `json:"sha256"`
	ReleaseNotes string    `json:"release_notes"`
	IsMandatory  bool      `json:"is_mandatory"`
	IsActive     *bool     `json:"is_active"`
	PublishedAt  time.Time `json:"published_at"`
}

type CheckUpdateResponse struct {
	Announcements any `json:"announcements"`
	Releases      any `json:"releases"`
}

type DeleteResponse struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id,omitempty"`
	Code    string `json:"code,omitempty"`
}
