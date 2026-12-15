package file

import (
	"context"
	"strings"
	"testing"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
)

func TestUnifiedFileTreeASCIIKeyAndOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	reg := storage.NewRegistry(
		"http://127.0.0.1:8080",
		config.UploadConfig{Mode: "local", LocalDir: tmpDir, LinkSecret: "test-link-secret"},
		config.COSConfig{},
		config.OSSConfig{},
	)
	svc := NewService(reg, "test-link-secret")

	saved, err := svc.SaveFile(ctx, SaveFileInput{
		UserPhone:   "13800138000",
		Scene:       SceneCanvasJSON,
		FolderPath:  "/projects/short-drama",
		FileName:    "霸总短剧第一集_中文名测试.json",
		ContentType: "application/json",
		Data:        []byte(`{"title":"霸总短剧"}`),
	})
	if err != nil {
		t.Fatalf("save file failed: %v", err)
	}

	// Rule 1: Pure ASCII object key while preserving UTF-8 human filename
	for i := 0; i < len(saved.ObjectKey); i++ {
		if saved.ObjectKey[i] > 127 {
			t.Fatalf("object_key must be strictly pure ASCII for COS/OSS compatibility, got %q", saved.ObjectKey)
		}
	}
	if saved.Name != "霸总短剧第一集_中文名测试.json" {
		t.Fatalf("expected original UTF-8 filename preserved, got %q", saved.Name)
	}
	if !strings.HasPrefix(saved.SignedURL, "/api/v1/files/"+saved.ID+"?") {
		t.Fatalf("expected HMAC signed preview URL without JWT, got %q", saved.SignedURL)
	}

	// Rule 2: Read strictly from recorded storage driver
	meta, data, redirect, err := svc.ReadFileContent(ctx, saved.ID)
	if err != nil || redirect != "" || string(data) != `{"title":"霸总短剧"}` || meta.Storage != "local" {
		t.Fatalf("read file content mismatch: meta=%+v data=%q err=%v", meta, string(data), err)
	}

	// Rule 3: Community cover scene is permanent (nil ExpiresAt) while temp30d sets 30-day TTL; tree has 6 roots
	cover, err := svc.SaveFile(ctx, SaveFileInput{
		UserPhone:   "13800138000",
		Scene:       SceneCommunity,
		FileName:    "cover.webp",
		ContentType: "image/webp",
		Data:        []byte("webp-cover"),
	})
	if err != nil || cover.ExpiresAt != nil {
		t.Fatalf("expected permanent community cover without ExpiresAt, got expires=%v err=%v", cover.ExpiresAt, err)
	}
	tree, err := svc.BuildFileTree(ctx, "13800138000")
	if err != nil || len(tree) != 6 {
		t.Fatalf("expected 6 standard scene roots in unified file tree, got %d err=%v", len(tree), err)
	}

	// Rule 4: Non-owner cannot delete another user's file
	if err := svc.DeleteFile(ctx, "13999999999", false, saved.ID); err == nil {
		t.Fatalf("expected cross-user delete to be forbidden")
	}
	if err := svc.DeleteFile(ctx, "13800138000", false, saved.ID); err != nil {
		t.Fatalf("expected owner delete to succeed, got %v", err)
	}
}
