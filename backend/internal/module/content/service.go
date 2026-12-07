package content

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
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
	ListModerationRecords(ctx context.Context) ([]ModerationRecord, error)
	ReviewModerationRecord(ctx context.Context, id, decision string) (*ModerationRecord, error)
	ListAnnouncements(ctx context.Context, locale string, activeOnly bool) ([]Announcement, error)
	UpsertAnnouncement(ctx context.Context, ann Announcement) (Announcement, error)
	ListReleases(ctx context.Context) ([]AppRelease, error)
	UpsertRelease(ctx context.Context, rel AppRelease) (AppRelease, error)
}

var blockedKeywords = []string{"illegal_terror_demo", "csam_prohibited"}

type Service struct {
	mu            sync.RWMutex
	prompts       []PromptTemplate
	moderations   []ModerationRecord
	announcements []Announcement
	releases      []AppRelease
}

func NewService() *Service {
	now := time.Now()
	return &Service{
		prompts: []PromptTemplate{
			{
				ID: uuid.NewString(), Category: "cinematic", Title: "电影级赛博雨夜推镜",
				TitleI18n: map[string]string{"zh-CN": "电影级赛博雨夜推镜", "en-US": "Cinematic Cyber Rainy Night Dolly-In"},
				Prompt: "35mm anamorphic lens, dolly-in shot, neon rain reflections on wet asphalt, volumetric fog, 24fps film grain",
				MediaType: "video", Tags: []string{"赛博", "推镜", "Seedance"}, IsPublished: true,
			},
			{
				ID: uuid.NewString(), Category: "commercial", Title: "高级香水微距流体光影",
				TitleI18n: map[string]string{"zh-CN": "高级香水微距流体光影", "en-US": "Luxury Perfume Macro Caustics"},
				Prompt: "Macro studio product shot, crystal glass perfume bottle emerging from golden liquid ripples, soft rim lighting, 8k",
				MediaType: "image", Tags: []string{"电商", "微距", "Flux"}, IsPublished: true,
			},
		},
		announcements: []Announcement{
			{
				ID: uuid.NewString(), Title: "哈喽画布 V1.0 正式上线：永久权益早鸟限量开启",
				TitleI18n:   map[string]string{"zh-CN": "哈喽画布 V1.0 正式上线：永久权益早鸟限量开启", "en-US": "HaloCanvas V1.0 Launch: Early-Bird Lifetime License Available"},
				Content:     "支持官方云端 Seedance 2.0 与本地 0 积分 BYOK 脚本插件双轨创作，内置单端口 /mcp 服务。",
				ContentI18n: map[string]string{"zh-CN": "支持官方云端 Seedance 2.0 与本地 0 积分 BYOK 脚本插件双轨创作。", "en-US": "Dual-track official cloud Seedance 2.0 + zero-credit local BYOK plugins & /mcp gateway."},
				IsActive:    true, CreatedAt: now,
			},
		},
		releases: []AppRelease{
			{
				ID: uuid.NewString(), Platform: "win32", Version: "1.0.0", MinVersion: "1.0.0",
				DownloadURL: "https://releases.halocanvas.com/win32/HaloCanvas-Setup-1.0.0.exe",
				ReleaseNotes: "Initial commercial release with fullscreen infinite canvas & MCP gateway", PublishedAt: now,
			},
		},
	}
}

func (s *Service) CheckModeration(_ context.Context, userID, prompt string) error {
	lower := strings.ToLower(prompt)
	for _, kw := range blockedKeywords {
		if strings.Contains(lower, kw) {
			s.mu.Lock()
			s.moderations = append(s.moderations, ModerationRecord{
				ID: uuid.NewString(), UserID: userID, Content: prompt,
				Decision: "blocked", Reason: "matched safety rule: " + kw, CreatedAt: time.Now(),
			})
			s.mu.Unlock()
			return errs.Forbidden(errs.CodeModerationBlocked)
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
	if tpl.ID == "" {
		tpl.ID = uuid.NewString()
		s.prompts = append(s.prompts, tpl)
		return tpl, nil
	}
	for i := range s.prompts {
		if s.prompts[i].ID == tpl.ID {
			s.prompts[i] = tpl
			return tpl, nil
		}
	}
	s.prompts = append(s.prompts, tpl)
	return tpl, nil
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
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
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
	if ann.ID == "" {
		ann.ID = uuid.NewString()
		ann.CreatedAt = time.Now()
		s.announcements = append(s.announcements, ann)
		return ann, nil
	}
	for i := range s.announcements {
		if s.announcements[i].ID == ann.ID {
			s.announcements[i] = ann
			return ann, nil
		}
	}
	s.announcements = append(s.announcements, ann)
	return ann, nil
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
	if rel.ID == "" {
		rel.ID = uuid.NewString()
		rel.PublishedAt = time.Now()
		s.releases = append(s.releases, rel)
		return rel, nil
	}
	for i := range s.releases {
		if s.releases[i].ID == rel.ID {
			s.releases[i] = rel
			return rel, nil
		}
	}
	s.releases = append(s.releases, rel)
	return rel, nil
}
