package crypto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEntitlementGoldenRoundTrip(t *testing.T) {
	goldenPath := filepath.Clean("../../../../contracts/golden/entitlement-claims.golden.json")
	raw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden entitlement fixture: %v", err)
	}
	var claims EntitlementClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatalf("unmarshal golden entitlement fixture: %v", err)
	}
	if claims.PlanCode != "lifetime" || claims.SubscriptionExpiresAt != nil {
		t.Fatalf("expected lifetime plan with null subscription_expires_at, got %+v", claims)
	}

	signer, err := NewEntitlementSignerFromHexSeed("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	token, err := signer.SignEntitlement(claims)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	now := time.Unix(claims.IssuedAt+60, 0)
	verified, err := signer.VerifyEntitlement(token, claims.DeviceFingerprint, now)
	if err != nil {
		t.Fatalf("verify valid token: %v", err)
	}
	if verified.Entitlements.ModelDiscountRate != "0.85" || verified.Entitlements.MaxDevices != 3 {
		t.Fatalf("unexpected entitlements: %+v", verified.Entitlements)
	}

	if _, err := signer.VerifyEntitlement(token, "wrong_device_fp", now); err != ErrDeviceMismatched {
		t.Fatalf("expected ErrDeviceMismatched, got %v", err)
	}
}

func TestAESVaultRoundTrip(t *testing.T) {
	vault, err := NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	cipherText, err := vault.Encrypt("sk-live-seedance-master-secret")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if cipherText == "sk-live-seedance-master-secret" {
		t.Fatalf("ciphertext must not equal plaintext")
	}
	plain, err := vault.Decrypt(cipherText)
	if err != nil || plain != "sk-live-seedance-master-secret" {
		t.Fatalf("decrypt mismatch: %q, err=%v", plain, err)
	}
}
