package dto

import "time"

type ObjectPutResponse struct {
	ObjectKey string `json:"object_key"`
}

type UploadFileResponse struct {
	FileID      string     `json:"file_id"`
	UserID      string     `json:"user_id,omitempty"`
	UserPhone   string     `json:"user_phone,omitempty"`
	Scene       string     `json:"scene"`
	FolderPath  string     `json:"folder_path"`
	Storage     string     `json:"storage"`
	ObjectKey   string     `json:"object_key"`
	Name        string     `json:"name"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	SignedURL   string     `json:"signed_url"`
	PublicURL   string     `json:"public_url"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type DeleteFileResponse struct {
	Deleted bool   `json:"deleted"`
	FileID  string `json:"file_id,omitempty"`
}
