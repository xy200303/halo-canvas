package model

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm/clause"
	"halo-canvas/internal/infrastructure/database"
	synccontract "halo-canvas/internal/module/sync/contract"
	"halo-canvas/internal/module/sync/service"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

type cloudProjectRow struct {
	ID          string     `gorm:"column:id;primaryKey"`
	UserID      string     `gorm:"column:user_id"`
	ProjectKey  string     `gorm:"column:project_key"`
	Title       string     `gorm:"column:title"`
	Storage     string     `gorm:"column:storage"`
	SnapshotKey string     `gorm:"column:snapshot_key"`
	NodeCount   int        `gorm:"column:node_count"`
	Version     int        `gorm:"column:version"`
	SizeBytes   int64      `gorm:"column:size_bytes"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
	DeletedAt   *time.Time `gorm:"column:deleted_at"`
}

func (cloudProjectRow) TableName() string { return "cloud_projects" }

func fromCloudProjectRow(r cloudProjectRow) synccontract.CloudProjectSnapshot {
	return synccontract.CloudProjectSnapshot{
		ID:          r.ProjectKey,
		RecordUUID:  r.ID,
		UserID:      r.UserID,
		Title:       r.Title,
		Storage:     r.Storage,
		SnapshotKey: r.SnapshotKey,
		NodeCount:   r.NodeCount,
		Version:     r.Version,
		SizeBytes:   r.SizeBytes,
		UpdatedAt:   r.UpdatedAt,
	}
}

type memEntry struct {
	snap    synccontract.CloudProjectSnapshot
	deleted bool
}

type Repo struct {
	store *database.Store
	mu    sync.RWMutex
	items map[string]map[string]memEntry // userID -> projectKey -> memEntry
}

var _ service.Store = (*Repo)(nil)

func New(store *database.Store) *Repo {
	return &Repo{
		store: store,
		items: make(map[string]map[string]memEntry),
	}
}

func (r *Repo) dbEnabled() bool {
	return r.store != nil && r.store.Enabled()
}

func (r *Repo) SumOtherBytes(ctx context.Context, userID, excludeProjectKey string) (int64, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(userID) {
			return 0, nil
		}
		var total int64
		err := r.store.DB.WithContext(ctx).
			Model(&cloudProjectRow{}).
			Where("user_id = ? AND project_key <> ? AND deleted_at IS NULL", userID, excludeProjectKey).
			Select("COALESCE(SUM(size_bytes), 0)").
			Scan(&total).Error
		return total, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var total int64
	for pk, entry := range r.items[userID] {
		if pk != excludeProjectKey && !entry.deleted {
			total += entry.snap.SizeBytes
		}
	}
	return total, nil
}

func (r *Repo) FindIncludingDeleted(ctx context.Context, userID, projectKey string) (*synccontract.CloudProjectSnapshot, bool, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(userID) {
			return nil, false, errs.NotFound()
		}
		var row cloudProjectRow
		if err := r.store.DB.WithContext(ctx).
			Where("user_id = ? AND project_key = ?", userID, projectKey).
			First(&row).Error; err != nil {
			return nil, false, errs.NotFound()
		}
		cp := fromCloudProjectRow(row)
		return &cp, row.DeletedAt != nil, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	userMap := r.items[userID]
	if userMap == nil {
		return nil, false, errs.NotFound()
	}
	entry, ok := userMap[projectKey]
	if !ok {
		return nil, false, errs.NotFound()
	}
	cp := entry.snap
	return &cp, entry.deleted, nil
}

func (r *Repo) Upsert(ctx context.Context, snap synccontract.CloudProjectSnapshot) error {
	recID := snap.RecordUUID
	if !uuidv7.IsValid(recID) {
		recID = uuidv7.New()
		snap.RecordUUID = recID
	}
	if r.dbEnabled() {
		row := cloudProjectRow{
			ID:          recID,
			UserID:      snap.UserID,
			ProjectKey:  snap.ID,
			Title:       snap.Title,
			Storage:     snap.Storage,
			SnapshotKey: snap.SnapshotKey,
			NodeCount:   snap.NodeCount,
			Version:     snap.Version,
			SizeBytes:   snap.SizeBytes,
			UpdatedAt:   snap.UpdatedAt,
			DeletedAt:   nil,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "project_key"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"title", "storage", "snapshot_key", "node_count", "version", "size_bytes", "updated_at", "deleted_at",
			}),
		}).Create(&row).Error
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.items[snap.UserID] == nil {
		r.items[snap.UserID] = make(map[string]memEntry)
	}
	cp := snap
	cp.GraphJSON = nil
	r.items[snap.UserID][snap.ID] = memEntry{snap: cp, deleted: false}
	return nil
}

func (r *Repo) ListActive(ctx context.Context, userID string) ([]synccontract.CloudProjectSnapshot, error) {
	if r.dbEnabled() {
		if !uuidv7.IsValid(userID) {
			return []synccontract.CloudProjectSnapshot{}, nil
		}
		var rows []cloudProjectRow
		if err := r.store.DB.WithContext(ctx).
			Where("user_id = ? AND deleted_at IS NULL", userID).
			Order("updated_at DESC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]synccontract.CloudProjectSnapshot, 0, len(rows))
		for _, row := range rows {
			out = append(out, fromCloudProjectRow(row))
		}
		return out, nil
	}
	r.mu.RLock()
	out := make([]synccontract.CloudProjectSnapshot, 0, len(r.items[userID]))
	for _, entry := range r.items[userID] {
		if !entry.deleted {
			cp := entry.snap
			cp.GraphJSON = nil
			out = append(out, cp)
		}
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

func (r *Repo) GetActive(ctx context.Context, userID, projectKey string) (*synccontract.CloudProjectSnapshot, error) {
	uid := strings.TrimSpace(userID)
	pkey := strings.TrimSpace(projectKey)
	if uid == "" || pkey == "" {
		return nil, errs.NotFound()
	}
	if r.dbEnabled() {
		if !uuidv7.IsValid(uid) {
			return nil, errs.NotFound()
		}
		var row cloudProjectRow
		q := r.store.DB.WithContext(ctx).Where("user_id = ? AND deleted_at IS NULL", uid)
		if uuidv7.IsValid(pkey) {
			q = q.Where("(project_key = ? OR id = ?)", pkey, pkey)
		} else {
			q = q.Where("project_key = ?", pkey)
		}
		if err := q.First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		cp := fromCloudProjectRow(row)
		return &cp, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	userMap := r.items[uid]
	if userMap == nil {
		return nil, errs.NotFound()
	}
	if entry, ok := userMap[pkey]; ok && !entry.deleted {
		cp := entry.snap
		return &cp, nil
	}
	for _, entry := range userMap {
		if !entry.deleted && entry.snap.RecordUUID == pkey {
			cp := entry.snap
			return &cp, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) SoftDelete(ctx context.Context, userID, projectKey string) error {
	uid := strings.TrimSpace(userID)
	pkey := strings.TrimSpace(projectKey)
	if r.dbEnabled() {
		if !uuidv7.IsValid(uid) {
			return errs.NotFound()
		}
		now := time.Now()
		q := r.store.DB.WithContext(ctx).Model(&cloudProjectRow{}).Where("user_id = ? AND deleted_at IS NULL", uid)
		if uuidv7.IsValid(pkey) {
			q = q.Where("(project_key = ? OR id = ?)", pkey, pkey)
		} else {
			q = q.Where("project_key = ?", pkey)
		}
		res := q.Update("deleted_at", &now)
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
	userMap := r.items[uid]
	if userMap == nil {
		return errs.NotFound()
	}
	if entry, ok := userMap[pkey]; ok && !entry.deleted {
		entry.deleted = true
		userMap[pkey] = entry
		return nil
	}
	for k, entry := range userMap {
		if !entry.deleted && entry.snap.RecordUUID == pkey {
			entry.deleted = true
			userMap[k] = entry
			return nil
		}
	}
	return errs.NotFound()
}
