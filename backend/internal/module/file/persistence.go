package file

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type uploadFileRow struct {
	ID          string     `gorm:"column:id;primaryKey"`
	UserPhone   *string    `gorm:"column:user_phone"`
	Scene       string     `gorm:"column:scene"`
	FolderPath  string     `gorm:"column:folder_path"`
	Storage     string     `gorm:"column:storage"`
	ObjectKey   string     `gorm:"column:object_key"`
	Name        string     `gorm:"column:name"`
	ContentType string     `gorm:"column:content_type"`
	SizeBytes   int64      `gorm:"column:size_bytes"`
	SHA256Hex   string     `gorm:"column:sha256_hex"`
	ExpiresAt   *time.Time `gorm:"column:expires_at"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
}

func (uploadFileRow) TableName() string { return "upload_files" }

func toUploadFileRow(rec *FileRecord) uploadFileRow {
	var phonePtr *string
	if rec.UserPhone != "" {
		p := rec.UserPhone
		phonePtr = &p
	}
	return uploadFileRow{
		ID:          rec.ID,
		UserPhone:   phonePtr,
		Scene:       rec.Scene,
		FolderPath:  rec.FolderPath,
		Storage:     rec.Storage,
		ObjectKey:   rec.ObjectKey,
		Name:        rec.Name,
		ContentType: rec.ContentType,
		SizeBytes:   rec.SizeBytes,
		SHA256Hex:   rec.SHA256Hex,
		ExpiresAt:   rec.ExpiresAt,
		CreatedAt:   rec.CreatedAt,
	}
}

func fromUploadFileRow(row uploadFileRow) *FileRecord {
	phone := ""
	if row.UserPhone != nil {
		phone = *row.UserPhone
	}
	return &FileRecord{
		ID:          row.ID,
		UserPhone:   phone,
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

// AttachDB binds PostgreSQL persistence via GORM, loading existing upload_files metadata and seeding empty baselines.
func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	var rows []uploadFileRow
	if err := db.Order("created_at DESC").Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		for _, rec := range s.files {
			r := toUploadFileRow(rec)
			_ = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&r).Error
		}
		return nil
	}
	s.files = make(map[string]*FileRecord, len(rows))
	for _, r := range rows {
		rec := fromUploadFileRow(r)
		s.files[rec.ID] = rec
	}
	return nil
}

func (s *Service) persistFileRecord(rec *FileRecord) {
	if s.db == nil || rec == nil {
		return
	}
	row := toUploadFileRow(rec)
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) deletePersistedFile(fileID string) {
	if s.db == nil || fileID == "" {
		return
	}
	_ = s.db.Where("id = ?", fileID).Delete(&uploadFileRow{}).Error
}
