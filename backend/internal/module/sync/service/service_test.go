package service_test

import (
	"context"
	"testing"

	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/infrastructure/storage"
	synccontract "halo-canvas/internal/module/sync/contract"
	syncmodel "halo-canvas/internal/module/sync/model"
	syncservice "halo-canvas/internal/module/sync/service"
	"halo-canvas/internal/shared/uuidv7"
)

func TestCloudProjectSnapshotLifecycleAndQuota(t *testing.T) {
	ctx := context.Background()
	reg := storage.NewRegistry(
		"http://127.0.0.1:8080",
		config.UploadConfig{Mode: "local", LocalDir: t.TempDir(), LinkSecret: "sync-secret"},
		config.COSConfig{},
		config.OSSConfig{},
	)
	repo := syncmodel.New(database.NewMemory())
	svc := syncservice.New(repo, reg, nil, nil)

	userID := uuidv7.New()
	saved, err := svc.SaveProjectSnapshot(ctx, userID, synccontract.CloudProjectSnapshot{
		ID:        "canvas-proj-01",
		Title:     "短剧分镜工程",
		NodeCount: 4,
		GraphJSON: map[string]any{"nodes": []any{"n1", "n2"}, "schemaVersion": 1},
	}, 1)
	if err != nil {
		t.Fatalf("save project snapshot: %v", err)
	}
	if !uuidv7.IsValid(saved.RecordUUID) {
		t.Fatalf("expected standard 36-char UUIDv7 RecordUUID, got %q", saved.RecordUUID)
	}
	if saved.Version != 1 {
		t.Fatalf("expected version 1, got %d", saved.Version)
	}

	// Second save increments version while preserving RecordUUID
	saved2, err := svc.SaveProjectSnapshot(ctx, userID, synccontract.CloudProjectSnapshot{
		ID:        "canvas-proj-01",
		Title:     "短剧分镜工程 V2",
		NodeCount: 5,
		GraphJSON: map[string]any{"nodes": []any{"n1", "n2", "n3"}, "schemaVersion": 1},
	}, 1)
	if err != nil {
		t.Fatalf("save second version: %v", err)
	}
	if saved2.Version != 2 || saved2.RecordUUID != saved.RecordUUID {
		t.Fatalf("expected version=2 and stable RecordUUID, got v=%d uuid=%s", saved2.Version, saved2.RecordUUID)
	}

	// Quota exceeded check
	if _, err := svc.SaveProjectSnapshot(ctx, userID, synccontract.CloudProjectSnapshot{
		ID:        "canvas-proj-oversize",
		Title:     "超限快照",
		SizeBytes: 2 * 1024 * 1024,
	}, 1); err == nil {
		t.Fatalf("expected quota exceeded error")
	}

	// Fetch round-trip
	loaded, err := svc.GetProjectSnapshot(ctx, userID, "canvas-proj-01")
	if err != nil || loaded.GraphJSON == nil || loaded.Title != "短剧分镜工程 V2" {
		t.Fatalf("get project snapshot mismatch: %+v err=%v", loaded, err)
	}

	// Delete & verify not found
	if err := svc.DeleteProjectSnapshot(ctx, userID, "canvas-proj-01"); err != nil {
		t.Fatalf("delete project snapshot: %v", err)
	}
	if _, err := svc.GetProjectSnapshot(ctx, userID, "canvas-proj-01"); err == nil {
		t.Fatalf("expected deleted project snapshot to return NotFound")
	}
}
