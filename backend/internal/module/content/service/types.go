package service

import (
	"context"
	"encoding/json"
	"time"
)

type PromptTemplate struct {
	ID          string            `json:"id"`
	Category    string            `json:"category"`
	Title       string            `json:"title"`
	TitleI18n   map[string]string `json:"title_i18n"`
	Prompt      string            `json:"prompt"`
	MediaType   string            `json:"media_type"`
	Tags        []string          `json:"tags"`
	IsPublished bool              `json:"is_published"`
	CreatedAt   time.Time         `json:"created_at,omitempty"`
	UpdatedAt   time.Time         `json:"updated_at,omitempty"`
}

type PromptSource struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	URL          string `json:"url"`
	Homepage     string `json:"homepage"`
	Category     string `json:"category"`
	IsEnabled    bool   `json:"is_enabled"`
	IsBuiltin    bool   `json:"is_builtin"`
	CachedCount  int    `json:"cached_count"`
	LastSyncedAt string `json:"last_synced_at,omitempty"`
	LastError    string `json:"last_error,omitempty"`
}

type PromptFeedItem struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Prompt             string   `json:"prompt"`
	Description        string   `json:"description"`
	Tags               []string `json:"tags"`
	ReferenceImageURLs []string `json:"referenceImageUrls"`
	SourceID           string   `json:"sourceId"`
	Category           string   `json:"category"`
	MediaType          string   `json:"mediaType"`
	GithubURL          string   `json:"githubUrl"`
	CreatedAt          string   `json:"createdAt,omitempty"`
}

type ModerationRecord struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	UserPhone  string     `json:"user_phone,omitempty"`
	Content    string     `json:"content"`
	Decision   string     `json:"decision"`
	Reason     string     `json:"reason"`
	ReviewerID string     `json:"reviewer_id,omitempty"`
	ReviewNote string     `json:"review_note,omitempty"`
	ReviewedAt *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type Announcement struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	TitleI18n    map[string]string `json:"title_i18n"`
	Content      string            `json:"content"`
	ContentI18n  map[string]string `json:"content_i18n"`
	Level        string            `json:"level"`
	TargetClient string            `json:"target_client"`
	IsActive     bool              `json:"is_active"`
	StartsAt     time.Time         `json:"starts_at"`
	EndsAt       *time.Time        `json:"ends_at,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
}

type CommunityPreviewNode struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Title  string  `json:"title"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type CommunityPreviewEdge struct {
	FromNodeID string `json:"from_node_id"`
	ToNodeID   string `json:"to_node_id"`
}

type CommunityCanvas struct {
	ID              string                 `json:"id"`
	ShareCode       string                 `json:"share_code"`
	SourceProjectID string                 `json:"source_project_id,omitempty"`
	AuthorID        string                 `json:"author_id,omitempty"`
	AuthorPhone     string                 `json:"author_phone,omitempty"`
	AuthorName      string                 `json:"author_name"`
	IsOfficial      bool                   `json:"is_official"`
	Title           string                 `json:"title"`
	Summary         string                 `json:"summary"`
	Category        string                 `json:"category"`
	AspectRatio     string                 `json:"aspect_ratio"`
	CoverURL        string                 `json:"cover_url,omitempty"`
	NodeCount       int                    `json:"node_count"`
	ConnectionCount int                    `json:"connection_count"`
	ModelsUsed      []string               `json:"models_used"`
	PreviewNodes    []CommunityPreviewNode `json:"preview_nodes"`
	PreviewEdges    []CommunityPreviewEdge `json:"preview_edges"`
	CanvasSnapshot  json.RawMessage        `json:"canvas_snapshot,omitempty"`
	Visibility      string                 `json:"visibility"` // public | unlisted
	Status          string                 `json:"status"`     // published | hidden
	IsFeatured      bool                   `json:"is_featured"`
	LikeCount       int                    `json:"like_count"`
	CommentCount    int                    `json:"comment_count"`
	RemixCount      int                    `json:"remix_count"`
	LikedByMe       bool                   `json:"liked_by_me"`
	IsMine          bool                   `json:"is_mine"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

type CommunityComment struct {
	ID          string    `json:"id"`
	CanvasID    string    `json:"canvas_id"`
	AuthorID    string    `json:"author_id,omitempty"`
	AuthorPhone string    `json:"author_phone,omitempty"`
	AuthorName  string    `json:"author_name"`
	Content     string    `json:"content"`
	ParentID    string    `json:"parent_id,omitempty"`
	CanDelete   bool      `json:"can_delete"`
	CreatedAt   time.Time `json:"created_at"`
}

type CommunityListFilter struct {
	Sort        string // featured | latest | popular | mine
	Category    string
	Keyword     string
	ViewerID    string
	ViewerPhone string
	AdminView   bool
	StatusOnly  string
}

type PublishCommunityCanvasInput struct {
	SourceProjectID string          `json:"source_project_id"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary"`
	Category        string          `json:"category"`
	AspectRatio     string          `json:"aspect_ratio"`
	CoverURL        string          `json:"cover_url"`
	Visibility      string          `json:"visibility"`
	CanvasSnapshot  json.RawMessage `json:"canvas_snapshot"`
}

// Store 抽象内容运营域持久化能力，由 content/model 实现注入。
type Store interface {
	ClaimSeedOnce(ctx context.Context, seedKey string) bool

	ListPrompts(ctx context.Context) ([]PromptTemplate, error)
	GetPrompt(ctx context.Context, id string) (*PromptTemplate, error)
	SavePrompt(ctx context.Context, tpl PromptTemplate) error
	DeletePrompt(ctx context.Context, id string) error

	ListPromptSources(ctx context.Context) ([]PromptSource, error)
	GetPromptSource(ctx context.Context, id string) (*PromptSource, error)
	SavePromptSource(ctx context.Context, src PromptSource) error
	DeletePromptSource(ctx context.Context, id string) error

	ListModerationRecords(ctx context.Context, limit int) ([]ModerationRecord, error)
	GetModerationRecord(ctx context.Context, id string) (*ModerationRecord, error)
	SaveModerationRecord(ctx context.Context, rec ModerationRecord) error
	DeleteModerationRecord(ctx context.Context, id string) error

	ListAnnouncements(ctx context.Context, activeOnly bool) ([]Announcement, error)
	GetAnnouncement(ctx context.Context, id string) (*Announcement, error)
	SaveAnnouncement(ctx context.Context, ann Announcement) error
	DeleteAnnouncement(ctx context.Context, id string) error

	CountCommunityCanvases(ctx context.Context) (int64, error)
	ListCommunityCanvases(ctx context.Context) ([]CommunityCanvas, error)
	FindCommunityCanvas(ctx context.Context, idOrShareCode string) (*CommunityCanvas, error)
	FindCommunityCanvasBySource(ctx context.Context, authorID, authorPhone, sourceProjectID string) (*CommunityCanvas, error)
	SaveCommunityCanvas(ctx context.Context, item CommunityCanvas) error
	DeleteCommunityCanvas(ctx context.Context, id string) error

	ListLikedCanvasIDs(ctx context.Context, userKey string) (map[string]bool, error)
	ToggleCommunityLike(ctx context.Context, canvasID, userKey string) (liked bool, count int, err error)
	IncrementCommunityRemix(ctx context.Context, canvasID string) (int, error)

	ListCommunityComments(ctx context.Context, canvasID string) ([]CommunityComment, error)
	AddCommunityComment(ctx context.Context, comment CommunityComment) error
	DeleteCommunityComment(ctx context.Context, canvasID, commentID string) (*CommunityComment, error)
}

// ModerationClient 抽象外部内容安全审核网关调用，由 content/client 实现注入。
type ModerationClient interface {
	Configured() bool
	Check(ctx context.Context, text string) (blocked bool, reason string, err error)
}

// PromptSourceFetcher 抽象外部 JSON 提示词订阅源拉取，由 content/client 实现注入。
type PromptSourceFetcher interface {
	FetchRaw(ctx context.Context, sourceURL string) ([]byte, error)
}
