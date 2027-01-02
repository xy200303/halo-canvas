package service

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	contentcontract "halo-canvas/internal/module/content/contract"
	iamcontract "halo-canvas/internal/module/iam/contract"
	"halo-canvas/internal/shared/async"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/i18n"
	"halo-canvas/internal/shared/uuidv7"
)

var blockedKeywords = []string{"illegal_terror_demo", "csam_prohibited"}

type Service struct {
	store         Store
	modClient     ModerationClient
	sourceFetcher PromptSourceFetcher
	users         iamcontract.Directory

	cacheMu     sync.RWMutex
	sourceCache map[string][]PromptFeedItem
}

var (
	_ contentcontract.SafetyChecker = (*Service)(nil)
	_ contentcontract.StatsReader   = (*Service)(nil)
)

func New(
	store Store,
	modClient ModerationClient,
	sourceFetcher PromptSourceFetcher,
	users iamcontract.Directory,
) *Service {
	s := &Service{
		store:         store,
		modClient:     modClient,
		sourceFetcher: sourceFetcher,
		users:         users,
		sourceCache:   make(map[string][]PromptFeedItem),
	}
	if store != nil {
		ctx := context.Background()
		s.seedBaselineContent(ctx)
	}
	return s
}

func (s *Service) seedBaselineContent(ctx context.Context) {
	now := time.Now()

	if existingPrompts, err := s.store.ListPrompts(ctx); err == nil && len(existingPrompts) == 0 {
		if s.store.ClaimSeedOnce(ctx, "prompt_templates") {
			for _, tpl := range defaultPromptTemplates(now) {
				_ = s.store.SavePrompt(ctx, tpl)
			}
		}
	}

	if existingSources, err := s.store.ListPromptSources(ctx); err == nil && len(existingSources) == 0 {
		if s.store.ClaimSeedOnce(ctx, "prompt_sources") {
			for _, src := range defaultPromptSources() {
				_ = s.store.SavePromptSource(ctx, src)
			}
		}
	}

	if existingAnns, err := s.store.ListAnnouncements(ctx, false); err == nil && len(existingAnns) == 0 {
		if s.store.ClaimSeedOnce(ctx, "announcements") {
			_ = s.store.SaveAnnouncement(ctx, Announcement{
				ID:           uuidv7.New(),
				Title:        "哈喽画布 V1.0 正式上线：永久权益早鸟限量开启",
				TitleI18n:    map[string]string{"zh-CN": "哈喽画布 V1.0 正式上线：永久权益早鸟限量开启", "en-US": "HaloCanvas V1.0 Launch: Early-Bird Lifetime License Available"},
				Content:      "支持官方云端免配置直出与会员本地 0 积分 BYOK 脚本插件双轨创作，内置单端口 /mcp 服务。",
				ContentI18n:  map[string]string{"zh-CN": "支持官方云端免配置直出与会员本地 0 积分 BYOK 脚本插件双轨创作。", "en-US": "Dual-track zero-config official cloud + zero-credit local BYOK plugins & /mcp gateway."},
				Level:        "info",
				TargetClient: "all",
				IsActive:     true,
				StartsAt:     now,
				CreatedAt:    now,
			})
		}
	}

	if cnt, err := s.store.CountCommunityCanvases(ctx); err == nil && cnt == 0 {
		if s.store.ClaimSeedOnce(ctx, "community_canvases") {
			canvases, comments := buildCommunitySeeds(now)
			for _, item := range canvases {
				_ = s.store.SaveCommunityCanvas(ctx, item)
			}
			for _, cm := range comments {
				_ = s.store.AddCommunityComment(ctx, cm)
			}
		}
	}
}

func defaultPromptTemplates(now time.Time) []PromptTemplate {
	return []PromptTemplate{
		{
			ID: uuidv7.New(), Category: "影视分镜", Title: "电影级赛博雨夜推镜",
			TitleI18n:   map[string]string{"zh-CN": "电影级赛博雨夜推镜", "en-US": "Cinematic Cyber Rainy Night Dolly-In"},
			Prompt:      "35mm anamorphic lens, slow dolly-in shot, neon rain reflections on wet asphalt, volumetric street fog, dramatic rim light, 24fps film grain",
			MediaType:   "video",
			Tags:        []string{"影视感", "推镜", "Seedance"},
			IsPublished: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID: uuidv7.New(), Category: "商业广告", Title: "高级香水微距流体光影",
			TitleI18n:   map[string]string{"zh-CN": "高级香水微距流体光影", "en-US": "Luxury Perfume Macro Caustics"},
			Prompt:      "Macro studio product shot, crystal glass perfume bottle emerging from golden liquid ripples, refractive caustics, soft rim lighting, 8k editorial photography",
			MediaType:   "image",
			Tags:        []string{"电商", "微距", "Flux"},
			IsPublished: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID: uuidv7.New(), Category: "商业广告", Title: "国风新茶饮微距凝露短片",
			TitleI18n:   map[string]string{"zh-CN": "国风新茶饮微距凝露短片", "en-US": "Oriental Tea Macro Condensation Clip"},
			Prompt:      "High-speed macro cinema 60fps, amber oolong tea pouring over crystal ice cubes in a frosted cup, fresh condensation droplets sliding down, warm morning sunlight through bamboo blinds",
			MediaType:   "video",
			Tags:        []string{"茶饮", "高速摄影", "TVC"},
			IsPublished: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID: uuidv7.New(), Category: "连续短剧", Title: "双人悬疑对手戏冷暖正反打",
			TitleI18n:   map[string]string{"zh-CN": "双人悬疑对手戏冷暖正反打", "en-US": "Two-Character Thriller Over-the-Shoulder"},
			Prompt:      "Over-the-shoulder medium close-up, warm tungsten desk lamp contrasting cool blue window rain light, shallow depth of field f/1.4, subtle micro-expression tension",
			MediaType:   "video",
			Tags:        []string{"短剧", "正反打", "人物一致性"},
			IsPublished: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID: uuidv7.New(), Category: "角色设定", Title: "三视图国潮机甲少女角色设定表",
			TitleI18n:   map[string]string{"zh-CN": "三视图国潮机甲少女角色设定表", "en-US": "Character Turnaround Sheet Oriental Mecha"},
			Prompt:      "Clean character turnaround sheet, front view, side view, back view on neutral warm stone background, sleek ceramic white and cobalt tactical jacket, consistent facial features, studio concept art",
			MediaType:   "image",
			Tags:        []string{"角色三视图", "设定集", "参考图"},
			IsPublished: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID: uuidv7.New(), Category: "自然口播", Title: "极简原木咖啡主理人自然光口播",
			TitleI18n:   map[string]string{"zh-CN": "极简原木咖啡主理人自然光口播", "en-US": "Artisan Coffee Founder Natural Light Talking Head"},
			Prompt:      "Medium shot 50mm prime lens, barista speaking naturally behind a walnut pour-over bar, soft diffused afternoon window light, gentle steam rising from ceramic dripper, authentic documentary tone",
			MediaType:   "video",
			Tags:        []string{"口播", "自然光", "纪实"},
			IsPublished: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}
}

func defaultPromptSources() []PromptSource {
	return []PromptSource{
		{
			ID:          uuidv7.New(),
			Name:        "Banana Prompt Quicker 精选集",
			URL:         "https://raw.githubusercontent.com/yukkcat/image-prompts/main/dist/sources/banana-prompt-quicker.json",
			Homepage:    "https://glidea.github.io/banana-prompt-quicker/",
			Category:    "社区精选",
			IsEnabled:   true,
			IsBuiltin:   true,
			CachedCount: 0,
		},
		{
			ID:          uuidv7.New(),
			Name:        "Awesome GPT Image 创意词库",
			URL:         "https://raw.githubusercontent.com/yukkcat/image-prompts/main/dist/sources/awesome-gpt-image.json",
			Homepage:    "https://github.com/ZeroLu/awesome-gpt-image",
			Category:    "创意构图",
			IsEnabled:   true,
			IsBuiltin:   true,
			CachedCount: 0,
		},
	}
}

// StartInitialSync 供 bootstrap 在服务启动后异步预热外部提示词订阅源（严禁在 New 构造函数内自启协程）。
func (s *Service) StartInitialSync() {
	async.Go("content.initial_prompt_sources_sync", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s.SyncEnabledPromptSources(ctx)
	})
}

func (s *Service) SyncEnabledPromptSources(ctx context.Context) {
	if s.store == nil {
		return
	}
	sources, err := s.store.ListPromptSources(ctx)
	if err != nil {
		return
	}
	for _, src := range sources {
		if src.IsEnabled {
			_, _ = s.SyncPromptSource(ctx, src.ID)
		}
	}
}

// CheckTextSafety 实现 contentcontract.SafetyChecker，拦截违禁词或云端审核命中并落库 UUIDv7 审核记录。
func (s *Service) CheckTextSafety(ctx context.Context, userID, userPhone, text string) (*contentcontract.ModerationDecision, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return &contentcontract.ModerationDecision{Allowed: true}, nil
	}
	lower := strings.ToLower(trimmed)
	for _, kw := range blockedKeywords {
		if strings.Contains(lower, kw) {
			reason := "matched safety rule: " + kw
			rec := ModerationRecord{
				ID:        uuidv7.New(),
				UserID:    strings.TrimSpace(userID),
				UserPhone: strings.TrimSpace(userPhone),
				Content:   text,
				Decision:  "blocked",
				Reason:    reason,
				CreatedAt: time.Now(),
			}
			if s.store != nil {
				_ = s.store.SaveModerationRecord(ctx, rec)
			}
			return &contentcontract.ModerationDecision{
				Allowed:  false,
				Reason:   reason,
				RecordID: rec.ID,
			}, nil
		}
	}

	if s.modClient != nil && s.modClient.Configured() {
		if blocked, reason, err := s.modClient.Check(ctx, trimmed); err == nil && blocked {
			rec := ModerationRecord{
				ID:        uuidv7.New(),
				UserID:    strings.TrimSpace(userID),
				UserPhone: strings.TrimSpace(userPhone),
				Content:   text,
				Decision:  "blocked",
				Reason:    reason,
				CreatedAt: time.Now(),
			}
			if s.store != nil {
				_ = s.store.SaveModerationRecord(ctx, rec)
			}
			return &contentcontract.ModerationDecision{
				Allowed:  false,
				Reason:   reason,
				RecordID: rec.ID,
			}, nil
		}
	}
	return &contentcontract.ModerationDecision{Allowed: true}, nil
}

func (s *Service) CheckModeration(ctx context.Context, userID, userPhone, text string) error {
	dec, err := s.CheckTextSafety(ctx, userID, userPhone, text)
	if err != nil {
		return err
	}
	if dec != nil && !dec.Allowed {
		return errs.Forbidden(errs.CodeModerationBlocked)
	}
	return nil
}

func (s *Service) CountCommunityCanvases(ctx context.Context) (int64, error) {
	if s.store == nil {
		return 0, nil
	}
	return s.store.CountCommunityCanvases(ctx)
}

func (s *Service) ListPrompts(ctx context.Context, locale string) ([]PromptTemplate, error) {
	if s.store == nil {
		return []PromptTemplate{}, nil
	}
	list, err := s.store.ListPrompts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PromptTemplate, 0, len(list))
	for _, p := range list {
		p.Title = i18n.ResolveLocalizedField(p.TitleI18n, locale, p.Title)
		if p.Tags == nil {
			p.Tags = []string{}
		}
		out = append(out, p)
	}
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

func (s *Service) UpsertPrompt(ctx context.Context, tpl PromptTemplate) (PromptTemplate, error) {
	tpl.Title = strings.TrimSpace(tpl.Title)
	tpl.Prompt = strings.TrimSpace(tpl.Prompt)
	if tpl.Title == "" || tpl.Prompt == "" || s.store == nil {
		return PromptTemplate{}, errs.BadRequest()
	}
	if strings.TrimSpace(tpl.Category) == "" {
		tpl.Category = "官方精选"
	}
	if strings.TrimSpace(tpl.MediaType) == "" {
		tpl.MediaType = "image"
	}
	now := time.Now()
	tpl.ID = strings.TrimSpace(tpl.ID)
	if tpl.ID != "" {
		if existing, err := s.store.GetPrompt(ctx, tpl.ID); err == nil && existing != nil {
			if len(tpl.Tags) == 0 && len(existing.Tags) > 0 {
				tpl.Tags = existing.Tags
			}
			tpl.CreatedAt = existing.CreatedAt
		}
	}
	if !uuidv7.IsValid(tpl.ID) {
		tpl.ID = uuidv7.New()
	}
	if tpl.CreatedAt.IsZero() {
		tpl.CreatedAt = now
	}
	tpl.UpdatedAt = now
	if len(tpl.TitleI18n) == 0 {
		tpl.TitleI18n = map[string]string{"zh-CN": tpl.Title}
	} else {
		tpl.TitleI18n["zh-CN"] = tpl.Title
	}
	if tpl.Tags == nil {
		tpl.Tags = []string{}
	}
	if err := s.store.SavePrompt(ctx, tpl); err != nil {
		return PromptTemplate{}, err
	}
	return tpl, nil
}

func (s *Service) DeletePrompt(ctx context.Context, id string) error {
	if s.store == nil {
		return errs.NotFound()
	}
	return s.store.DeletePrompt(ctx, strings.TrimSpace(id))
}

func (s *Service) ListPromptSources(ctx context.Context) ([]PromptSource, error) {
	if s.store == nil {
		return []PromptSource{}, nil
	}
	return s.store.ListPromptSources(ctx)
}

func (s *Service) UpsertPromptSource(ctx context.Context, src PromptSource) (PromptSource, error) {
	src.Name = strings.TrimSpace(src.Name)
	src.URL = strings.TrimSpace(src.URL)
	src.Homepage = strings.TrimSpace(src.Homepage)
	if src.Name == "" || (!strings.HasPrefix(src.URL, "http://") && !strings.HasPrefix(src.URL, "https://")) || s.store == nil {
		return PromptSource{}, errs.New(errs.CodePromptSourceInvalid, http.StatusBadRequest, nil)
	}
	if strings.TrimSpace(src.Category) == "" {
		src.Category = src.Name
	}
	src.ID = strings.TrimSpace(src.ID)
	if src.ID != "" {
		if existing, err := s.store.GetPromptSource(ctx, src.ID); err == nil && existing != nil {
			src.CachedCount = existing.CachedCount
			src.LastSyncedAt = existing.LastSyncedAt
			src.LastError = existing.LastError
			src.IsBuiltin = existing.IsBuiltin
		}
	}
	if !uuidv7.IsValid(src.ID) {
		src.ID = uuidv7.New()
	}
	if err := s.store.SavePromptSource(ctx, src); err != nil {
		return PromptSource{}, err
	}
	return src, nil
}

func (s *Service) DeletePromptSource(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if s.store == nil {
		return errs.NotFound()
	}
	if err := s.store.DeletePromptSource(ctx, id); err != nil {
		return err
	}
	s.cacheMu.Lock()
	delete(s.sourceCache, id)
	s.cacheMu.Unlock()
	return nil
}

func (s *Service) SyncPromptSource(ctx context.Context, id string) (PromptSource, error) {
	id = strings.TrimSpace(id)
	if s.store == nil {
		return PromptSource{}, errs.NotFound()
	}
	target, err := s.store.GetPromptSource(ctx, id)
	if err != nil || target == nil {
		return PromptSource{}, errs.NotFound()
	}
	if s.sourceFetcher == nil {
		target.LastError = "prompt source fetcher not configured"
		_ = s.store.SavePromptSource(ctx, *target)
		return *target, nil
	}

	raw, fetchErr := s.sourceFetcher.FetchRaw(ctx, target.URL)
	if fetchErr != nil {
		target.LastError = fetchErr.Error()
		_ = s.store.SavePromptSource(ctx, *target)
		return *target, nil
	}

	items := parseRemotePromptJSON(raw, *target)
	s.cacheMu.Lock()
	s.sourceCache[id] = items
	s.cacheMu.Unlock()

	target.CachedCount = len(items)
	target.LastSyncedAt = time.Now().UTC().Format(time.RFC3339)
	target.LastError = ""
	_ = s.store.SavePromptSource(ctx, *target)
	return *target, nil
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
			itemID = uuidv7.New()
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
	sources, _ := s.ListPromptSources(ctx)

	s.cacheMu.RLock()
	cachedBySource := make(map[string][]PromptFeedItem, len(sources))
	for _, src := range sources {
		if src.IsEnabled {
			if items, ok := s.sourceCache[src.ID]; ok {
				cp := make([]PromptFeedItem, len(items))
				copy(cp, items)
				cachedBySource[src.ID] = cp
			}
		}
	}
	s.cacheMu.RUnlock()

	all := make([]PromptFeedItem, 0, len(templates)+64)
	for _, p := range templates {
		if !p.IsPublished {
			continue
		}
		tags := p.Tags
		if tags == nil {
			tags = []string{}
		}
		cat := strings.TrimSpace(p.Category)
		if cat == "" {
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
	for _, src := range sources {
		if src.IsEnabled {
			all = append(all, cachedBySource[src.ID]...)
		}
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

func (s *Service) ListModerationRecords(ctx context.Context) ([]ModerationRecord, error) {
	if s.store == nil {
		return []ModerationRecord{}, nil
	}
	return s.store.ListModerationRecords(ctx, 500)
}

func (s *Service) ReviewModerationRecord(ctx context.Context, id, decision, reviewerID, reviewNote string) (*ModerationRecord, error) {
	if s.store == nil {
		return nil, errs.NotFound()
	}
	rec, err := s.store.GetModerationRecord(ctx, strings.TrimSpace(id))
	if err != nil || rec == nil {
		return nil, errs.NotFound()
	}
	dec := strings.TrimSpace(decision)
	if dec == "" {
		return nil, errs.BadRequest()
	}
	now := time.Now()
	rec.Decision = dec
	rec.ReviewerID = strings.TrimSpace(reviewerID)
	rec.ReviewNote = strings.TrimSpace(reviewNote)
	rec.ReviewedAt = &now
	if err := s.store.SaveModerationRecord(ctx, *rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (s *Service) DeleteModerationRecord(ctx context.Context, id string) error {
	if s.store == nil {
		return errs.NotFound()
	}
	return s.store.DeleteModerationRecord(ctx, strings.TrimSpace(id))
}

func isAnnouncementWithinWindow(a Announcement, now time.Time) bool {
	if !a.IsActive {
		return false
	}
	if !a.StartsAt.IsZero() && a.StartsAt.After(now) {
		return false
	}
	if a.EndsAt != nil && !a.EndsAt.After(now) {
		return false
	}
	return true
}

func (s *Service) ListAnnouncements(ctx context.Context, locale string, activeOnly bool) ([]Announcement, error) {
	if s.store == nil {
		return []Announcement{}, nil
	}
	list, err := s.store.ListAnnouncements(ctx, activeOnly)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]Announcement, 0, len(list))
	for _, a := range list {
		if strings.TrimSpace(a.Level) == "" {
			a.Level = "info"
		}
		if strings.TrimSpace(a.TargetClient) == "" {
			a.TargetClient = "all"
		}
		if activeOnly && !isAnnouncementWithinWindow(a, now) {
			continue
		}
		a.Title = i18n.ResolveLocalizedField(a.TitleI18n, locale, a.Title)
		a.Content = i18n.ResolveLocalizedField(a.ContentI18n, locale, a.Content)
		out = append(out, a)
	}
	return out, nil
}

func (s *Service) UpsertAnnouncement(ctx context.Context, ann Announcement) (Announcement, error) {
	ann.Title = strings.TrimSpace(ann.Title)
	ann.Content = strings.TrimSpace(ann.Content)
	if ann.Title == "" || ann.Content == "" || s.store == nil {
		return Announcement{}, errs.BadRequest()
	}
	ann.Level = strings.ToLower(strings.TrimSpace(ann.Level))
	if ann.Level == "" {
		ann.Level = "info"
	}
	ann.TargetClient = strings.ToLower(strings.TrimSpace(ann.TargetClient))
	if ann.TargetClient == "" {
		ann.TargetClient = "all"
	}
	if len(ann.Level) > 24 || len(ann.TargetClient) > 24 {
		return Announcement{}, errs.BadRequest()
	}
	ann.ID = strings.TrimSpace(ann.ID)
	if ann.ID != "" {
		if existing, err := s.store.GetAnnouncement(ctx, ann.ID); err == nil && existing != nil {
			if ann.CreatedAt.IsZero() {
				ann.CreatedAt = existing.CreatedAt
			}
			if ann.StartsAt.IsZero() && !existing.StartsAt.IsZero() {
				ann.StartsAt = existing.StartsAt
			}
		}
	}
	if !uuidv7.IsValid(ann.ID) {
		ann.ID = uuidv7.New()
	}
	if ann.CreatedAt.IsZero() {
		ann.CreatedAt = time.Now()
	}
	if ann.StartsAt.IsZero() {
		ann.StartsAt = ann.CreatedAt
	}
	if ann.EndsAt != nil && ann.EndsAt.Before(ann.StartsAt) {
		return Announcement{}, errs.BadRequest()
	}
	if len(ann.TitleI18n) == 0 {
		ann.TitleI18n = map[string]string{"zh-CN": ann.Title}
	} else {
		ann.TitleI18n["zh-CN"] = ann.Title
	}
	if len(ann.ContentI18n) == 0 {
		ann.ContentI18n = map[string]string{"zh-CN": ann.Content}
	} else {
		ann.ContentI18n["zh-CN"] = ann.Content
	}
	if err := s.store.SaveAnnouncement(ctx, ann); err != nil {
		return Announcement{}, err
	}
	return ann, nil
}

func (s *Service) DeleteAnnouncement(ctx context.Context, id string) error {
	if s.store == nil {
		return errs.NotFound()
	}
	return s.store.DeleteAnnouncement(ctx, strings.TrimSpace(id))
}
