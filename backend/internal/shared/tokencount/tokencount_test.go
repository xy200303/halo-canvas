package tokencount_test

import (
	"strings"
	"testing"

	"halo-canvas/internal/shared/tokencount"
)

func TestOfflineTiktokenCounts(t *testing.T) {
	if got := tokencount.Text(""); got != 0 {
		t.Fatalf("expected 0 for empty string, got %d", got)
	}
	en := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 20)
	enTokens := tokencount.Text(en)
	// 900 ASCII characters should be ~200 BPE tokens, far below raw character length
	if enTokens <= 50 || enTokens >= len(en)/2 {
		t.Fatalf("expected realistic BPE token count for English text (len=%d), got %d", len(en), enTokens)
	}
	zhTokens := tokencount.Text("哈喽画布支持无限画布多模态创作与单钱包两阶段精确结算。")
	if zhTokens <= 5 {
		t.Fatalf("expected positive BPE token count for Chinese text, got %d", zhTokens)
	}
	// Ensure special token literals never panic
	special := tokencount.Text("hello <|endoftext|> <|im_start|> world")
	if special <= 3 {
		t.Fatalf("expected literal special tokens to encode safely, got %d", special)
	}
	jsonTokens := tokencount.JSON(map[string]any{"scene": 1, "camera": "wide shot"})
	if jsonTokens <= 3 {
		t.Fatalf("expected positive JSON token count, got %d", jsonTokens)
	}
}
