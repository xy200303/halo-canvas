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
	snapshots map[string]map[string]*CloudProjectSnapshot // used only when s.db == nil (in-memory unit tests)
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

	if s.db != nil {
		var existingOtherBytes int64
		_ = s.db.Model(&cloudProjectRow{}).
			Where("user_phone = ? AND id <> ? AND deleted_at IS NULL", userPhone, snap.ID).
			Select("COALESCE(SUM(size_bytes), 0)").
			Scan(&existingOtherBytes).Error
		if existingOtherBytes+snap.SizeBytes > limitBytes {
			return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
				"max_mb": strconv.Itoa(quotaMB),
			})
		}
		if len(rawGraph) > 0 {
			if err := drv.Put(objKey, "application/json", bytes.NewReader(rawGraph)); err != nil {
				return nil, err
			}
		}
		snap.UserPhone = userPhone
		snap.Storage = drv.Name()
		snap.SnapshotKey = objKey
		snap.UpdatedAt = time.Now()
		var prev cloudProjectRow
		if err := s.db.Where("id = ? AND user_phone = ?", snap.ID, userPhone).First(&prev).Error; err == nil {
			snap.Version = prev.Version + 1
		} else if snap.Version <= 0 {
			snap.Version = 1
		}
		if err := s.persistSnapshotDB(&snap); err != nil {
			return nil, err
		}
		cp := snap
		return &cp, nil
	}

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
	return &cp, nil
}

func (s *Service) ListProjectSnapshots(_ context.Context, userPhone string) ([]CloudProjectSnapshot, error) {
	if s.db != nil {
		var rows []cloudProjectRow
		if err := s.db.Where("user_phone = ? AND deleted_at IS NULL", userPhone).
			Order("updated_at DESC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]CloudProjectSnapshot, 0, len(rows))
		for _, r := range rows {
			out = append(out, fromCloudProjectRow(r))
		}
		return out, nil
	}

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
	pid := strings.TrimSpace(projectID)
	if s.db != nil {
		var row cloudProjectRow
		if err := s.db.Where("id = ? AND user_phone = ? AND deleted_at IS NULL", pid, userPhone).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		cp := fromCloudProjectRow(row)
		if cp.SnapshotKey != "" {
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

	s.mu.RLock()
	defer s.mu.RUnlock()
	userMap := s.snapshots[userPhone]
	if userMap == nil {
		return nil, errs.NotFound()
	}
	snap, ok := userMap[pid]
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
	pid := strings.TrimSpace(projectID)
	if s.db != nil {
		var row cloudProjectRow
		if err := s.db.Where("id = ? AND user_phone = ? AND deleted_at IS NULL", pid, userPhone).First(&row).Error; err != nil {
			return errs.NotFound()
		}
		if row.SnapshotKey != "" {
			if drv, err := s.storage.For(row.Storage); err == nil {
				_ = drv.Delete(row.SnapshotKey)
			}
		}
		now := time.Now()
		return s.db.Model(&cloudProjectRow{}).
			Where("id = ? AND user_phone = ?", pid, userPhone).
			Update("deleted_at", &now).Error
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	userMap := s.snapshots[userPhone]
	if userMap == nil {
		return errs.NotFound()
	}
	snap, ok := userMap[pid]
	if !ok {
		return errs.NotFound()
	}
	if snap.SnapshotKey != "" {
		if drv, err := s.storage.For(snap.Storage); err == nil {
			_ = drv.Delete(snap.SnapshotKey)
		}
	}
	delete(userMap, pid)
	return nil
}
