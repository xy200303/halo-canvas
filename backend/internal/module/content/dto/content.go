package dto

import (
	"encoding/json"
	"time"
)

type PromptFeedResponse struct {
	Items      any      `json:"items"`
	Categories []string `json:"categories"`
	Tags       []string `json:"tags"`
	Total      int      `json:"total"`
}

type UpsertPromptRequest struct {
	ID          string            `json:"id"`
	Category    string            `json:"category"`
	Title       string            `json:"title"`
	TitleI18n   map[string]string `json:"title_i18n"`
	Prompt      string            `json:"prompt"`
	PromptText  string            `json:"prompt_text"`
	MediaType   string            `json:"media_type"`
	Tags        []string          `json:"tags"`
	IsPublished *bool             `json:"is_published"`
	IsActive    *bool             `json:"is_active"`
}

type UpsertPromptSourceRequest struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	URL             string `json:"url"`
	SourceURL       string `json:"source_url"`
	Homepage        string `json:"homepage"`
	Category        string `json:"category"`
	DefaultCategory string `json:"default_category"`
	IsEnabled       *bool  `json:"is_enabled"`
	IsActive        *bool  `json:"is_active"`
}

type ReviewModerationRequest struct {
	Decision   string `json:"decision"`
	ReviewNote string `json:"review_note"`
	Note       string `json:"note"`
}

type UpsertAnnouncementRequest struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	TitleI18n    map[string]string `json:"title_i18n"`
	Content      string            `json:"content"`
	ContentI18n  map[string]string `json:"content_i18n"`
	Level        string            `json:"level"`
	TargetClient string            `json:"target_client"`
	IsActive     *bool             `json:"is_active"`
	StartsAt     *time.Time        `json:"starts_at"`
	EndsAt       *time.Time        `json:"ends_at"`
}

type PublishCommunityCanvasRequest struct {
	SourceProjectID string          `json:"source_project_id"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary"`
	Category        string          `json:"category"`
	AspectRatio     string          `json:"aspect_ratio"`
	CoverURL        string          `json:"cover_url"`
	Visibility      string          `json:"visibility"`
	CanvasSnapshot  json.RawMessage `json:"canvas_snapshot"`
}

type AdminModerateCanvasRequest struct {
	IsFeatured *bool   `json:"is_featured"`
	Status     *string `json:"status"`
}

type AddCommunityCommentRequest struct {
	Content  string `json:"content"`
	ParentID string `json:"parent_id"`
}

type ToggleLikeResponse struct {
	Liked     bool `json:"liked"`
	LikeCount int  `json:"like_count"`
}

type DeleteResponse struct {
	Deleted   bool   `json:"deleted"`
	ID        string `json:"id,omitempty"`
	CommentID string `json:"comment_id,omitempty"`
}
