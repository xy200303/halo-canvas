package contract

import (
	"context"
	"time"
)

const (
	SceneCanvasJSON = "canvas_json"
	SceneTemp30D    = "temp30d"
	SceneCommunity  = "community"
	SceneAvatar     = "avatar"
	SceneInvoice    = "invoice"
	SceneRelease    = "release"
)

type FileRecord struct {
	ID          string     `json:"file_id"`
	UserID      string     `json:"user_id"`
	UserPhone   string     `json:"user_phone,omitempty"`
	Scene       string     `json:"scene"`
	FolderPath  string     `json:"folder_path"`
	Storage     string     `json:"storage"`
	ObjectKey   string     `json:"object_key"`
	Name        string     `json:"name"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	SHA256Hex   string     `json:"sha256_hex"`
	SignedURL   string     `json:"signed_url"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type FileTreeNode struct {
	Key        string         `json:"key"`
	Title      string         `json:"title"`
	Scene      string         `json:"scene"`
	FolderPath string         `json:"folder_path"`
	IsDir      bool           `json:"is_dir"`
	FileCount  int            `json:"file_count"`
	TotalBytes int64          `json:"total_bytes"`
	Children   []FileTreeNode `json:"children,omitempty"`
}

type SaveFileInput struct {
	UserID      string
	UserPhone   string
	Scene       string
	FolderPath  string
	FileName    string
	ContentType string
	Data        []byte
	TTL         time.Duration
}

type Service interface {
	SaveFile(ctx context.Context, in SaveFileInput) (*FileRecord, error)
	GetFileMeta(ctx context.Context, fileID string) (*FileRecord, error)
	ReadFileContent(ctx context.Context, fileID string) (*FileRecord, []byte, string, error)
	ListFiles(ctx context.Context, ownerUserID, scene, folderPrefix string) ([]FileRecord, error)
	BuildFileTree(ctx context.Context, ownerUserID string) ([]FileTreeNode, error)
	DeleteFile(ctx context.Context, ownerUserID string, isAdmin bool, fileID string) error
	SignedURL(fileID string) string
	VerifySignedAccess(fileID, exp, sig string) bool
}
