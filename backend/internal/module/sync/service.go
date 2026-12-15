package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
	"gorm.io/gorm"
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

type Contract interface {
	SaveProjectSnapshot(ctx context.Context, userPhone string, snap CloudProjectSnapshot, quotaMB int) (*CloudProjectSnapshot, error)
	GetProjectSnapshot(ctx context.Context, userPhone, projectID string) (*CloudProjectSnapshot, error)
	DeleteProjectSnapshot(ctx context.Context, userPhone, projectID string) error
	ListProjectSnapshots(ctx context.Context, userPhone string) ([]CloudProjectSnapshot, error)
}

type Service struct {
	mu        sync.RWMutex
	db        *gorm.DB
	storage   *storage.Registry
	snapshots map[string]map[string]*CloudProjectSnapshot
}

func NewService(reg *storage.Registry) *Service {
	return &Service{
		storage:   reg,
		snapshots: make(map[string]map[string]*CloudProjectSnapshot),
	}
}

// SaveProjectSnapshot stores lightweight canvas topology JSON into the active storage driver (local | cos | oss).
func (s *Service) SaveProjectSnapshot(_ context.Context, userPhone string, snap CloudProjectSnapshot, quotaMB int) (*CloudProjectSnapshot, error) {
	if strings.TrimSpace(snap.ID) == "" {
		return nil, errs.BadRequest()
	}
	if quotaMB <= 0 {
		return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
			"max_mb": "0",
		})
	}
	var rawGraph []byte
	if snap.GraphJSON != nil {
		if encoded, err := json.Marshal(snap.GraphJSON); err == nil {
			rawGraph = encoded
			if int64(len(encoded)) > snap.SizeBytes {
				snap.SizeBytes = int64(len(encoded))
			}
		}
	}
	limitBytes := int64(quotaMB) * 1024 * 1024
	if snap.SizeBytes > limitBytes {
		return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
			"max_mb": strconv.Itoa(quotaMB),
		})
	}
	drv := s.storage.Default()
	objKey := storage.BuildASCIIObjectKey("canvas_json", userPhone, snap.ID, "snapshot.json")

	s.mu.Lock()
	defer s.mu.Unlock()
	var existingOtherBytes int64
	for id, existing := range s.snapshots[userPhone] {
		if id != snap.ID && existing != nil {
			existingOtherBytes += existing.SizeBytes
		}
	}
	if existingOtherBytes+snap.SizeBytes > limitBytes {
		return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
			"max_mb": strconv.Itoa(quotaMB),
		})
	}

	if len(rawGraph) > 0 {
		_ = drv.Put(objKey, "application/json", bytes.NewReader(rawGraph))
	}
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
	s.persistSnapshotLocked(&cp)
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
	if cp.GraphJSON == nil && cp.SnapshotKey != "" {
		if drv, err := s.storage.For(cp.Storage); err == nil {
			if raw, rErr := drv.Read(cp.SnapshotKey); rErr == nil && len(raw) > 0 {
				var parsed map[string]any
				if json.Unmarshal(raw, &parsed) == nil {
					cp.GraphJSON = parsed
				}
			}
		}
	}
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
	if snap.SnapshotKey != "" {
		if drv, err := s.storage.For(snap.Storage); err == nil {
			_ = drv.Delete(snap.SnapshotKey)
		}
	}
	s.softDeleteSnapshotLocked(userPhone, strings.TrimSpace(projectID))
	delete(userMap, strings.TrimSpace(projectID))
	return nil
}
