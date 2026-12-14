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

func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	var rows []cloudProjectRow
	if err := db.Where("deleted_at IS NULL").Order("updated_at DESC").Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if s.snapshots[r.UserPhone] == nil {
			s.snapshots[r.UserPhone] = make(map[string]*CloudProjectSnapshot)
		}
		s.snapshots[r.UserPhone][r.ID] = &CloudProjectSnapshot{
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
	return nil
}

func (s *Service) persistSnapshotLocked(snap *CloudProjectSnapshot) {
	if s.db == nil || snap == nil {
		return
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
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) softDeleteSnapshotLocked(userPhone, projectID string) {
	if s.db == nil {
		return
	}
	now := time.Now()
	_ = s.db.Model(&cloudProjectRow{}).
		Where("id = ? AND user_phone = ?", projectID, userPhone).
		Update("deleted_at", &now).Error
}
