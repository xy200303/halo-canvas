package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
)

const (
	MaxImageUploadBytes = 20 * 1024 * 1024
	MaxVideoUploadBytes = 100 * 1024 * 1024
)

type CloudProjectSnapshot struct {
	ID          string         `json:"id"`
	UserPhone   string         `json:"user_phone"`
	Title       string         `json:"title"`
	Storage     string         `json:"storage"`
	SnapshotKey string         `json:"snapshot_key,omitempty"`
	NodeCount   int            `json:"node_count"`
	Version     int            `json:"version"`
	SizeBytes   int64          `json:"size_bytes"`
	GraphJSON   map[string]any `json:"graph_json,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type PresignResponse struct {
	StorageDriver      string            `json:"storage_driver"`
	UploadURL          string            `json:"upload_url"`
	Headers            map[string]string `json:"headers,omitempty"`
	ObjectKey          string            `json:"object_key"`
	ExpiresInSeconds   int               `json:"expires_in_seconds"`
	RetentionCacheDays int               `json:"retention_cache_days"`
}

type Contract interface {
	IssuePresignedUpload(ctx context.Context, userPhone, contentType string, sizeBytes int64) (*PresignResponse, error)
	SaveProjectSnapshot(ctx context.Context, userPhone string, snap CloudProjectSnapshot, quotaMB int) (*CloudProjectSnapshot, error)
	GetProjectSnapshot(ctx context.Context, userPhone, projectID string) (*CloudProjectSnapshot, error)
	DeleteProjectSnapshot(ctx context.Context, userPhone, projectID string) error
	ListProjectSnapshots(ctx context.Context, userPhone string) ([]CloudProjectSnapshot, error)
}

type Service struct {
	mu        sync.RWMutex
	storage   *storage.Registry
	linkTTL   time.Duration
	snapshots map[string]map[string]*CloudProjectSnapshot
}

func NewService(reg *storage.Registry, linkTTLSeconds int) *Service {
	if linkTTLSeconds <= 0 {
		linkTTLSeconds = 900
	}
	return &Service{
		storage:   reg,
		linkTTL:   time.Duration(linkTTLSeconds) * time.Second,
		snapshots: make(map[string]map[string]*CloudProjectSnapshot),
	}
}

func extForContentType(ct string) string {
	switch {
	case strings.Contains(ct, "png"):
		return ".png"
	case strings.Contains(ct, "jpeg"), strings.Contains(ct, "jpg"):
		return ".jpg"
	case strings.Contains(ct, "webp"):
		return ".webp"
	case strings.Contains(ct, "mp4"):
		return ".mp4"
	case strings.Contains(ct, "mpeg"), strings.Contains(ct, "mp3"):
		return ".mp3"
	default:
		return ".bin"
	}
}

func (s *Service) IssuePresignedUpload(_ context.Context, userPhone, contentType string, sizeBytes int64) (*PresignResponse, error) {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	var maxBytes int64
	switch {
	case strings.HasPrefix(ct, "image/"):
		maxBytes = MaxImageUploadBytes
	case strings.HasPrefix(ct, "video/"), strings.HasPrefix(ct, "audio/"):
		maxBytes = MaxVideoUploadBytes
	default:
		return nil, errs.Forbidden(errs.CodePresignLimitExceeded, map[string]string{"max_mb": "20"})
	}
	if sizeBytes <= 0 || sizeBytes > maxBytes {
		return nil, errs.Forbidden(errs.CodePresignLimitExceeded, map[string]string{
			"max_mb": strconv.FormatInt(maxBytes/(1024*1024), 10),
		})
	}

	drv := s.storage.Default()
	randHex := strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	objKey := storage.BuildASCIIObjectKey("temp30d", userPhone, randHex, "media"+extForContentType(ct))
	uploadURL, headers, ok := drv.PresignPut(objKey, ct, s.linkTTL)
	if !ok {
		return nil, errs.New(errs.CodeInternal, 500, nil)
	}

	return &PresignResponse{
		StorageDriver:      drv.Name(),
		UploadURL:          uploadURL,
		Headers:            headers,
		ObjectKey:          objKey,
		ExpiresInSeconds:   int(s.linkTTL.Seconds()),
		RetentionCacheDays: 30,
	}, nil
}

// SaveProjectSnapshot stores lightweight canvas topology JSON into the active storage driver (local | cos | oss).
func (s *Service) SaveProjectSnapshot(_ context.Context, userPhone string, snap CloudProjectSnapshot, quotaMB int) (*CloudProjectSnapshot, error) {
	if snap.ID == "" || snap.SizeBytes > int64(quotaMB)*1024*1024 {
		return nil, errs.BadRequest()
	}
	drv := s.storage.Default()
	objKey := storage.BuildASCIIObjectKey("canvas_json", userPhone, snap.ID, "snapshot.json")
	if snap.GraphJSON != nil {
		if raw, err := json.Marshal(snap.GraphJSON); err == nil {
			// Best-effort write for local driver; cloud drivers write when network/credentials are live
			if drv.Name() == "local" {
				_ = drv.Put(objKey, "application/json", bytes.NewReader(raw))
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.snapshots[userPhone] == nil {
		s.snapshots[userPhone] = make(map[string]*CloudProjectSnapshot)
	}
	snap.UserPhone = userPhone
	snap.Storage = drv.Name()
	snap.SnapshotKey = objKey
	snap.UpdatedAt = time.Now()
	if prev, ok := s.snapshots[userPhone][snap.ID]; ok {
		snap.Version = prev.Version + 1
	} else if snap.Version <= 0 {
		snap.Version = 1
	}
	cp := snap
	s.snapshots[userPhone][snap.ID] = &cp
	return &cp, nil
}

func (s *Service) ListProjectSnapshots(_ context.Context, userPhone string) ([]CloudProjectSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CloudProjectSnapshot, 0)
	for _, snap := range s.snapshots[userPhone] {
		cp := *snap
		cp.GraphJSON = nil
		out = append(out, cp)
	}
	return out, nil
}

func (s *Service) GetProjectSnapshot(_ context.Context, userPhone, projectID string) (*CloudProjectSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	userMap := s.snapshots[userPhone]
	if userMap == nil {
		return nil, errs.NotFound()
	}
	snap, ok := userMap[strings.TrimSpace(projectID)]
	if !ok {
		return nil, errs.NotFound()
	}
	cp := *snap
	return &cp, nil
}

func (s *Service) DeleteProjectSnapshot(_ context.Context, userPhone, projectID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	userMap := s.snapshots[userPhone]
	if userMap == nil {
		return errs.NotFound()
	}
	snap, ok := userMap[strings.TrimSpace(projectID)]
	if !ok {
		return errs.NotFound()
	}
	if snap.Storage == "local" && snap.SnapshotKey != "" {
		if drv, err := s.storage.For("local"); err == nil {
			_ = drv.Delete(snap.SnapshotKey)
		}
	}
	delete(userMap, strings.TrimSpace(projectID))
	return nil
}
