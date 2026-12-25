package uuidv7_test

import (
	"testing"

	"github.com/google/uuid"
	"halo-canvas/internal/shared/uuidv7"
)

func TestNewRFC9562UUIDv7(t *testing.T) {
	id1 := uuidv7.New()
	id2 := uuidv7.New()
	if !uuidv7.IsValid(id1) || !uuidv7.IsValid(id2) {
		t.Fatalf("expected valid canonical UUIDv7, got %q and %q", id1, id2)
	}
	if id1 == id2 {
		t.Fatalf("expected unique UUIDv7 values, got duplicate %q", id1)
	}
	parsed := uuid.MustParse(id1)
	if parsed.Version() != 7 {
		t.Fatalf("expected UUID version 7, got %d", parsed.Version())
	}
	if compact := uuidv7.Compact(); len(compact) != 32 {
		t.Fatalf("expected 32-char compact hex UUIDv7, got %q", compact)
	}
	if uuidv7.IsValid("chat_123") || uuidv7.IsValid("00000000-0000-0000-0000-000000000000") {
		t.Fatal("expected prefixed or nil UUID to be rejected")
	}
}
