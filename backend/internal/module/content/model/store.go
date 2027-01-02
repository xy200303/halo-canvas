package model

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/module/content/service"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

const fallbackAuthorUUID = "01940000-0000-7000-8000-000000000012"

type promptTemplateRow struct {
	ID          string    `gorm:"column:id;primaryKey"`
	Category    string    `gorm:"column:category"`
	Title       string    `gorm:"column:title"`
	TitleI18n   []byte    `gorm:"column:title_i18n;type:jsonb"`
	Prompt      string    `gorm:"column:prompt"`
	MediaType   string    `gorm:"column:media_type"`
	Tags        []byte    `gorm:"column:tags;type:jsonb"`
	IsPublished bool      `gorm:"column:is_published"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (promptTemplateRow) TableName() string { return "prompt_templates" }

type promptSourceRow struct {
	ID           string     `gorm:"column:id;primaryKey"`
	Name         string     `gorm:"column:name"`
	URL          string     `gorm:"column:url"`
	Homepage     string     `gorm:"column:homepage"`
	Category     string     `gorm:"column:category"`
	IsEnabled    bool       `gorm:"column:is_enabled"`
	IsBuiltin    bool       `gorm:"column:is_builtin"`
	CachedCount  int        `gorm:"column:cached_count"`
	LastSyncedAt *time.Time `gorm:"column:last_synced_at"`
	LastError    string     `gorm:"column:last_error"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

func (promptSourceRow) TableName() string { return "prompt_sources" }

type moderationRow struct {
	ID         string     `gorm:"column:id;primaryKey"`
	UserID     *string    `gorm:"column:user_id"`
	UserPhone  string     `gorm:"column:user_phone"`
	Content    string     `gorm:"column:content"`
	Decision   string     `gorm:"column:decision"`
	Reason     string     `gorm:"column:reason"`
	ReviewerID string     `gorm:"column:reviewer_id"`
	ReviewNote string     `gorm:"column:review_note"`
	ReviewedAt *time.Time `gorm:"column:reviewed_at"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at"`
}

func (moderationRow) TableName() string { return "moderation_records" }

type announcementRow struct {
	ID           string     `gorm:"column:id;primaryKey"`
	Title        string     `gorm:"column:title"`
	TitleI18n    []byte     `gorm:"column:title_i18n;type:jsonb"`
	Content      string     `gorm:"column:content"`
	ContentI18n  []byte     `gorm:"column:content_i18n;type:jsonb"`
	Level        string     `gorm:"column:level"`
	TargetClient string     `gorm:"column:target_client"`
	IsActive     bool       `gorm:"column:is_active"`
	StartsAt     time.Time  `gorm:"column:starts_at"`
	EndsAt       *time.Time `gorm:"column:ends_at"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
}

func (announcementRow) TableName() string { return "announcements" }

type communityCanvasRow struct {
	ID              string    `gorm:"column:id;primaryKey"`
	ShareCode       string    `gorm:"column:share_code"`
	SourceProjectID string    `gorm:"column:source_project_id"`
	AuthorID        string    `gorm:"column:author_id"`
	AuthorPhone     string    `gorm:"column:author_phone"`
	AuthorName      string    `gorm:"column:author_name"`
	IsOfficial      bool      `gorm:"column:is_official"`
	Title           string    `gorm:"column:title"`
	Summary         string    `gorm:"column:summary"`
	Category        string    `gorm:"column:category"`
	AspectRatio     string    `gorm:"column:aspect_ratio"`
	CoverURL        string    `gorm:"column:cover_url"`
	NodeCount       int       `gorm:"column:node_count"`
	ConnectionCount int       `gorm:"column:connection_count"`
	ModelsUsed      []byte    `gorm:"column:models_used;type:jsonb"`
	CanvasSnapshot  []byte    `gorm:"column:canvas_snapshot;type:jsonb"`
	Visibility      string    `gorm:"column:visibility"`
	Status          string    `gorm:"column:status"`
	IsFeatured      bool      `gorm:"column:is_featured"`
	LikeCount       int       `gorm:"column:like_count"`
	CommentCount    int       `gorm:"column:comment_count"`
	RemixCount      int       `gorm:"column:remix_count"`
	CreatedAt       time.Time `gorm:"column:created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at"`
}

func (communityCanvasRow) TableName() string { return "community_canvases" }

type communityLikeRow struct {
	CanvasID  string    `gorm:"column:canvas_id;primaryKey"`
	UserID    string    `gorm:"column:user_id;primaryKey"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (communityLikeRow) TableName() string { return "community_canvas_likes" }

type communityCommentRow struct {
	ID          string    `gorm:"column:id;primaryKey"`
	CanvasID    string    `gorm:"column:canvas_id"`
	AuthorID    string    `gorm:"column:author_id"`
	AuthorPhone string    `gorm:"column:author_phone"`
	AuthorName  string    `gorm:"column:author_name"`
	Content     string    `gorm:"column:content"`
	ParentID    *string   `gorm:"column:parent_id"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (communityCommentRow) TableName() string { return "community_canvas_comments" }

func marshalJSONOr(v any, fallback string) []byte {
	if v == nil {
		return []byte(fallback)
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return []byte(fallback)
	}
	return b
}

func fromCommunityCanvasRow(r communityCanvasRow) service.CommunityCanvas {
	var models []string
	_ = json.Unmarshal(r.ModelsUsed, &models)
	if models == nil {
		models = []string{}
	}
	snap := json.RawMessage(r.CanvasSnapshot)
	_, _, _, _, pNodes, pEdges, _ := service.SanitizeAndSummarizeSnapshot(snap, r.Title)
	return service.CommunityCanvas{
		ID:              r.ID,
		ShareCode:       r.ShareCode,
		SourceProjectID: r.SourceProjectID,
		AuthorID:        r.AuthorID,
		AuthorPhone:     r.AuthorPhone,
		AuthorName:      r.AuthorName,
		IsOfficial:      r.IsOfficial,
		Title:           r.Title,
		Summary:         r.Summary,
		Category:        r.Category,
		AspectRatio:     r.AspectRatio,
		CoverURL:        r.CoverURL,
		NodeCount:       r.NodeCount,
		ConnectionCount: r.ConnectionCount,
		ModelsUsed:      models,
		PreviewNodes:    pNodes,
		PreviewEdges:    pEdges,
		CanvasSnapshot:  snap,
		Visibility:      r.Visibility,
		Status:          r.Status,
		IsFeatured:      r.IsFeatured,
		LikeCount:       r.LikeCount,
		CommentCount:    r.CommentCount,
		RemixCount:      r.RemixCount,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}
}

type Repo struct {
	store *database.Store

	mu                sync.RWMutex
	seeds             map[string]bool
	prompts           []service.PromptTemplate
	sources           []service.PromptSource
	moderations       []service.ModerationRecord
	announcements     []service.Announcement
	community         []service.CommunityCanvas
	communityLikes    map[string]map[string]bool
	communityComments map[string][]service.CommunityComment
}

var _ service.Store = (*Repo)(nil)

func New(store *database.Store) *Repo {
	return &Repo{
		store:             store,
		seeds:             make(map[string]bool),
		communityLikes:    make(map[string]map[string]bool),
		communityComments: make(map[string][]service.CommunityComment),
	}
}

func (r *Repo) dbEnabled() bool {
	return r.store != nil && r.store.Enabled()
}

func (r *Repo) ClaimSeedOnce(_ context.Context, seedKey string) bool {
	if r.dbEnabled() {
		return database.ClaimSeedOnce(r.store.DB, seedKey)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seeds[seedKey] {
		return false
	}
	r.seeds[seedKey] = true
	return true
}

func (r *Repo) ListPrompts(ctx context.Context) ([]service.PromptTemplate, error) {
	if r.dbEnabled() {
		var rows []promptTemplateRow
		if err := r.store.DB.WithContext(ctx).Order("created_at ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.PromptTemplate, 0, len(rows))
		for _, row := range rows {
			var i18nMap map[string]string
			var tags []string
			_ = json.Unmarshal(row.TitleI18n, &i18nMap)
			_ = json.Unmarshal(row.Tags, &tags)
			out = append(out, service.PromptTemplate{
				ID:          row.ID,
				Category:    row.Category,
				Title:       row.Title,
				TitleI18n:   i18nMap,
				Prompt:      row.Prompt,
				MediaType:   row.MediaType,
				Tags:        tags,
				IsPublished: row.IsPublished,
				CreatedAt:   row.CreatedAt,
				UpdatedAt:   row.UpdatedAt,
			})
		}
		return out, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.PromptTemplate, len(r.prompts))
	copy(out, r.prompts)
	return out, nil
}

func (r *Repo) GetPrompt(ctx context.Context, id string) (*service.PromptTemplate, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return nil, errs.NotFound()
		}
		var row promptTemplateRow
		if err := r.store.DB.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		var i18nMap map[string]string
		var tags []string
		_ = json.Unmarshal(row.TitleI18n, &i18nMap)
		_ = json.Unmarshal(row.Tags, &tags)
		return &service.PromptTemplate{
			ID:          row.ID,
			Category:    row.Category,
			Title:       row.Title,
			TitleI18n:   i18nMap,
			Prompt:      row.Prompt,
			MediaType:   row.MediaType,
			Tags:        tags,
			IsPublished: row.IsPublished,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		}, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.prompts {
		if r.prompts[i].ID == id {
			cp := r.prompts[i]
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) SavePrompt(ctx context.Context, tpl service.PromptTemplate) error {
	if !uuidv7.IsValid(tpl.ID) {
		tpl.ID = uuidv7.New()
	}
	now := time.Now()
	if tpl.CreatedAt.IsZero() {
		tpl.CreatedAt = now
	}
	if tpl.UpdatedAt.IsZero() {
		tpl.UpdatedAt = now
	}
	if r.dbEnabled() {
		row := promptTemplateRow{
			ID:          tpl.ID,
			Category:    tpl.Category,
			Title:       tpl.Title,
			TitleI18n:   marshalJSONOr(tpl.TitleI18n, "{}"),
			Prompt:      tpl.Prompt,
			MediaType:   tpl.MediaType,
			Tags:        marshalJSONOr(tpl.Tags, "[]"),
			IsPublished: tpl.IsPublished,
			CreatedAt:   tpl.CreatedAt,
			UpdatedAt:   tpl.UpdatedAt,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{"category", "title", "title_i18n", "prompt", "media_type", "tags", "is_published", "updated_at"}),
		}).Create(&row).Error
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.prompts {
		if r.prompts[i].ID == tpl.ID {
			r.prompts[i] = tpl
			return nil
		}
	}
	r.prompts = append(r.prompts, tpl)
	return nil
}

func (r *Repo) DeletePrompt(ctx context.Context, id string) error {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return errs.NotFound()
		}
		res := r.store.DB.WithContext(ctx).Where("id = ?", id).Delete(&promptTemplateRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.prompts {
		if r.prompts[i].ID == id {
			r.prompts = append(r.prompts[:i], r.prompts[i+1:]...)
			return nil
		}
	}
	return errs.NotFound()
}

func (r *Repo) ListPromptSources(ctx context.Context) ([]service.PromptSource, error) {
	if r.dbEnabled() {
		var rows []promptSourceRow
		if err := r.store.DB.WithContext(ctx).Order("created_at ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.PromptSource, 0, len(rows))
		for _, row := range rows {
			synced := ""
			if row.LastSyncedAt != nil {
				synced = row.LastSyncedAt.UTC().Format(time.RFC3339)
			}
			out = append(out, service.PromptSource{
				ID:           row.ID,
				Name:         row.Name,
				URL:          row.URL,
				Homepage:     row.Homepage,
				Category:     row.Category,
				IsEnabled:    row.IsEnabled,
				IsBuiltin:    row.IsBuiltin,
				CachedCount:  row.CachedCount,
				LastSyncedAt: synced,
				LastError:    row.LastError,
			})
		}
		return out, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.PromptSource, len(r.sources))
	copy(out, r.sources)
	return out, nil
}

func (r *Repo) GetPromptSource(ctx context.Context, id string) (*service.PromptSource, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return nil, errs.NotFound()
		}
		var row promptSourceRow
		if err := r.store.DB.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		synced := ""
		if row.LastSyncedAt != nil {
			synced = row.LastSyncedAt.UTC().Format(time.RFC3339)
		}
		return &service.PromptSource{
			ID:           row.ID,
			Name:         row.Name,
			URL:          row.URL,
			Homepage:     row.Homepage,
			Category:     row.Category,
			IsEnabled:    row.IsEnabled,
			IsBuiltin:    row.IsBuiltin,
			CachedCount:  row.CachedCount,
			LastSyncedAt: synced,
			LastError:    row.LastError,
		}, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.sources {
		if r.sources[i].ID == id {
			cp := r.sources[i]
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) SavePromptSource(ctx context.Context, src service.PromptSource) error {
	if !uuidv7.IsValid(src.ID) {
		src.ID = uuidv7.New()
	}
	if r.dbEnabled() {
		now := time.Now()
		var syncedPtr *time.Time
		if src.LastSyncedAt != "" {
			if parsed, err := time.Parse(time.RFC3339, src.LastSyncedAt); err == nil {
				syncedPtr = &parsed
			}
		}
		row := promptSourceRow{
			ID:           src.ID,
			Name:         src.Name,
			URL:          src.URL,
			Homepage:     src.Homepage,
			Category:     src.Category,
			IsEnabled:    src.IsEnabled,
			IsBuiltin:    src.IsBuiltin,
			CachedCount:  src.CachedCount,
			LastSyncedAt: syncedPtr,
			LastError:    src.LastError,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "url", "homepage", "category", "is_enabled", "cached_count", "last_synced_at", "last_error", "updated_at"}),
		}).Create(&row).Error
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.sources {
		if r.sources[i].ID == src.ID {
			r.sources[i] = src
			return nil
		}
	}
	r.sources = append(r.sources, src)
	return nil
}

func (r *Repo) DeletePromptSource(ctx context.Context, id string) error {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return errs.NotFound()
		}
		res := r.store.DB.WithContext(ctx).Where("id = ?", id).Delete(&promptSourceRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.sources {
		if r.sources[i].ID == id {
			r.sources = append(r.sources[:i], r.sources[i+1:]...)
			return nil
		}
	}
	return errs.NotFound()
}

func (r *Repo) ListModerationRecords(ctx context.Context, limit int) ([]service.ModerationRecord, error) {
	if limit <= 0 {
		limit = 500
	}
	if r.dbEnabled() {
		var rows []moderationRow
		if err := r.store.DB.WithContext(ctx).Order("created_at DESC").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.ModerationRecord, 0, len(rows))
		for _, row := range rows {
			uid := ""
			if row.UserID != nil {
				uid = *row.UserID
			}
			if uid == "" {
				uid = row.UserPhone
			}
			out = append(out, service.ModerationRecord{
				ID:         row.ID,
				UserID:     uid,
				UserPhone:  row.UserPhone,
				Content:    row.Content,
				Decision:   row.Decision,
				Reason:     row.Reason,
				ReviewerID: row.ReviewerID,
				ReviewNote: row.ReviewNote,
				ReviewedAt: row.ReviewedAt,
				CreatedAt:  row.CreatedAt,
			})
		}
		return out, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.ModerationRecord, len(r.moderations))
	copy(out, r.moderations)
	return out, nil
}

func (r *Repo) GetModerationRecord(ctx context.Context, id string) (*service.ModerationRecord, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return nil, errs.NotFound()
		}
		var row moderationRow
		if err := r.store.DB.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		uid := ""
		if row.UserID != nil {
			uid = *row.UserID
		}
		return &service.ModerationRecord{
			ID:         row.ID,
			UserID:     uid,
			UserPhone:  row.UserPhone,
			Content:    row.Content,
			Decision:   row.Decision,
			Reason:     row.Reason,
			ReviewerID: row.ReviewerID,
			ReviewNote: row.ReviewNote,
			ReviewedAt: row.ReviewedAt,
			CreatedAt:  row.CreatedAt,
		}, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.moderations {
		if r.moderations[i].ID == id {
			cp := r.moderations[i]
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) SaveModerationRecord(ctx context.Context, rec service.ModerationRecord) error {
	if !uuidv7.IsValid(rec.ID) {
		rec.ID = uuidv7.New()
	}
	now := time.Now()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = now
	}
	if r.dbEnabled() {
		var uidPtr *string
		if uuidv7.IsValid(rec.UserID) {
			v := rec.UserID
			uidPtr = &v
		}
		row := moderationRow{
			ID:         rec.ID,
			UserID:     uidPtr,
			UserPhone:  rec.UserPhone,
			Content:    rec.Content,
			Decision:   rec.Decision,
			Reason:     rec.Reason,
			ReviewerID: rec.ReviewerID,
			ReviewNote: rec.ReviewNote,
			ReviewedAt: rec.ReviewedAt,
			CreatedAt:  rec.CreatedAt,
			UpdatedAt:  now,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.moderations {
		if r.moderations[i].ID == rec.ID {
			r.moderations[i] = rec
			return nil
		}
	}
	r.moderations = append([]service.ModerationRecord{rec}, r.moderations...)
	return nil
}

func (r *Repo) DeleteModerationRecord(ctx context.Context, id string) error {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return errs.NotFound()
		}
		res := r.store.DB.WithContext(ctx).Where("id = ?", id).Delete(&moderationRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.moderations {
		if r.moderations[i].ID == id {
			r.moderations = append(r.moderations[:i], r.moderations[i+1:]...)
			return nil
		}
	}
	return errs.NotFound()
}

func fromAnnouncementRow(row announcementRow) service.Announcement {
	var tMap, cMap map[string]string
	_ = json.Unmarshal(row.TitleI18n, &tMap)
	_ = json.Unmarshal(row.ContentI18n, &cMap)
	lvl := strings.TrimSpace(row.Level)
	if lvl == "" {
		lvl = "info"
	}
	tc := strings.TrimSpace(row.TargetClient)
	if tc == "" {
		tc = "all"
	}
	startsAt := row.StartsAt
	if startsAt.IsZero() {
		startsAt = row.CreatedAt
	}
	return service.Announcement{
		ID:           row.ID,
		Title:        row.Title,
		TitleI18n:    tMap,
		Content:      row.Content,
		ContentI18n:  cMap,
		Level:        lvl,
		TargetClient: tc,
		IsActive:     row.IsActive,
		StartsAt:     startsAt,
		EndsAt:       row.EndsAt,
		CreatedAt:    row.CreatedAt,
	}
}

func (r *Repo) ListAnnouncements(ctx context.Context, activeOnly bool) ([]service.Announcement, error) {
	now := time.Now()
	if r.dbEnabled() {
		q := r.store.DB.WithContext(ctx).Order("created_at DESC")
		if activeOnly {
			q = q.Where("is_active = TRUE AND (starts_at IS NULL OR starts_at <= ?) AND (ends_at IS NULL OR ends_at > ?)", now, now)
		}
		var rows []announcementRow
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.Announcement, 0, len(rows))
		for _, row := range rows {
			out = append(out, fromAnnouncementRow(row))
		}
		return out, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.Announcement, 0, len(r.announcements))
	for _, a := range r.announcements {
		if activeOnly {
			if !a.IsActive {
				continue
			}
			if !a.StartsAt.IsZero() && a.StartsAt.After(now) {
				continue
			}
			if a.EndsAt != nil && !a.EndsAt.After(now) {
				continue
			}
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *Repo) GetAnnouncement(ctx context.Context, id string) (*service.Announcement, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return nil, errs.NotFound()
		}
		var row announcementRow
		if err := r.store.DB.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		ann := fromAnnouncementRow(row)
		return &ann, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.announcements {
		if r.announcements[i].ID == id {
			cp := r.announcements[i]
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) SaveAnnouncement(ctx context.Context, ann service.Announcement) error {
	if !uuidv7.IsValid(ann.ID) {
		ann.ID = uuidv7.New()
	}
	if ann.CreatedAt.IsZero() {
		ann.CreatedAt = time.Now()
	}
	if ann.StartsAt.IsZero() {
		ann.StartsAt = ann.CreatedAt
	}
	if strings.TrimSpace(ann.Level) == "" {
		ann.Level = "info"
	}
	if strings.TrimSpace(ann.TargetClient) == "" {
		ann.TargetClient = "all"
	}
	if r.dbEnabled() {
		row := announcementRow{
			ID:           ann.ID,
			Title:        ann.Title,
			TitleI18n:    marshalJSONOr(ann.TitleI18n, "{}"),
			Content:      ann.Content,
			ContentI18n:  marshalJSONOr(ann.ContentI18n, "{}"),
			Level:        ann.Level,
			TargetClient: ann.TargetClient,
			IsActive:     ann.IsActive,
			StartsAt:     ann.StartsAt,
			EndsAt:       ann.EndsAt,
			CreatedAt:    ann.CreatedAt,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.announcements {
		if r.announcements[i].ID == ann.ID {
			r.announcements[i] = ann
			return nil
		}
	}
	r.announcements = append([]service.Announcement{ann}, r.announcements...)
	return nil
}

func (r *Repo) DeleteAnnouncement(ctx context.Context, id string) error {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return errs.NotFound()
		}
		res := r.store.DB.WithContext(ctx).Where("id = ?", id).Delete(&announcementRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.announcements {
		if r.announcements[i].ID == id {
			r.announcements = append(r.announcements[:i], r.announcements[i+1:]...)
			return nil
		}
	}
	return errs.NotFound()
}

func (r *Repo) CountCommunityCanvases(ctx context.Context) (int64, error) {
	if r.dbEnabled() {
		var cnt int64
		err := r.store.DB.WithContext(ctx).Model(&communityCanvasRow{}).Count(&cnt).Error
		return cnt, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return int64(len(r.community)), nil
}

const communitySummarySelectSQL = `id, share_code, source_project_id, author_id, author_phone, author_name, is_official, title, summary, category, aspect_ratio, cover_url, node_count, connection_count, models_used,
jsonb_build_object(
	'nodes', COALESCE((
		SELECT jsonb_agg(jsonb_build_object('id', n->'id', 'type', n->'type', 'title', n->'title', 'width', n->'width', 'height', n->'height', 'position', n->'position'))
		FROM (SELECT value AS n FROM jsonb_array_elements(COALESCE(canvas_snapshot->'nodes', '[]'::jsonb)) LIMIT 16) sub_n
	), '[]'::jsonb),
	'connections', COALESCE((
		SELECT jsonb_agg(jsonb_build_object('id', c->'id', 'fromNodeId', c->'fromNodeId', 'toNodeId', c->'toNodeId'))
		FROM (SELECT value AS c FROM jsonb_array_elements(COALESCE(canvas_snapshot->'connections', '[]'::jsonb)) LIMIT 24) sub_c
	), '[]'::jsonb)
) AS canvas_snapshot,
visibility, status, is_featured, like_count, comment_count, remix_count, created_at, updated_at`

func (r *Repo) ListCommunityCanvases(ctx context.Context) ([]service.CommunityCanvas, error) {
	if r.dbEnabled() {
		var rows []communityCanvasRow
		if err := r.store.DB.WithContext(ctx).Select(communitySummarySelectSQL).Order("created_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.CommunityCanvas, 0, len(rows))
		for _, row := range rows {
			item := fromCommunityCanvasRow(row)
			item.CanvasSnapshot = nil
			out = append(out, item)
		}
		return out, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.CommunityCanvas, len(r.community))
	copy(out, r.community)
	return out, nil
}

func (r *Repo) FindCommunityCanvas(ctx context.Context, idOrShareCode string) (*service.CommunityCanvas, error) {
	needle := strings.TrimSpace(idOrShareCode)
	if needle == "" {
		return nil, errs.NotFound()
	}
	upper := strings.ToUpper(needle)
	if r.dbEnabled() {
		var row communityCanvasRow
		q := r.store.DB.WithContext(ctx)
		if uuidv7.IsValid(needle) {
			q = q.Where("id = ? OR UPPER(share_code) = ?", needle, upper)
		} else {
			q = q.Where("UPPER(share_code) = ?", upper)
		}
		if err := q.First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		cp := fromCommunityCanvasRow(row)
		return &cp, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.community {
		if r.community[i].ID == needle || strings.ToUpper(r.community[i].ShareCode) == upper {
			cp := r.community[i]
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) FindCommunityCanvasBySource(ctx context.Context, authorID, authorPhone, sourceProjectID string) (*service.CommunityCanvas, error) {
	src := strings.TrimSpace(sourceProjectID)
	if src == "" {
		return nil, errs.NotFound()
	}
	if r.dbEnabled() {
		var row communityCanvasRow
		q := r.store.DB.WithContext(ctx).Where("source_project_id = ?", src)
		if uuidv7.IsValid(authorID) {
			q = q.Where("author_id = ?", authorID)
		} else if authorPhone != "" {
			q = q.Where("author_phone = ?", authorPhone)
		} else {
			return nil, errs.NotFound()
		}
		if err := q.First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		cp := fromCommunityCanvasRow(row)
		return &cp, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.community {
		it := r.community[i]
		if it.SourceProjectID != src {
			continue
		}
		if uuidv7.IsValid(it.AuthorID) && uuidv7.IsValid(authorID) {
			if it.AuthorID == authorID {
				cp := it
				return &cp, nil
			}
			continue
		}
		if uuidv7.IsValid(it.AuthorID) {
			continue
		}
		if (authorID != "" && (it.AuthorID == authorID || it.AuthorPhone == authorID)) ||
			(authorPhone != "" && (it.AuthorPhone == authorPhone || it.AuthorID == authorPhone)) {
			cp := it
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) SaveCommunityCanvas(ctx context.Context, item service.CommunityCanvas) error {
	if !uuidv7.IsValid(item.ID) {
		item.ID = uuidv7.New()
	}
	if r.dbEnabled() {
		authorUUID := item.AuthorID
		if !uuidv7.IsValid(authorUUID) {
			authorUUID = fallbackAuthorUUID
		}
		snapBytes := []byte(item.CanvasSnapshot)
		if len(snapBytes) == 0 {
			snapBytes = []byte("{}")
		}
		row := communityCanvasRow{
			ID:              item.ID,
			ShareCode:       item.ShareCode,
			SourceProjectID: item.SourceProjectID,
			AuthorID:        authorUUID,
			AuthorPhone:     item.AuthorPhone,
			AuthorName:      item.AuthorName,
			IsOfficial:      item.IsOfficial,
			Title:           item.Title,
			Summary:         item.Summary,
			Category:        item.Category,
			AspectRatio:     item.AspectRatio,
			CoverURL:        item.CoverURL,
			NodeCount:       item.NodeCount,
			ConnectionCount: item.ConnectionCount,
			ModelsUsed:      marshalJSONOr(item.ModelsUsed, "[]"),
			CanvasSnapshot:  snapBytes,
			Visibility:      item.Visibility,
			Status:          item.Status,
			IsFeatured:      item.IsFeatured,
			LikeCount:       item.LikeCount,
			CommentCount:    item.CommentCount,
			RemixCount:      item.RemixCount,
			CreatedAt:       item.CreatedAt,
			UpdatedAt:       item.UpdatedAt,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.community {
		if r.community[i].ID == item.ID {
			r.community[i] = item
			return nil
		}
	}
	r.community = append([]service.CommunityCanvas{item}, r.community...)
	return nil
}

func (r *Repo) DeleteCommunityCanvas(ctx context.Context, id string) error {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return errs.NotFound()
		}
		return r.store.DB.WithContext(ctx).Where("id = ?", id).Delete(&communityCanvasRow{}).Error
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.community {
		if r.community[i].ID == id {
			r.community = append(r.community[:i], r.community[i+1:]...)
			delete(r.communityLikes, id)
			delete(r.communityComments, id)
			return nil
		}
	}
	return errs.NotFound()
}

func (r *Repo) ListLikedCanvasIDs(ctx context.Context, userKey string) (map[string]bool, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(userKey) {
			return map[string]bool{}, nil
		}
		var rows []communityLikeRow
		if err := r.store.DB.WithContext(ctx).Where("user_id = ?", userKey).Find(&rows).Error; err != nil {
			return nil, err
		}
		res := make(map[string]bool, len(rows))
		for _, row := range rows {
			res[row.CanvasID] = true
		}
		return res, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	res := make(map[string]bool)
	for cid, bucket := range r.communityLikes {
		if bucket[userKey] {
			res[cid] = true
		}
	}
	return res, nil
}

func (r *Repo) ToggleCommunityLike(ctx context.Context, canvasID, userKey string) (bool, int, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(canvasID) || !uuidv7.IsValid(userKey) {
			return false, 0, errs.BadRequest()
		}
		var liked bool
		var count int
		err := r.store.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var canvas communityCanvasRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", canvasID).First(&canvas).Error; err != nil {
				return errs.NotFound()
			}
			var existing int64
			_ = tx.Model(&communityLikeRow{}).Where("canvas_id = ? AND user_id = ?", canvasID, userKey).Count(&existing).Error
			if existing > 0 {
				if err := tx.Where("canvas_id = ? AND user_id = ?", canvasID, userKey).Delete(&communityLikeRow{}).Error; err != nil {
					return err
				}
				if canvas.LikeCount > 0 {
					canvas.LikeCount--
				}
				liked = false
			} else {
				lr := communityLikeRow{CanvasID: canvasID, UserID: userKey, CreatedAt: time.Now()}
				if err := tx.Create(&lr).Error; err != nil {
					return err
				}
				canvas.LikeCount++
				liked = true
			}
			count = canvas.LikeCount
			return tx.Model(&communityCanvasRow{}).Where("id = ?", canvasID).Updates(map[string]any{
				"like_count": count,
				"updated_at": time.Now(),
			}).Error
		})
		return liked, count, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	idx := -1
	for i := range r.community {
		if r.community[i].ID == canvasID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false, 0, errs.NotFound()
	}
	bucket := r.communityLikes[canvasID]
	if bucket == nil {
		bucket = make(map[string]bool)
		r.communityLikes[canvasID] = bucket
	}
	var liked bool
	if bucket[userKey] {
		delete(bucket, userKey)
		if r.community[idx].LikeCount > 0 {
			r.community[idx].LikeCount--
		}
		liked = false
	} else {
		bucket[userKey] = true
		r.community[idx].LikeCount++
		liked = true
	}
	r.community[idx].UpdatedAt = time.Now()
	return liked, r.community[idx].LikeCount, nil
}

func (r *Repo) IncrementCommunityRemix(ctx context.Context, canvasID string) (int, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(canvasID) {
			return 0, errs.NotFound()
		}
		var newCount int
		err := r.store.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var canvas communityCanvasRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", canvasID).First(&canvas).Error; err != nil {
				return errs.NotFound()
			}
			newCount = canvas.RemixCount + 1
			return tx.Model(&communityCanvasRow{}).Where("id = ?", canvasID).Updates(map[string]any{
				"remix_count": newCount,
				"updated_at":  time.Now(),
			}).Error
		})
		return newCount, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.community {
		if r.community[i].ID == canvasID {
			r.community[i].RemixCount++
			r.community[i].UpdatedAt = time.Now()
			return r.community[i].RemixCount, nil
		}
	}
	return 0, errs.NotFound()
}

func (r *Repo) ListCommunityComments(ctx context.Context, canvasID string) ([]service.CommunityComment, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(canvasID) {
			return []service.CommunityComment{}, nil
		}
		var rows []communityCommentRow
		if err := r.store.DB.WithContext(ctx).Where("canvas_id = ?", canvasID).Order("created_at ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.CommunityComment, 0, len(rows))
		for _, row := range rows {
			pid := ""
			if row.ParentID != nil {
				pid = *row.ParentID
			}
			out = append(out, service.CommunityComment{
				ID:          row.ID,
				CanvasID:    row.CanvasID,
				AuthorID:    row.AuthorID,
				AuthorPhone: row.AuthorPhone,
				AuthorName:  row.AuthorName,
				Content:     row.Content,
				ParentID:    pid,
				CreatedAt:   row.CreatedAt,
			})
		}
		return out, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.communityComments[canvasID]
	out := make([]service.CommunityComment, len(list))
	copy(out, list)
	return out, nil
}

func (r *Repo) AddCommunityComment(ctx context.Context, cm service.CommunityComment) error {
	if !uuidv7.IsValid(cm.ID) {
		cm.ID = uuidv7.New()
	}
	if r.dbEnabled() {
		authorUUID := cm.AuthorID
		if !uuidv7.IsValid(authorUUID) {
			authorUUID = fallbackAuthorUUID
		}
		var parentPtr *string
		if uuidv7.IsValid(cm.ParentID) {
			p := cm.ParentID
			parentPtr = &p
		}
		return r.store.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			row := communityCommentRow{
				ID:          cm.ID,
				CanvasID:    cm.CanvasID,
				AuthorID:    authorUUID,
				AuthorPhone: cm.AuthorPhone,
				AuthorName:  cm.AuthorName,
				Content:     cm.Content,
				ParentID:    parentPtr,
				CreatedAt:   cm.CreatedAt,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			var cnt int64
			_ = tx.Model(&communityCommentRow{}).Where("canvas_id = ?", cm.CanvasID).Count(&cnt).Error
			return tx.Model(&communityCanvasRow{}).Where("id = ?", cm.CanvasID).Updates(map[string]any{
				"comment_count": int(cnt),
				"updated_at":    time.Now(),
			}).Error
		})
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.communityComments[cm.CanvasID] = append(r.communityComments[cm.CanvasID], cm)
	for i := range r.community {
		if r.community[i].ID == cm.CanvasID {
			r.community[i].CommentCount = len(r.communityComments[cm.CanvasID])
			r.community[i].UpdatedAt = time.Now()
			break
		}
	}
	return nil
}

func (r *Repo) DeleteCommunityComment(ctx context.Context, canvasID, commentID string) (*service.CommunityComment, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(canvasID) || !uuidv7.IsValid(commentID) {
			return nil, errs.NotFound()
		}
		var deleted service.CommunityComment
		err := r.store.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var row communityCommentRow
			if err := tx.Where("canvas_id = ? AND id = ?", canvasID, commentID).First(&row).Error; err != nil {
				return errs.NotFound()
			}
			deleted = service.CommunityComment{
				ID:          row.ID,
				CanvasID:    row.CanvasID,
				AuthorID:    row.AuthorID,
				AuthorPhone: row.AuthorPhone,
				AuthorName:  row.AuthorName,
				Content:     row.Content,
				CreatedAt:   row.CreatedAt,
			}
			if err := tx.Where("id = ?", commentID).Delete(&communityCommentRow{}).Error; err != nil {
				return err
			}
			var cnt int64
			_ = tx.Model(&communityCommentRow{}).Where("canvas_id = ?", canvasID).Count(&cnt).Error
			return tx.Model(&communityCanvasRow{}).Where("id = ?", canvasID).Updates(map[string]any{
				"comment_count": int(cnt),
				"updated_at":    time.Now(),
			}).Error
		})
		if err != nil {
			return nil, err
		}
		return &deleted, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.communityComments[canvasID]
	for i, cm := range list {
		if cm.ID == commentID {
			r.communityComments[canvasID] = append(list[:i], list[i+1:]...)
			for j := range r.community {
				if r.community[j].ID == canvasID {
					r.community[j].CommentCount = len(r.communityComments[canvasID])
					r.community[j].UpdatedAt = time.Now()
					break
				}
			}
			return &cm, nil
		}
	}
	return nil, errs.NotFound()
}
