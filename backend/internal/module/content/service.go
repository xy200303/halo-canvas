package content

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
	"gorm.io/gorm"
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
}

// PromptSource represents a backend-managed external prompt feed configured by admins (hidden from client settings).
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

// PromptFeedItem aligns directly with the desktop workbench prompt schema for zero-friction rendering.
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
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Content   string    `json:"content"`
	Decision  string    `json:"decision"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

type Announcement struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	TitleI18n   map[string]string `json:"title_i18n"`
	Content     string            `json:"content"`
	ContentI18n map[string]string `json:"content_i18n"`
	IsActive    bool              `json:"is_active"`
	CreatedAt   time.Time         `json:"created_at"`
}

type AppRelease struct {
	ID           string    `json:"id"`
	Platform     string    `json:"platform"`
	Version      string    `json:"version"`
	MinVersion   string    `json:"min_version"`
	DownloadURL  string    `json:"download_url"`
	ReleaseNotes string    `json:"release_notes"`
	IsMandatory  bool      `json:"is_mandatory"`
	PublishedAt  time.Time `json:"published_at"`
}

type Contract interface {
	CheckModeration(ctx context.Context, userID, prompt string) error
	ListPrompts(ctx context.Context, locale string) ([]PromptTemplate, error)
	SearchPrompts(ctx context.Context, locale, category, keyword string) ([]PromptTemplate, error)
	UpsertPrompt(ctx context.Context, tpl PromptTemplate) (PromptTemplate, error)
	DeletePrompt(ctx context.Context, id string) error
	ListPromptSources(ctx context.Context) ([]PromptSource, error)
	UpsertPromptSource(ctx context.Context, src PromptSource) (PromptSource, error)
	DeletePromptSource(ctx context.Context, id string) error
	SyncPromptSource(ctx context.Context, id string) (PromptSource, error)
	GetPromptFeed(ctx context.Context, locale, category, keyword string) ([]PromptFeedItem, error)
	ListModerationRecords(ctx context.Context) ([]ModerationRecord, error)
	ReviewModerationRecord(ctx context.Context, id, decision string) (*ModerationRecord, error)
	DeleteModerationRecord(ctx context.Context, id string) error
	ListAnnouncements(ctx context.Context, locale string, activeOnly bool) ([]Announcement, error)
	UpsertAnnouncement(ctx context.Context, ann Announcement) (Announcement, error)
	DeleteAnnouncement(ctx context.Context, id string) error
	ListReleases(ctx context.Context) ([]AppRelease, error)
	UpsertRelease(ctx context.Context, rel AppRelease) (AppRelease, error)
	DeleteRelease(ctx context.Context, id string) error
	ListCommunityCanvases(ctx context.Context, filter CommunityListFilter) ([]CommunityCanvas, error)
	GetCommunityCanvas(ctx context.Context, idOrShareCode, viewerPhone string, isAdmin bool) (*CommunityCanvas, error)
	PublishCommunityCanvas(ctx context.Context, authorPhone, authorName string, in PublishCommunityCanvasInput) (*CommunityCanvas, error)
	DeleteCommunityCanvas(ctx context.Context, id, actorPhone string, isAdmin bool) error
	AdminModerateCommunityCanvas(ctx context.Context, id string, isFeatured *bool, status *string) (*CommunityCanvas, error)
	ToggleCommunityLike(ctx context.Context, id, userPhone string) (bool, int, error)
	RecordCommunityRemix(ctx context.Context, idOrShareCode, userPhone string) (*CommunityCanvas, error)
	ListCommunityComments(ctx context.Context, canvasID, viewerPhone string, isAdmin bool) ([]CommunityComment, error)
	AddCommunityComment(ctx context.Context, canvasID, authorPhone, authorName, contentText, parentID string) (*CommunityComment, error)
	DeleteCommunityComment(ctx context.Context, canvasID, commentID, actorPhone string, isAdmin bool) error
}

var blockedKeywords = []string{"illegal_terror_demo", "csam_prohibited"}

type Service struct {
	mu                sync.RWMutex
	db                *gorm.DB
	moderationURL     string
	moderationAPIKey  string
	prompts           []PromptTemplate
	sources           []PromptSource
	sourceCache       map[string][]PromptFeedItem
	moderations       []ModerationRecord
	announcements     []Announcement
	releases          []AppRelease
	community         []*CommunityCanvas
	communityLikes    map[string]map[string]bool
	communityComments map[string][]CommunityComment
}

func NewService() *Service {
	now := time.Now()
	srcBananaID := uuid.NewString()
	srcAwesomeID := uuid.NewString()
	svc := &Service{
		prompts: []PromptTemplate{
			{
				ID: uuid.NewString(), Category: "影视分镜", Title: "电影级赛博雨夜推镜",
				TitleI18n: map[string]string{"zh-CN": "电影级赛博雨夜推镜", "en-US": "Cinematic Cyber Rainy Night Dolly-In"},
				Prompt:    "35mm anamorphic lens, slow dolly-in shot, neon rain reflections on wet asphalt, volumetric street fog, dramatic rim light, 24fps film grain",
				MediaType: "video", Tags: []string{"影视感", "推镜", "Seedance"}, IsPublished: true,
			},
			{
				ID: uuid.NewString(), Category: "商业广告", Title: "高级香水微距流体光影",
				TitleI18n: map[string]string{"zh-CN": "高级香水微距流体光影", "en-US": "Luxury Perfume Macro Caustics"},
				Prompt:    "Macro studio product shot, crystal glass perfume bottle emerging from golden liquid ripples, refractive caustics, soft rim lighting, 8k editorial photography",
				MediaType: "image", Tags: []string{"电商", "微距", "Flux"}, IsPublished: true,
			},
			{
				ID: uuid.NewString(), Category: "商业广告", Title: "国风新茶饮微距凝露短片",
				TitleI18n: map[string]string{"zh-CN": "国风新茶饮微距凝露短片", "en-US": "Oriental Tea Macro Condensation Clip"},
				Prompt:    "High-speed macro cinema 60fps, amber oolong tea pouring over crystal ice cubes in a frosted cup, fresh condensation droplets sliding down, warm morning sunlight through bamboo blinds",
				MediaType: "video", Tags: []string{"茶饮", "高速摄影", "TVC"}, IsPublished: true,
			},
			{
				ID: uuid.NewString(), Category: "连续短剧", Title: "双人悬疑对手戏冷暖正反打",
				TitleI18n: map[string]string{"zh-CN": "双人悬疑对手戏冷暖正反打", "en-US": "Two-Character Thriller Over-the-Shoulder"},
				Prompt:    "Over-the-shoulder medium close-up, warm tungsten desk lamp contrasting cool blue window rain light, shallow depth of field f/1.4, subtle micro-expression tension",
				MediaType: "video", Tags: []string{"短剧", "正反打", "人物一致性"}, IsPublished: true,
			},
			{
				ID: uuid.NewString(), Category: "角色设定", Title: "三视图国潮机甲少女角色设定表",
				TitleI18n: map[string]string{"zh-CN": "三视图国潮机甲少女角色设定表", "en-US": "Character Turnaround Sheet Oriental Mecha"},
				Prompt:    "Clean character turnaround sheet, front view, side view, back view on neutral warm stone background, sleek ceramic white and cobalt tactical jacket, consistent facial features, studio concept art",
				MediaType: "image", Tags: []string{"角色三视图", "设定集", "参考图"}, IsPublished: true,
			},
			{
				ID: uuid.NewString(), Category: "自然口播", Title: "极简原木咖啡主理人自然光口播",
				TitleI18n: map[string]string{"zh-CN": "极简原木咖啡主理人自然光口播", "en-US": "Artisan Coffee Founder Natural Light Talking Head"},
				Prompt:    "Medium shot 50mm prime lens, barista speaking naturally behind a walnut pour-over bar, soft diffused afternoon window light, gentle steam rising from ceramic dripper, authentic documentary tone",
				MediaType: "video", Tags: []string{"口播", "自然光", "纪实"}, IsPublished: true,
			},
		},
		sources: []PromptSource{
			{
				ID:          srcBananaID,
				Name:        "Banana Prompt Quicker 精选集",
				URL:         "https://raw.githubusercontent.com/yukkcat/image-prompts/main/dist/sources/banana-prompt-quicker.json",
				Homepage:    "https://glidea.github.io/banana-prompt-quicker/",
				Category:    "社区精选",
				IsEnabled:   true,
				IsBuiltin:   true,
				CachedCount: 0,
			},
			{
				ID:          srcAwesomeID,
				Name:        "Awesome GPT Image 创意词库",
				URL:         "https://raw.githubusercontent.com/yukkcat/image-prompts/main/dist/sources/awesome-gpt-image.json",
				Homepage:    "https://github.com/ZeroLu/awesome-gpt-image",
				Category:    "创意构图",
				IsEnabled:   true,
				IsBuiltin:   true,
				CachedCount: 0,
			},
		},
		sourceCache: make(map[string][]PromptFeedItem),
		announcements: []Announcement{
			{
				ID:          uuid.NewString(),
				Title:       "哈喽画布 V1.0 正式上线：永久权益早鸟限量开启",
				TitleI18n:   map[string]string{"zh-CN": "哈喽画布 V1.0 正式上线：永久权益早鸟限量开启", "en-US": "HaloCanvas V1.0 Launch: Early-Bird Lifetime License Available"},
				Content:     "支持官方云端免配置直出与会员本地 0 积分 BYOK 脚本插件双轨创作，内置单端口 /mcp 服务。",
				ContentI18n: map[string]string{"zh-CN": "支持官方云端免配置直出与会员本地 0 积分 BYOK 脚本插件双轨创作。", "en-US": "Dual-track zero-config official cloud + zero-credit local BYOK plugins & /mcp gateway."},
				IsActive:    true,
				CreatedAt:   now,
			},
		},
		releases: []AppRelease{
			{
				ID:           uuid.NewString(),
				Platform:     "win32",
				Version:      "1.0.0",
				MinVersion:   "1.0.0",
				DownloadURL:  "https://releases.halocanvas.com/win32/HaloCanvas-Setup-1.0.0.exe",
				ReleaseNotes: "Initial commercial release with fullscreen infinite canvas & MCP gateway",
				PublishedAt:  now,
			},
		},
		communityLikes:    make(map[string]map[string]bool),
		communityComments: make(map[string][]CommunityComment),
	}
	svc.initCommunitySeed(now)
	return svc
}

func (s *Service) SetModerationAPI(apiURL, apiKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.moderationURL = strings.TrimSpace(apiURL)
	s.moderationAPIKey = strings.TrimSpace(apiKey)
}

func (s *Service) CheckModeration(ctx context.Context, userID, prompt string) error {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	for _, kw := range blockedKeywords {
		if strings.Contains(lower, kw) {
			s.mu.Lock()
			rec := ModerationRecord{
				ID: uuid.NewString(), UserID: userID, Content: prompt,
				Decision: "blocked", Reason: "matched safety rule: " + kw, CreatedAt: time.Now(),
			}
			s.moderations = append(s.moderations, rec)
			s.persistModerationLocked(rec)
			s.mu.Unlock()
			return errs.Forbidden(errs.CodeModerationBlocked)
		}
	}

	s.mu.RLock()
	modURL := s.moderationURL
	modKey := s.moderationAPIKey
	s.mu.RUnlock()

	if modURL != "" {
		modCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
		defer cancel()
		payload, _ := json.Marshal(map[string]any{"input": trimmed, "content": trimmed})
		req, err := http.NewRequestWithContext(modCtx, http.MethodPost, modURL, bytes.NewReader(payload))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			if modKey != "" {
				req.Header.Set("Authorization", "Bearer "+modKey)
			}
			httpc := &http.Client{Timeout: 3500 * time.Millisecond}
			if resp, doErr := httpc.Do(req); doErr == nil {
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
				_ = resp.Body.Close()
				var parsed struct {
					Blocked bool   `json:"blocked"`
					Flagged bool   `json:"flagged"`
					Reason  string `json:"reason"`
					Results []struct {
						Flagged bool `json:"flagged"`
					} `json:"results"`
				}
				if json.Unmarshal(raw, &parsed) == nil {
					isFlagged := parsed.Blocked || parsed.Flagged || (len(parsed.Results) > 0 && parsed.Results[0].Flagged)
					if isFlagged {
						reason := strings.TrimSpace(parsed.Reason)
						if reason == "" {
							reason = "cloud moderation policy flagged content"
						}
						s.mu.Lock()
						rec := ModerationRecord{
							ID: uuid.NewString(), UserID: userID, Content: prompt,
							Decision: "blocked", Reason: reason, CreatedAt: time.Now(),
						}
						s.moderations = append(s.moderations, rec)
						s.persistModerationLocked(rec)
						s.mu.Unlock()
						return errs.Forbidden(errs.CodeModerationBlocked)
					}
				}
			}
		}
	}
	return nil
}

func (s *Service) ListPrompts(_ context.Context, locale string) ([]PromptTemplate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PromptTemplate, 0, len(s.prompts))
	for _, p := range s.prompts {
		cp := p
		cp.Title = i18n.ResolveLocalizedField(cp.TitleI18n, locale, cp.Title)
		out = append(out, cp)
	}
	return out, nil
}

func (s *Service) UpsertPrompt(_ context.Context, tpl PromptTemplate) (PromptTemplate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(tpl.Category) == "" {
		tpl.Category = "官方精选"
	}
	if strings.TrimSpace(tpl.MediaType) == "" {
		tpl.MediaType = "image"
	}
	if tpl.ID == "" {
		tpl.ID = uuid.NewString()
		if len(tpl.TitleI18n) == 0 && tpl.Title != "" {
			tpl.TitleI18n = map[string]string{"zh-CN": tpl.Title}
		}
		s.prompts = append(s.prompts, tpl)
		s.persistPromptLocked(tpl)
		return tpl, nil
	}
	for i := range s.prompts {
		if s.prompts[i].ID == tpl.ID {
			if len(tpl.Tags) == 0 && len(s.prompts[i].Tags) > 0 {
				tpl.Tags = s.prompts[i].Tags
			}
			tpl.TitleI18n = map[string]string{"zh-CN": tpl.Title}
			s.prompts[i] = tpl
			s.persistPromptLocked(tpl)
			return tpl, nil
		}
	}
	s.prompts = append(s.prompts, tpl)
	s.persistPromptLocked(tpl)
	return tpl, nil
}

func (s *Service) DeletePrompt(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.prompts {
		if s.prompts[i].ID == id {
			s.prompts = append(s.prompts[:i], s.prompts[i+1:]...)
			s.deletePersistedPromptLocked(id)
			return nil
		}
	}
	return errs.NotFound()
}

func (s *Service) ListPromptSources(_ context.Context) ([]PromptSource, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PromptSource, len(s.sources))
	copy(out, s.sources)
	return out, nil
}

func (s *Service) UpsertPromptSource(_ context.Context, src PromptSource) (PromptSource, error) {
	src.Name = strings.TrimSpace(src.Name)
	src.URL = strings.TrimSpace(src.URL)
	if src.Name == "" || (!strings.HasPrefix(src.URL, "http://") && !strings.HasPrefix(src.URL, "https://")) {
		return PromptSource{}, errs.New(errs.CodePromptSourceInvalid, http.StatusBadRequest, nil)
	}
	if strings.TrimSpace(src.Category) == "" {
		src.Category = src.Name
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if src.ID == "" {
		src.ID = uuid.NewString()
		s.sources = append(s.sources, src)
		s.persistPromptSourceLocked(src)
		return src, nil
	}
	for i := range s.sources {
		if s.sources[i].ID == src.ID {
			src.CachedCount = s.sources[i].CachedCount
			src.LastSyncedAt = s.sources[i].LastSyncedAt
			src.LastError = s.sources[i].LastError
			src.IsBuiltin = s.sources[i].IsBuiltin
			s.sources[i] = src
			s.persistPromptSourceLocked(src)
			return src, nil
		}
	}
	s.sources = append(s.sources, src)
	s.persistPromptSourceLocked(src)
	return src, nil
}

func (s *Service) DeletePromptSource(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.sources {
		if s.sources[i].ID == id {
			delete(s.sourceCache, id)
			s.sources = append(s.sources[:i], s.sources[i+1:]...)
			s.deletePersistedPromptSourceLocked(id)
			return nil
		}
	}
	return errs.NotFound()
}

func (s *Service) SyncPromptSource(ctx context.Context, id string) (PromptSource, error) {
	s.mu.RLock()
	var target *PromptSource
	for i := range s.sources {
		if s.sources[i].ID == id {
			cp := s.sources[i]
			target = &cp
			break
		}
	}
	s.mu.RUnlock()
	if target == nil {
		return PromptSource{}, errs.NotFound()
	}

	httpc := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
	if err != nil {
		return PromptSource{}, errs.New(errs.CodePromptSourceInvalid, http.StatusBadRequest, nil)
	}
	resp, err := httpc.Do(req)
	nowStr := time.Now().UTC().Format(time.RFC3339)

	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.sources {
		if s.sources[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return PromptSource{}, errs.NotFound()
	}

	if err != nil {
		s.sources[idx].LastError = err.Error()
		s.persistPromptSourceLocked(s.sources[idx])
		return s.sources[idx], nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		s.sources[idx].LastError = "HTTP " + resp.Status
		s.persistPromptSourceLocked(s.sources[idx])
		return s.sources[idx], nil
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		s.sources[idx].LastError = err.Error()
		s.persistPromptSourceLocked(s.sources[idx])
		return s.sources[idx], nil
	}
	items := parseRemotePromptJSON(raw, s.sources[idx])
	s.sourceCache[id] = items
	s.sources[idx].CachedCount = len(items)
	s.sources[idx].LastSyncedAt = nowStr
	s.sources[idx].LastError = ""
	s.persistPromptSourceLocked(s.sources[idx])
	return s.sources[idx], nil
}

func parseRemotePromptJSON(raw []byte, src PromptSource) []PromptFeedItem {
	type remoteEntry struct {
		ID                 string   `json:"id"`
		Title              string   `json:"title"`
		Prompt             string   `json:"prompt"`
		Description        string   `json:"description"`
		Tags               []string `json:"tags"`
		ReferenceImageURLs []string `json:"referenceImageUrls"`
		SourceURL          string   `json:"sourceUrl"`
		CreatedAt          string   `json:"createdAt"`
	}

	var list []remoteEntry
	if err := json.Unmarshal(raw, &list); err != nil {
		var wrapped struct {
			Items   []remoteEntry `json:"items"`
			Prompts []remoteEntry `json:"prompts"`
		}
		if json.Unmarshal(raw, &wrapped) == nil {
			if len(wrapped.Items) > 0 {
				list = wrapped.Items
			} else {
				list = wrapped.Prompts
			}
		}
	}

	out := make([]PromptFeedItem, 0, len(list))
	for _, it := range list {
		if strings.TrimSpace(it.Prompt) == "" {
			continue
		}
		itemID := strings.TrimSpace(it.ID)
		if itemID == "" {
			itemID = uuid.NewString()
		}
		title := strings.TrimSpace(it.Title)
		if title == "" {
			r := []rune(strings.TrimSpace(it.Prompt))
			if len(r) > 24 {
				title = string(r[:24]) + "…"
			} else {
				title = string(r)
			}
		}
		tags := it.Tags
		if tags == nil {
			tags = []string{}
		}
		refs := it.ReferenceImageURLs
		if refs == nil {
			refs = []string{}
		}
		link := strings.TrimSpace(it.SourceURL)
		if link == "" {
			link = src.Homepage
		}
		out = append(out, PromptFeedItem{
			ID:                 src.ID + ":" + itemID,
			Title:              title,
			Prompt:             it.Prompt,
			Description:        it.Description,
			Tags:               tags,
			ReferenceImageURLs: refs,
			SourceID:           src.ID,
			Category:           src.Name,
			MediaType:          "image",
			GithubURL:          link,
			CreatedAt:          it.CreatedAt,
		})
	}
	return out
}

func (s *Service) GetPromptFeed(ctx context.Context, locale, category, keyword string) ([]PromptFeedItem, error) {
	templates, err := s.ListPrompts(ctx, locale)
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	enabledSources := make([]PromptSource, 0, len(s.sources))
	for _, src := range s.sources {
		if src.IsEnabled {
			enabledSources = append(enabledSources, src)
		}
	}
	cachedBySource := make(map[string][]PromptFeedItem, len(enabledSources))
	for _, src := range enabledSources {
		if items, ok := s.sourceCache[src.ID]; ok {
			cp := make([]PromptFeedItem, len(items))
			copy(cp, items)
			cachedBySource[src.ID] = cp
		}
	}
	s.mu.RUnlock()

	all := make([]PromptFeedItem, 0, len(templates)+64)
	for _, p := range templates {
		if !p.IsPublished {
			continue
		}
		tags := p.Tags
		if tags == nil {
			tags = []string{}
		}
		cat := p.Category
		if strings.TrimSpace(cat) == "" {
			cat = "官方精选"
		}
		all = append(all, PromptFeedItem{
			ID:                 "official:" + p.ID,
			Title:              p.Title,
			Prompt:             p.Prompt,
			Description:        "哈喽画布官方精选分镜与视觉提示词",
			Tags:               tags,
			ReferenceImageURLs: []string{},
			SourceID:           "halo-official-prompts",
			Category:           cat,
			MediaType:          p.MediaType,
			GithubURL:          "",
		})
	}
	for _, src := range enabledSources {
		all = append(all, cachedBySource[src.ID]...)
	}

	catFilter := strings.ToLower(strings.TrimSpace(category))
	kwFilter := strings.ToLower(strings.TrimSpace(keyword))
	if (catFilter == "" || catFilter == "all") && kwFilter == "" {
		return all, nil
	}

	filtered := make([]PromptFeedItem, 0, len(all))
	for _, item := range all {
		if catFilter != "" && catFilter != "all" && strings.ToLower(item.Category) != catFilter {
			continue
		}
		if kwFilter != "" {
			haystack := strings.ToLower(item.Title + " " + item.Prompt + " " + item.Description + " " + item.Category + " " + strings.Join(item.Tags, " "))
			if !strings.Contains(haystack, kwFilter) {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	return filtered, nil
}

func (s *Service) ListModerationRecords(_ context.Context) ([]ModerationRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ModerationRecord, len(s.moderations))
	copy(out, s.moderations)
	return out, nil
}

func (s *Service) SearchPrompts(ctx context.Context, locale, category, keyword string) ([]PromptTemplate, error) {
	all, err := s.ListPrompts(ctx, locale)
	if err != nil {
		return nil, err
	}
	cat := strings.ToLower(strings.TrimSpace(category))
	kw := strings.ToLower(strings.TrimSpace(keyword))
	out := make([]PromptTemplate, 0, len(all))
	for _, p := range all {
		if !p.IsPublished {
			continue
		}
		if cat != "" && strings.ToLower(p.Category) != cat {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(p.Title), kw) && !strings.Contains(strings.ToLower(p.Prompt), kw) {
			matchedTag := false
			for _, tg := range p.Tags {
				if strings.Contains(strings.ToLower(tg), kw) {
					matchedTag = true
					break
				}
			}
			if !matchedTag {
				continue
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) ReviewModerationRecord(_ context.Context, id, decision string) (*ModerationRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.moderations {
		if s.moderations[i].ID == id {
			s.moderations[i].Decision = decision
			cp := s.moderations[i]
			s.persistModerationLocked(cp)
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (s *Service) DeleteModerationRecord(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.moderations {
		if s.moderations[i].ID == id {
			s.moderations = append(s.moderations[:i], s.moderations[i+1:]...)
			s.deletePersistedModerationLocked(id)
			return nil
		}
	}
	return errs.NotFound()
}

func (s *Service) ListAnnouncements(_ context.Context, locale string, activeOnly bool) ([]Announcement, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Announcement, 0, len(s.announcements))
	for _, a := range s.announcements {
		if activeOnly && !a.IsActive {
			continue
		}
		cp := a
		cp.Title = i18n.ResolveLocalizedField(cp.TitleI18n, locale, cp.Title)
		cp.Content = i18n.ResolveLocalizedField(cp.ContentI18n, locale, cp.Content)
		out = append(out, cp)
	}
	return out, nil
}

func (s *Service) UpsertAnnouncement(_ context.Context, ann Announcement) (Announcement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ann.ID = strings.TrimSpace(ann.ID)
	if ann.ID == "" {
		ann.ID = uuid.NewString()
		ann.CreatedAt = time.Now()
		s.announcements = append(s.announcements, ann)
		s.persistAnnouncementLocked(ann)
		return ann, nil
	}
	for i := range s.announcements {
		if s.announcements[i].ID == ann.ID {
			if ann.CreatedAt.IsZero() {
				ann.CreatedAt = s.announcements[i].CreatedAt
			}
			ann.TitleI18n = map[string]string{"zh-CN": ann.Title}
			ann.ContentI18n = map[string]string{"zh-CN": ann.Content}
			s.announcements[i] = ann
			s.persistAnnouncementLocked(ann)
			return ann, nil
		}
	}
	if _, err := uuid.Parse(ann.ID); err != nil {
		ann.ID = uuid.NewString()
	}
	if ann.CreatedAt.IsZero() {
		ann.CreatedAt = time.Now()
	}
	s.announcements = append(s.announcements, ann)
	s.persistAnnouncementLocked(ann)
	return ann, nil
}

func (s *Service) DeleteAnnouncement(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.announcements {
		if s.announcements[i].ID == id {
			s.announcements = append(s.announcements[:i], s.announcements[i+1:]...)
			s.deletePersistedAnnouncementLocked(id)
			return nil
		}
	}
	return errs.NotFound()
}

func (s *Service) ListReleases(_ context.Context) ([]AppRelease, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AppRelease, len(s.releases))
	copy(out, s.releases)
	return out, nil
}

func (s *Service) UpsertRelease(_ context.Context, rel AppRelease) (AppRelease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel.ID = strings.TrimSpace(rel.ID)
	if rel.ID == "" {
		rel.ID = uuid.NewString()
		rel.PublishedAt = time.Now()
		s.releases = append(s.releases, rel)
		s.persistReleaseLocked(rel)
		return rel, nil
	}
	for i := range s.releases {
		if s.releases[i].ID == rel.ID {
			if rel.PublishedAt.IsZero() {
				rel.PublishedAt = s.releases[i].PublishedAt
			}
			s.releases[i] = rel
			s.persistReleaseLocked(rel)
			return rel, nil
		}
	}
	if _, err := uuid.Parse(rel.ID); err != nil {
		rel.ID = uuid.NewString()
	}
	if rel.PublishedAt.IsZero() {
		rel.PublishedAt = time.Now()
	}
	s.releases = append(s.releases, rel)
	s.persistReleaseLocked(rel)
	return rel, nil
}

func (s *Service) DeleteRelease(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.releases {
		if s.releases[i].ID == id {
			s.releases = append(s.releases[:i], s.releases[i+1:]...)
			s.deletePersistedReleaseLocked(id)
			return nil
		}
	}
	return errs.NotFound()
}
