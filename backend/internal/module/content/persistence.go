package content

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
	ID        string    `gorm:"column:id;primaryKey"`
	UserPhone string    `gorm:"column:user_phone"`
	Content   string    `gorm:"column:content"`
	Decision  string    `gorm:"column:decision"`
	Reason    string    `gorm:"column:reason"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (moderationRow) TableName() string { return "moderation_records" }

type announcementRow struct {
	ID          string     `gorm:"column:id;primaryKey"`
	Title       string     `gorm:"column:title"`
	TitleI18n   []byte     `gorm:"column:title_i18n;type:jsonb"`
	Content     string     `gorm:"column:content"`
	ContentI18n []byte     `gorm:"column:content_i18n;type:jsonb"`
	IsActive    bool       `gorm:"column:is_active"`
	StartsAt    time.Time  `gorm:"column:starts_at"`
	EndsAt      *time.Time `gorm:"column:ends_at"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
}

func (announcementRow) TableName() string { return "announcements" }

type appReleaseRow struct {
	ID           string    `gorm:"column:id;primaryKey"`
	Platform     string    `gorm:"column:platform"`
	Version      string    `gorm:"column:version"`
	MinVersion   string    `gorm:"column:min_version"`
	DownloadURL  string    `gorm:"column:download_url"`
	ReleaseNotes string    `gorm:"column:release_notes"`
	IsMandatory  bool      `gorm:"column:is_mandatory"`
	PublishedAt  time.Time `gorm:"column:published_at"`
}

func (appReleaseRow) TableName() string { return "app_releases" }

type communityCanvasRow struct {
	ID              string    `gorm:"column:id;primaryKey"`
	ShareCode       string    `gorm:"column:share_code"`
	SourceProjectID string    `gorm:"column:source_project_id"`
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
	UserPhone string    `gorm:"column:user_phone;primaryKey"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (communityLikeRow) TableName() string { return "community_canvas_likes" }

type communityCommentRow struct {
	ID          string    `gorm:"column:id;primaryKey"`
	CanvasID    string    `gorm:"column:canvas_id"`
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

func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	// 1. Prompt templates
	var ptRows []promptTemplateRow
	if err := db.Order("created_at ASC").Find(&ptRows).Error; err != nil {
		return err
	}
	if len(ptRows) == 0 {
		if database.ClaimSeedOnce(db, "prompt_templates") {
			for _, tpl := range s.prompts {
				s.persistPromptLocked(tpl)
			}
		} else {
			s.prompts = []PromptTemplate{}
		}
	} else {
		_ = database.ClaimSeedOnce(db, "prompt_templates")
		s.prompts = make([]PromptTemplate, 0, len(ptRows))
		for _, r := range ptRows {
			var i18nMap map[string]string
			var tags []string
			_ = json.Unmarshal(r.TitleI18n, &i18nMap)
			_ = json.Unmarshal(r.Tags, &tags)
			s.prompts = append(s.prompts, PromptTemplate{
				ID:          r.ID,
				Category:    r.Category,
				Title:       r.Title,
				TitleI18n:   i18nMap,
				Prompt:      r.Prompt,
				MediaType:   r.MediaType,
				Tags:        tags,
				IsPublished: r.IsPublished,
			})
		}
	}

	// 2. Prompt sources
	var psRows []promptSourceRow
	if err := db.Order("created_at ASC").Find(&psRows).Error; err != nil {
		return err
	}
	if len(psRows) == 0 {
		if database.ClaimSeedOnce(db, "prompt_sources") {
			for _, src := range s.sources {
				s.persistPromptSourceLocked(src)
			}
		} else {
			s.sources = []PromptSource{}
		}
	} else {
		_ = database.ClaimSeedOnce(db, "prompt_sources")
		s.sources = make([]PromptSource, 0, len(psRows))
		for _, r := range psRows {
			synced := ""
			if r.LastSyncedAt != nil {
				synced = r.LastSyncedAt.UTC().Format(time.RFC3339)
			}
			s.sources = append(s.sources, PromptSource{
				ID:           r.ID,
				Name:         r.Name,
				URL:          r.URL,
				Homepage:     r.Homepage,
				Category:     r.Category,
				IsEnabled:    r.IsEnabled,
				IsBuiltin:    r.IsBuiltin,
				CachedCount:  r.CachedCount,
				LastSyncedAt: synced,
				LastError:    r.LastError,
			})
		}
	}

	// 3. Moderation records
	var modRows []moderationRow
	if err := db.Order("created_at DESC").Limit(500).Find(&modRows).Error; err == nil && len(modRows) > 0 {
		s.moderations = make([]ModerationRecord, 0, len(modRows))
		for _, r := range modRows {
			s.moderations = append(s.moderations, ModerationRecord{
				ID:        r.ID,
				UserID:    r.UserPhone,
				Content:   r.Content,
				Decision:  r.Decision,
				Reason:    r.Reason,
				CreatedAt: r.CreatedAt,
			})
		}
	}

	// 4. Announcements
	var annRows []announcementRow
	if err := db.Order("created_at DESC").Find(&annRows).Error; err != nil {
		return err
	}
	if len(annRows) == 0 {
		if database.ClaimSeedOnce(db, "announcements") {
			for _, a := range s.announcements {
				s.persistAnnouncementLocked(a)
			}
		} else {
			s.announcements = []Announcement{}
		}
	} else {
		_ = database.ClaimSeedOnce(db, "announcements")
		s.announcements = make([]Announcement, 0, len(annRows))
		for _, r := range annRows {
			var tMap, cMap map[string]string
			_ = json.Unmarshal(r.TitleI18n, &tMap)
			_ = json.Unmarshal(r.ContentI18n, &cMap)
			s.announcements = append(s.announcements, Announcement{
				ID:          r.ID,
				Title:       r.Title,
				TitleI18n:   tMap,
				Content:     r.Content,
				ContentI18n: cMap,
				IsActive:    r.IsActive,
				CreatedAt:   r.CreatedAt,
			})
		}
	}

	// 5. App releases
	var relRows []appReleaseRow
	if err := db.Order("published_at DESC").Find(&relRows).Error; err != nil {
		return err
	}
	if len(relRows) == 0 {
		if database.ClaimSeedOnce(db, "app_releases") {
			for _, rel := range s.releases {
				s.persistReleaseLocked(rel)
			}
		} else {
			s.releases = []AppRelease{}
		}
	} else {
		_ = database.ClaimSeedOnce(db, "app_releases")
		s.releases = make([]AppRelease, 0, len(relRows))
		for _, r := range relRows {
			s.releases = append(s.releases, AppRelease{
				ID:           r.ID,
				Platform:     r.Platform,
				Version:      r.Version,
				MinVersion:   r.MinVersion,
				DownloadURL:  r.DownloadURL,
				ReleaseNotes: r.ReleaseNotes,
				IsMandatory:  r.IsMandatory,
				PublishedAt:  r.PublishedAt,
			})
		}
	}

	// 6. Community canvases, likes, and comments
	var ccRows []communityCanvasRow
	if err := db.Order("created_at DESC").Find(&ccRows).Error; err != nil {
		return err
	}
	if len(ccRows) == 0 {
		if database.ClaimSeedOnce(db, "community_canvases") {
			for _, item := range s.community {
				s.persistCommunityCanvasLocked(item)
				for _, cm := range s.communityComments[item.ID] {
					s.persistCommunityCommentLocked(cm)
				}
			}
		} else {
			s.community = []*CommunityCanvas{}
			s.communityLikes = make(map[string]map[string]bool)
			s.communityComments = make(map[string][]CommunityComment)
		}
	} else {
		_ = database.ClaimSeedOnce(db, "community_canvases")
		s.community = make([]*CommunityCanvas, 0, len(ccRows))
		s.communityLikes = make(map[string]map[string]bool)
		s.communityComments = make(map[string][]CommunityComment)

		for _, r := range ccRows {
			var models []string
			_ = json.Unmarshal(r.ModelsUsed, &models)
			if models == nil {
				models = []string{}
			}
			summaryParsed, _ := sanitizeAndSummarizeSnapshot(r.CanvasSnapshot, r.Title)
			pNodes := summaryParsed.previewNodes
			pEdges := summaryParsed.previewEdges
			snap := json.RawMessage(r.CanvasSnapshot)
			s.community = append(s.community, &CommunityCanvas{
				ID:              r.ID,
				ShareCode:       r.ShareCode,
				SourceProjectID: r.SourceProjectID,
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
			})
		}

		var likeRows []communityLikeRow
		if err := db.Find(&likeRows).Error; err == nil {
			for _, lr := range likeRows {
				if s.communityLikes[lr.CanvasID] == nil {
					s.communityLikes[lr.CanvasID] = make(map[string]bool)
				}
				s.communityLikes[lr.CanvasID][lr.UserPhone] = true
			}
		}
		var cmRows []communityCommentRow
		if err := db.Order("created_at ASC").Find(&cmRows).Error; err == nil {
			for _, cr := range cmRows {
				pid := ""
				if cr.ParentID != nil {
					pid = *cr.ParentID
				}
				s.communityComments[cr.CanvasID] = append(s.communityComments[cr.CanvasID], CommunityComment{
					ID:          cr.ID,
					CanvasID:    cr.CanvasID,
					AuthorPhone: cr.AuthorPhone,
					AuthorName:  cr.AuthorName,
					Content:     cr.Content,
					ParentID:    pid,
					CreatedAt:   cr.CreatedAt,
				})
			}
		}
	}
	return nil
}

func (s *Service) persistPromptLocked(tpl PromptTemplate) {
	if s.db == nil {
		return
	}
	now := time.Now()
	row := promptTemplateRow{
		ID:          tpl.ID,
		Category:    tpl.Category,
		Title:       tpl.Title,
		TitleI18n:   marshalJSONOr(tpl.TitleI18n, "{}"),
		Prompt:      tpl.Prompt,
		MediaType:   tpl.MediaType,
		Tags:        marshalJSONOr(tpl.Tags, "[]"),
		IsPublished: tpl.IsPublished,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"category", "title", "title_i18n", "prompt", "media_type", "tags", "is_published", "updated_at"}),
	}).Create(&row).Error
}

func (s *Service) persistPromptSourceLocked(src PromptSource) {
	if s.db == nil {
		return
	}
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
	_ = s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "url", "homepage", "category", "is_enabled", "cached_count", "last_synced_at", "last_error", "updated_at"}),
	}).Create(&row).Error
}

func (s *Service) deletePersistedPromptSourceLocked(id string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", id).Delete(&promptSourceRow{}).Error
}

func (s *Service) persistModerationLocked(rec ModerationRecord) {
	if s.db == nil {
		return
	}
	now := time.Now()
	created := rec.CreatedAt
	if created.IsZero() {
		created = now
	}
	row := moderationRow{
		ID:        rec.ID,
		UserPhone: rec.UserID,
		Content:   rec.Content,
		Decision:  rec.Decision,
		Reason:    rec.Reason,
		CreatedAt: created,
		UpdatedAt: now,
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) persistAnnouncementLocked(ann Announcement) {
	if s.db == nil {
		return
	}
	created := ann.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	row := announcementRow{
		ID:          ann.ID,
		Title:       ann.Title,
		TitleI18n:   marshalJSONOr(ann.TitleI18n, "{}"),
		Content:     ann.Content,
		ContentI18n: marshalJSONOr(ann.ContentI18n, "{}"),
		IsActive:    ann.IsActive,
		StartsAt:    created,
		CreatedAt:   created,
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) persistReleaseLocked(rel AppRelease) {
	if s.db == nil {
		return
	}
	pub := rel.PublishedAt
	if pub.IsZero() {
		pub = time.Now()
	}
	row := appReleaseRow{
		ID:           rel.ID,
		Platform:     rel.Platform,
		Version:      rel.Version,
		MinVersion:   rel.MinVersion,
		DownloadURL:  rel.DownloadURL,
		ReleaseNotes: rel.ReleaseNotes,
		IsMandatory:  rel.IsMandatory,
		PublishedAt:  pub,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "platform"}, {Name: "version"}},
		DoUpdates: clause.AssignmentColumns([]string{"min_version", "download_url", "release_notes", "is_mandatory", "published_at"}),
	}).Create(&row).Error
}

func (s *Service) persistCommunityCanvasLocked(item *CommunityCanvas) {
	if s.db == nil || item == nil {
		return
	}
	snapBytes := []byte(item.CanvasSnapshot)
	if len(snapBytes) == 0 {
		snapBytes = []byte("{}")
	}
	row := communityCanvasRow{
		ID:              item.ID,
		ShareCode:       item.ShareCode,
		SourceProjectID: item.SourceProjectID,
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
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) deletePersistedCommunityCanvasLocked(id string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", id).Delete(&communityCanvasRow{}).Error
}

func (s *Service) persistCommunityLikeLocked(canvasID, userPhone string, liked bool) {
	if s.db == nil {
		return
	}
	if liked {
		lr := communityLikeRow{CanvasID: canvasID, UserPhone: userPhone, CreatedAt: time.Now()}
		_ = s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&lr).Error
	} else {
		_ = s.db.Where("canvas_id = ? AND user_phone = ?", canvasID, userPhone).Delete(&communityLikeRow{}).Error
	}
}

func (s *Service) persistCommunityCommentLocked(cm CommunityComment) {
	if s.db == nil {
		return
	}
	var parentPtr *string
	if strings.TrimSpace(cm.ParentID) != "" {
		p := strings.TrimSpace(cm.ParentID)
		parentPtr = &p
	}
	row := communityCommentRow{
		ID:          cm.ID,
		CanvasID:    cm.CanvasID,
		AuthorPhone: cm.AuthorPhone,
		AuthorName:  cm.AuthorName,
		Content:     cm.Content,
		ParentID:    parentPtr,
		CreatedAt:   cm.CreatedAt,
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) deletePersistedCommunityCommentLocked(commentID string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", commentID).Delete(&communityCommentRow{}).Error
}

func (s *Service) deletePersistedPromptLocked(id string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", id).Delete(&promptTemplateRow{}).Error
}

func (s *Service) deletePersistedModerationLocked(id string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", id).Delete(&moderationRow{}).Error
}

func (s *Service) deletePersistedAnnouncementLocked(id string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", id).Delete(&announcementRow{}).Error
}

func (s *Service) deletePersistedReleaseLocked(id string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", id).Delete(&appReleaseRow{}).Error
}
