package sync

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type cloudProjectRow struct {
	ID          string     `gorm:"column:id;primaryKey"`
	UserPhone   string     `gorm:"column:user_phone"`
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

func fromCloudProjectRow(r cloudProjectRow) CloudProjectSnapshot {
	return CloudProjectSnapshot{
		ID:          r.ID,
		UserPhone:   r.UserPhone,
		Title:       r.Title,
		Storage:     r.Storage,
		SnapshotKey: r.SnapshotKey,
		NodeCount:   r.NodeCount,
		Version:     r.Version,
		SizeBytes:   r.SizeBytes,
		UpdatedAt:   r.UpdatedAt,
	}
}

// AttachDB binds direct PostgreSQL persistence via GORM with zero full-table startup preload.
func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db
	s.snapshots = make(map[string]map[string]*CloudProjectSnapshot)
	return nil
}

func (s *Service) persistSnapshotDB(snap *CloudProjectSnapshot) error {
	if s.db == nil || snap == nil {
		return nil
	}
	row := cloudProjectRow{
		ID:          snap.ID,
		UserPhone:   snap.UserPhone,
		Title:       snap.Title,
		Storage:     snap.Storage,
		SnapshotKey: snap.SnapshotKey,
		NodeCount:   snap.NodeCount,
		Version:     snap.Version,
		SizeBytes:   snap.SizeBytes,
		UpdatedAt:   snap.UpdatedAt,
		DeletedAt:   nil,
	}
	return s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
