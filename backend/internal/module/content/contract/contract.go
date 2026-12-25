package contract

import "context"

type ModerationDecision struct {
	Allowed  bool   `json:"allowed"`
	Reason   string `json:"reason,omitempty"`
	RecordID string `json:"record_id,omitempty"`
}

type SafetyChecker interface {
	CheckTextSafety(ctx context.Context, userID, userPhone, text string) (*ModerationDecision, error)
}

type StatsReader interface {
	CountCommunityCanvases(ctx context.Context) (int64, error)
}
