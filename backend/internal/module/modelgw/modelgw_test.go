package modelgw

import (
	"context"
	"testing"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
)

func TestModelTierGatingAndDecimalDiscountPricing(t *testing.T) {
	vault, _ := crypto.NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	svc := NewService(vault, "http://127.0.0.1:9000/halocanvas")
	ctx := context.Background()

	// 1. Free user (tier=0) can use Seedance 1.5 Lite 720p/5s, NOT 1080p/5s (spec lock min_tier=20) and NOT Seedance 2.0 Pro!
	estFree, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "seedance-1.5-lite", MediaType: "video", Resolution: "720p", DurationSec: 5,
	}, 0, "free", "1.00")
	if err != nil || estFree.FinalCredits != 20 {
		t.Fatalf("expected 20 credits for free user 720p/5s, got %+v err=%v", estFree, err)
	}

	if _, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "seedance-1.5-lite", MediaType: "video", Resolution: "1080p", DurationSec: 5,
	}, 0, "free", "1.00"); err == nil {
		t.Fatalf("expected MODEL_TIER_REQUIRED on 1080p spec for free user")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeModelTierRequired {
		t.Fatalf("expected CodeModelTierRequired, got %v", err)
	}

	// 2. Lifetime/Studio user (tier=99, discount="0.85") unlocks Seedance 2.0 Pro 1080p/10s (140 * 0.85 = 119 credits)
	estVIP, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "seedance-2.0-pro", MediaType: "video", Resolution: "1080p", DurationSec: 10,
	}, 99, "lifetime", "0.85")
	if err != nil || estVIP.FinalCredits != 119 {
		t.Fatalf("expected 119 discounted credits for VIP user, got %+v err=%v", estVIP, err)
	}
}
