package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"halo-canvas/internal/infrastructure/storage"
	billingcontract "halo-canvas/internal/module/billing/contract"
	synccontract "halo-canvas/internal/module/sync/contract"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

// Store 抽象云端画布工程快照元数据持久化，由 sync/model 实现注入。
type Store interface {
	SumOtherBytes(ctx context.Context, userID, excludeProjectKey string) (int64, error)
	FindIncludingDeleted(ctx context.Context, userID, projectKey string) (*synccontract.CloudProjectSnapshot, bool, error)
	Upsert(ctx context.Context, snap synccontract.CloudProjectSnapshot) error
	ListActive(ctx context.Context, userID string) ([]synccontract.CloudProjectSnapshot, error)
	GetActive(ctx context.Context, userID, projectKey string) (*synccontract.CloudProjectSnapshot, error)
	SoftDelete(ctx context.Context, userID, projectKey string) error
}

type Service struct {
	store    Store
	storage  *storage.Registry
	billing  billingcontract.Service
	settings systemcontract.SettingsReader
}

var _ synccontract.Service = (*Service)(nil)

func New(
	store Store,
	storageReg *storage.Registry,
	billing billingcontract.Service,
	settings systemcontract.SettingsReader,
) *Service {
	return &Service{
		store:    store,
		storage:  storageReg,
		billing:  billing,
		settings: settings,
	}
}

// SyncForUser 结合系统单快照上限与用户当前会员套餐云同步配额保存画布工程快照。
func (s *Service) SyncForUser(ctx context.Context, userID string, snap synccontract.CloudProjectSnapshot) (*synccontract.CloudProjectSnapshot, error) {
	maxSingleMB := 0
	if s.settings != nil {
		sys := s.settings.GetSystemSettings(ctx)
		if sys.MaxCanvasSnapshotMB > 0 {
			maxSingleMB = sys.MaxCanvasSnapshotMB
		}
	}
	quotaMB := 128
	if s.billing != nil {
		if ent, err := s.billing.GetActiveEntitlement(ctx, userID); err == nil && ent != nil && ent.Entitlements.CloudSyncMB > 0 {
			quotaMB = ent.Entitlements.CloudSyncMB
		}
	}
	return s.saveProjectSnapshotWithSingleCap(ctx, userID, snap, quotaMB, maxSingleMB)
}

func (s *Service) SaveProjectSnapshot(ctx context.Context, userID string, snap synccontract.CloudProjectSnapshot, quotaMB int) (*synccontract.CloudProjectSnapshot, error) {
	return s.saveProjectSnapshotWithSingleCap(ctx, userID, snap, quotaMB, 0)
}

func (s *Service) saveProjectSnapshotWithSingleCap(ctx context.Context, userID string, snap synccontract.CloudProjectSnapshot, quotaMB, maxSingleMB int) (*synccontract.CloudProjectSnapshot, error) {
	userID = strings.TrimSpace(userID)
	projectKey := strings.TrimSpace(snap.ID)
	if userID == "" || projectKey == "" || s.storage == nil {
		return nil, errs.BadRequest()
	}
	if quotaMB <= 0 {
		return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
			"max_mb": "0",
		})
	}

	prev, _, _ := s.store.FindIncludingDeleted(ctx, userID, projectKey)

	var rawGraph []byte
	if snap.GraphJSON != nil {
		encoded, err := json.Marshal(snap.GraphJSON)
		if err != nil {
			return nil, errs.BadRequest()
		}
		rawGraph = encoded
	}

	var sizeBytes int64
	if len(rawGraph) > 0 {
		sizeBytes = int64(len(rawGraph))
	} else if prev != nil {
		if prev.SizeBytes > 0 {
			sizeBytes = prev.SizeBytes
		}
	} else if snap.SizeBytes > 0 {
		sizeBytes = snap.SizeBytes
	} else {
		rawGraph = []byte("{}")
		sizeBytes = int64(len(rawGraph))
	}

	if maxSingleMB > 0 && sizeBytes > int64(maxSingleMB)*1024*1024 {
		return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
			"max_mb": strconv.Itoa(maxSingleMB),
		})
	}

	limitBytes := int64(quotaMB) * 1024 * 1024
	if sizeBytes > limitBytes {
		return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
			"max_mb": strconv.Itoa(quotaMB),
		})
	}

	otherBytes, err := s.store.SumOtherBytes(ctx, userID, projectKey)
	if err != nil {
		return nil, err
	}
	if otherBytes+sizeBytes > limitBytes {
		return nil, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
			"max_mb": strconv.Itoa(quotaMB),
		})
	}

	recordUUID := ""
	version := snap.Version
	oldKey := ""
	oldStorage := ""
	if prev != nil {
		recordUUID = prev.RecordUUID
		version = prev.Version + 1
		oldKey = prev.SnapshotKey
		oldStorage = prev.Storage
	}
	if !uuidv7.IsValid(recordUUID) {
		recordUUID = uuidv7.New()
	}
	if version <= 0 {
		version = 1
	}

	drv := s.storage.Default()
	storageName := drv.Name()
	objKey := storage.BuildASCIIObjectKey("canvas_json", userID, recordUUID, "snapshot.json")
	if len(rawGraph) > 0 {
		if err := drv.Put(objKey, "application/json", bytes.NewReader(rawGraph)); err != nil {
			return nil, err
		}
	} else if prev != nil && prev.SnapshotKey != "" {
		objKey = prev.SnapshotKey
		if prev.Storage != "" {
			storageName = prev.Storage
		}
	}

	title := strings.TrimSpace(snap.Title)
	if title == "" {
		title = "未命名画布"
	}

	saved := synccontract.CloudProjectSnapshot{
		ID:          projectKey,
		RecordUUID:  recordUUID,
		UserID:      userID,
		Title:       title,
		Storage:     storageName,
		SnapshotKey: objKey,
		NodeCount:   snap.NodeCount,
		Version:     version,
		SizeBytes:   sizeBytes,
		GraphJSON:   snap.GraphJSON,
		UpdatedAt:   time.Now(),
	}
	if err := s.store.Upsert(ctx, saved); err != nil {
		return nil, err
	}
	if oldKey != "" && (oldKey != saved.SnapshotKey || (oldStorage != "" && oldStorage != saved.Storage)) {
		delDriverName := oldStorage
		if delDriverName == "" {
			delDriverName = drv.Name()
		}
		if oldDrv, dErr := s.storage.For(delDriverName); dErr == nil {
			_ = oldDrv.Delete(oldKey)
		}
	}
	return &saved, nil
}

func (s *Service) ListProjectSnapshots(ctx context.Context, userID string) ([]synccontract.CloudProjectSnapshot, error) {
	return s.store.ListActive(ctx, strings.TrimSpace(userID))
}

func (s *Service) GetProjectSnapshot(ctx context.Context, userID, projectKey string) (*synccontract.CloudProjectSnapshot, error) {
	rec, err := s.store.GetActive(ctx, strings.TrimSpace(userID), strings.TrimSpace(projectKey))
	if err != nil || rec == nil {
		return nil, errs.NotFound()
	}
	if rec.GraphJSON == nil && rec.SnapshotKey != "" && s.storage != nil {
		if drv, dErr := s.storage.For(rec.Storage); dErr == nil {
			if raw, rErr := drv.Read(rec.SnapshotKey); rErr == nil && len(raw) > 0 {
				var parsed map[string]any
				if json.Unmarshal(raw, &parsed) == nil {
					rec.GraphJSON = parsed
				}
			}
		}
	}
	return rec, nil
}

func (s *Service) DeleteProjectSnapshot(ctx context.Context, userID, projectKey string) error {
	uid := strings.TrimSpace(userID)
	pkey := strings.TrimSpace(projectKey)
	rec, err := s.store.GetActive(ctx, uid, pkey)
	if err != nil || rec == nil {
		return errs.NotFound()
	}
	if rec.SnapshotKey != "" && s.storage != nil {
		if drv, dErr := s.storage.For(rec.Storage); dErr == nil {
			_ = drv.Delete(rec.SnapshotKey)
		}
	}
	return s.store.SoftDelete(ctx, uid, pkey)
}
