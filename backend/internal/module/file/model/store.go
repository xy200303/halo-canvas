package model

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm/clause"
	"halo-canvas/internal/infrastructure/database"
	filecontract "halo-canvas/internal/module/file/contract"
	"halo-canvas/internal/module/file/service"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

type uploadFileRow struct {
	ID          string     `gorm:"column:id;primaryKey"`
	UserID      *string    `gorm:"column:user_id"`
	Storage     string     `gorm:"column:storage"`
	Scene       string     `gorm:"column:scene"`
	FolderPath  string     `gorm:"column:folder_path"`
	ObjectKey   string     `gorm:"column:object_key"`
	Name        string     `gorm:"column:name"`
	ContentType string     `gorm:"column:content_type"`
	SizeBytes   int64      `gorm:"column:size_bytes"`
	SHA256Hex   string     `gorm:"column:sha256_hex"`
	ExpiresAt   *time.Time `gorm:"column:expires_at"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
}

func (uploadFileRow) TableName() string { return "upload_files" }

func toUploadFileRow(rec filecontract.FileRecord) uploadFileRow {
	var uidPtr *string
	if uuidv7.IsValid(strings.TrimSpace(rec.UserID)) {
		uid := strings.TrimSpace(rec.UserID)
		uidPtr = &uid
	}
	return uploadFileRow{
		ID:          rec.ID,
		UserID:      uidPtr,
		Storage:     rec.Storage,
		Scene:       rec.Scene,
		FolderPath:  rec.FolderPath,
		ObjectKey:   rec.ObjectKey,
		Name:        rec.Name,
		ContentType: rec.ContentType,
		SizeBytes:   rec.SizeBytes,
		SHA256Hex:   rec.SHA256Hex,
		ExpiresAt:   rec.ExpiresAt,
		CreatedAt:   rec.CreatedAt,
	}
}

func fromUploadFileRow(row uploadFileRow) filecontract.FileRecord {
	uid := ""
	if row.UserID != nil {
		uid = *row.UserID
	}
	return filecontract.FileRecord{
		ID:          row.ID,
		UserID:      uid,
		Scene:       row.Scene,
		FolderPath:  row.FolderPath,
		Storage:     row.Storage,
		ObjectKey:   row.ObjectKey,
		Name:        row.Name,
		ContentType: row.ContentType,
		SizeBytes:   row.SizeBytes,
		SHA256Hex:   row.SHA256Hex,
		ExpiresAt:   row.ExpiresAt,
		CreatedAt:   row.CreatedAt,
	}
}

type Repo struct {
	store *database.Store
	mu    sync.RWMutex
	files map[string]filecontract.FileRecord
}

var _ service.Store = (*Repo)(nil)

func New(store *database.Store) *Repo {
	return &Repo{
		store: store,
		files: make(map[string]filecontract.FileRecord),
	}
}

func (r *Repo) dbEnabled() bool {
	return r.store != nil && r.store.Enabled()
}

func (r *Repo) Save(ctx context.Context, rec filecontract.FileRecord) error {
	if r.dbEnabled() {
		row := toUploadFileRow(rec)
		return r.store.DB.WithContext(ctx).
			Clauses(clause.OnConflict{UpdateAll: true}).
			Create(&row).Error
	}
	r.mu.Lock()
	r.files[rec.ID] = rec
	r.mu.Unlock()
	return nil
}

func (r *Repo) GetByID(ctx context.Context, fileID string) (*filecontract.FileRecord, error) {
	fid := strings.TrimSpace(fileID)
	if fid == "" {
		return nil, errs.NotFound()
	}
	if r.dbEnabled() {
		if !uuidv7.IsValid(fid) {
			return nil, errs.NotFound()
		}
		var row uploadFileRow
		if err := r.store.DB.WithContext(ctx).Where("id = ?", fid).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		rec := fromUploadFileRow(row)
		return &rec, nil
	}
	r.mu.RLock()
	rec, ok := r.files[fid]
	r.mu.RUnlock()
	if !ok {
		return nil, errs.NotFound()
	}
	cp := rec
	return &cp, nil
}

func (r *Repo) List(ctx context.Context, ownerUserID, ownerPhone, scene, folderPrefix string) ([]filecontract.FileRecord, error) {
	if r.dbEnabled() {
		// If caller filtered by a phone that couldn't resolve to a valid UUID, return empty result instead of invalid UUID query
		if ownerPhone != "" && ownerUserID == "" {
			return []filecontract.FileRecord{}, nil
		}
		q := r.store.DB.WithContext(ctx).Model(&uploadFileRow{}).Order("created_at DESC")
		if ownerUserID != "" {
			if !uuidv7.IsValid(ownerUserID) {
				return []filecontract.FileRecord{}, nil
			}
			q = q.Where("user_id = ?", ownerUserID)
		}
		if scene != "" {
			q = q.Where("scene = ?", scene)
		}
		if folderPrefix != "" && folderPrefix != "/" {
			q = q.Where("folder_path LIKE ?", bind.EscapeLike(folderPrefix)+"%")
		}
		var rows []uploadFileRow
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]filecontract.FileRecord, 0, len(rows))
		for _, row := range rows {
			out = append(out, fromUploadFileRow(row))
		}
		return out, nil
	}

	r.mu.RLock()
	out := make([]filecontract.FileRecord, 0, len(r.files))
	for _, rec := range r.files {
		if ownerUserID != "" || ownerPhone != "" {
			matchID := ownerUserID != "" && rec.UserID == ownerUserID
			matchPhone := ownerPhone != "" && (rec.UserPhone == ownerPhone || rec.UserID == ownerPhone)
			if !matchID && !matchPhone {
				continue
			}
		}
		if scene != "" && rec.Scene != scene {
			continue
		}
		if folderPrefix != "" && folderPrefix != "/" && !strings.HasPrefix(rec.FolderPath, folderPrefix) {
			continue
		}
		out = append(out, rec)
	}
	r.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *Repo) Delete(ctx context.Context, fileID string) error {
	fid := strings.TrimSpace(fileID)
	if fid == "" {
		return errs.NotFound()
	}
	if r.dbEnabled() {
		if !uuidv7.IsValid(fid) {
			return errs.NotFound()
		}
		return r.store.DB.WithContext(ctx).Where("id = ?", fid).Delete(&uploadFileRow{}).Error
	}
	r.mu.Lock()
	delete(r.files, fid)
	r.mu.Unlock()
	return nil
}
