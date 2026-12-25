package contract

import (
	"context"
	"time"
)

type CloudProjectSnapshot struct {
	ID          string         `json:"id"`
	RecordUUID  string         `json:"record_uuid,omitempty"`
	UserID      string         `json:"user_id"`
	Title       string         `json:"title"`
	Storage     string         `json:"storage"`
	SnapshotKey string         `json:"snapshot_key,omitempty"`
	NodeCount   int            `json:"node_count"`
	Version     int            `json:"version"`
	SizeBytes   int64          `json:"size_bytes"`
	GraphJSON   map[string]any `json:"graph_json,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type Service interface {
	SaveProjectSnapshot(ctx context.Context, userID string, snap CloudProjectSnapshot, quotaMB int) (*CloudProjectSnapshot, error)
	GetProjectSnapshot(ctx context.Context, userID, projectKey string) (*CloudProjectSnapshot, error)
	DeleteProjectSnapshot(ctx context.Context, userID, projectKey string) error
	ListProjectSnapshots(ctx context.Context, userID string) ([]CloudProjectSnapshot, error)
}
