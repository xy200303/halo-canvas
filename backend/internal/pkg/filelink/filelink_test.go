package filelink

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHourAlignedHMACSignedFileLinks(t *testing.T) {
	signer := NewSigner("unit-test-master-secret", 2*time.Hour)
	t0 := time.Date(2026, 12, 8, 10, 15, 0, 0, time.UTC)
	t1 := time.Date(2026, 12, 8, 10, 45, 0, 0, time.UTC)

	u0 := signer.SignedAt("file_001", t0)
	u1 := signer.SignedAt("file_001", t1)
	if u0 != u1 {
		t.Fatalf("expected hour-aligned URLs within same hour window to match: %s vs %s", u0, u1)
	}
	if strings.Contains(u0, "Bearer") {
		t.Fatalf("JWT must never appear in signed file URLs")
	}

	parsed, err := url.Parse(u0)
	if err != nil {
		t.Fatalf("parse signed url: %v", err)
	}
	exp := parsed.Query().Get(ParamExp)
	sig := parsed.Query().Get(ParamSig)

	if !signer.VerifyAt(ScopeFilePreview, "file_001", exp, sig, t1) {
		t.Fatalf("expected valid signature to verify before deadline")
	}
	if signer.VerifyAt(ScopeFilePreview, "file_002", exp, sig, t1) {
		t.Fatalf("expected cross-file signature replay to be rejected")
	}
	if signer.VerifyAt("other-scope", "file_001", exp, sig, t1) {
		t.Fatalf("expected cross-scope signature replay to be rejected")
	}
	if signer.VerifyAt(ScopeFilePreview, "file_001", exp, sig, t0.Add(5*time.Hour)) {
		t.Fatalf("expected expired signature to be rejected")
	}
}
