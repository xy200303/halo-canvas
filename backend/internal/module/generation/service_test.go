package generation

import (
	"context"
	"testing"

	"github.com/halocanvas/halo-canvas/backend/internal/module/billing"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/shopspring/decimal"
)

func TestAsyncGatewayTaskLifecycleAndIdempotentCapture(t *testing.T) {
	signer, _ := crypto.NewEntitlementSignerFromHexSeed("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")
	billingSvc := billing.NewService(signer)
	genSvc := NewService(billingSvc, nil, nil)

	ctx := context.Background()
	userID := "13800138777"
	_, _ = billingSvc.GrantWelcomeBalanceOnce(ctx, userID, decimal.RequireFromString("30.00"))
	if _, err := billingSvc.HoldBalanceForTask(ctx, userID, "vid_test_1", decimal.RequireFromString("0.45")); err != nil {
		t.Fatalf("hold balance: %v", err)
	}

	genSvc.RecordAsyncSubmit(ctx, AsyncSubmitRecord{
		TaskID:           "vid_test_1",
		UpstreamTaskID:   "cgt_seedance_99",
		UserID:           userID,
		MediaType:        "video",
		ModelKey:         "seedance-2.0-pro",
		Prompt:           "neon alley",
		Resolution:       "720p",
		DurationSec:      5,
		ChannelID:        "ch_1",
		ChannelName:      "Volc Seedance",
		Protocol:         "volc_seedance",
		UpstreamModelID:  "doubao-seedance-2-0-pro",
		EstimatedYuan:    decimal.RequireFromString("0.45"),
		UpstreamCostYuan: decimal.RequireFromString("0.22"),
		CostFactor:       decimal.RequireFromString("1.00"),
	})

	found, ok := genSvc.FindTaskByUpstreamID(ctx, userID, "cgt_seedance_99")
	if !ok || found.ID != "vid_test_1" || found.Status != "running" {
		t.Fatalf("expected running task lookup by upstream id, got ok=%v task=%+v", ok, found)
	}

	genSvc.BindAuxLookupKey(ctx, "vid_test_1", "mm_file_123")
	if auxFound, auxOK := genSvc.FindTaskByUpstreamID(ctx, userID, "mm_file_123"); !auxOK || auxFound.ID != "vid_test_1" {
		t.Fatalf("expected lookup by bound aux file id")
	}

	doneTask, err := genSvc.CompleteAsyncTask(ctx, "vid_test_1", "http://127.0.0.1:8080/api/v1/files/object?key=temp30d/a.mp4")
	if err != nil || doneTask.Status != "succeeded" || !doneTask.GrossProfitYuan.Equal(decimal.RequireFromString("0.23")) {
		t.Fatalf("unexpected completed task: %+v err=%v", doneTask, err)
	}

	_, wallet, _, _ := billingSvc.GetUserSnapshot(ctx, userID)
	if !wallet.FrozenYuan.IsZero() || !wallet.AvailableYuan.Equal(decimal.RequireFromString("29.55")) {
		t.Fatalf("expected frozen=0 and available=29.55 after capture, got %+v", wallet)
	}
}
