package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"halo-canvas/internal/infrastructure/database"
	contentclient "halo-canvas/internal/module/content/client"
	contentmodel "halo-canvas/internal/module/content/model"
	contentservice "halo-canvas/internal/module/content/service"
	"halo-canvas/internal/shared/uuidv7"
)

func TestCommunityCanvasLifecycleUUIDv7AndSanitization(t *testing.T) {
	ctx := context.Background()
	repo := contentmodel.New(database.NewMemory())
	svc := contentservice.New(
		repo,
		contentclient.NewModerationClient("", ""),
		contentclient.NewPromptSourceClient(),
		nil,
	)

	initial, err := svc.ListCommunityCanvases(ctx, contentservice.CommunityListFilter{Sort: "featured"})
	if err != nil {
		t.Fatalf("list initial community canvases: %v", err)
	}
	if len(initial) < 6 {
		t.Fatalf("expected at least 6 seeded community canvases, got %d", len(initial))
	}
	for _, it := range initial {
		if !uuidv7.IsValid(it.ID) {
			t.Fatalf("expected seeded canvas ID to be UUIDv7, got %q", it.ID)
		}
	}

	authorA := uuidv7.New()
	viewerB := uuidv7.New()

	rawDoc := json.RawMessage(`{
		"id": "local-proj-1",
		"title": "本地工程",
		"schemaVersion": 1,
		"nodes": [
			{
				"id": "n1",
				"type": "image",
				"title": "锚点图",
				"position": {"x": 100, "y": 120},
				"width": 280,
				"height": 220,
				"metadata": {
					"prompt": "clean ceramic bottle",
					"apiKey": "sk-secret-do-not-leak",
					"storageKey": "image:local-key",
					"content": "C:\\Users\\demo\\secret.png",
					"status": "loading",
					"model": "halo-official::grp::flux-kontext-pro"
				}
			},
			{
				"id": "n2",
				"type": "video",
				"title": "分镜视频",
				"position": {"x": 450, "y": 120},
				"width": 300,
				"height": 220,
				"metadata": {
					"prompt": "slow dolly in",
					"model": "halo-official::grp::seedance-1.5-lite"
				}
			}
		],
		"connections": [{"id": "c1", "fromNodeId": "n1", "toNodeId": "n2"}]
	}`)

	published, err := svc.PublishCommunityCanvas(ctx, authorA, "13800138001", "林制片", contentservice.PublishCommunityCanvasInput{
		SourceProjectID: "local-proj-1",
		Title:           "陶瓷香氛微距推镜",
		Summary:         "替换首张香氛瓶即可一键复刻",
		Category:        "电商广告",
		AspectRatio:     "9:16",
		Visibility:      "public",
		CanvasSnapshot:  rawDoc,
	})
	if err != nil {
		t.Fatalf("publish community canvas: %v", err)
	}
	if !uuidv7.IsValid(published.ID) {
		t.Fatalf("expected published canvas ID to be UUIDv7, got %q", published.ID)
	}
	if !strings.HasPrefix(published.ShareCode, "HC-") {
		t.Fatalf("expected HC- share code, got %q", published.ShareCode)
	}
	if published.NodeCount != 2 || published.ConnectionCount != 1 {
		t.Fatalf("unexpected graph counts: nodes=%d conns=%d", published.NodeCount, published.ConnectionCount)
	}
	snapStr := string(published.CanvasSnapshot)
	if strings.Contains(snapStr, "sk-secret-do-not-leak") || strings.Contains(snapStr, "C:\\\\Users") || strings.Contains(snapStr, "image:local-key") {
		t.Fatalf("snapshot leaked sensitive or local fields: %s", snapStr)
	}

	// Lookup by lowercase share code
	byCode, err := svc.GetCommunityCanvas(ctx, strings.ToLower(published.ShareCode), viewerB, "13800138002", false)
	if err != nil || byCode.ID != published.ID {
		t.Fatalf("lookup by share code failed: err=%v", err)
	}

	// Toggle like on & off
	liked, count, err := svc.ToggleCommunityLike(ctx, published.ID, viewerB, "13800138002")
	if err != nil || !liked || count != 1 {
		t.Fatalf("first like failed: liked=%v count=%d err=%v", liked, count, err)
	}
	liked, count, err = svc.ToggleCommunityLike(ctx, published.ID, viewerB, "13800138002")
	if err != nil || liked || count != 0 {
		t.Fatalf("unlike failed: liked=%v count=%d err=%v", liked, count, err)
	}

	// Comment + SafetyChecker moderation check + remix counter
	comment, err := svc.AddCommunityComment(ctx, published.ID, viewerB, "13800138002", "阿泽", "光影结构很实用！", "")
	if err != nil || comment.Content != "光影结构很实用！" || !uuidv7.IsValid(comment.ID) {
		t.Fatalf("add comment failed: %+v err=%v", comment, err)
	}
	if _, modErr := svc.AddCommunityComment(ctx, published.ID, viewerB, "13800138002", "阿泽", "illegal_terror_demo", ""); modErr == nil {
		t.Fatalf("expected moderation block on prohibited keyword")
	}
	modRecs, _ := svc.ListModerationRecords(ctx)
	if len(modRecs) == 0 || !uuidv7.IsValid(modRecs[0].ID) {
		t.Fatalf("expected UUIDv7 moderation record logged, got %+v", modRecs)
	}

	remixed, err := svc.RecordCommunityRemix(ctx, published.ShareCode, viewerB, "13800138002")
	if err != nil || remixed.RemixCount != 1 || len(remixed.CanvasSnapshot) == 0 {
		t.Fatalf("remix failed: count=%d err=%v", remixed.RemixCount, err)
	}

	// Admin hide hides from public feed
	hidden := "hidden"
	if _, err := svc.AdminModerateCommunityCanvas(ctx, published.ID, nil, &hidden); err != nil {
		t.Fatalf("admin moderate hide failed: %v", err)
	}
	feedAfterHide, _ := svc.ListCommunityCanvases(ctx, contentservice.CommunityListFilter{Sort: "latest"})
	for _, item := range feedAfterHide {
		if item.ID == published.ID {
			t.Fatalf("hidden canvas must not appear in public feed")
		}
	}
}
