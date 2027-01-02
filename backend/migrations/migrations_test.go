package migrations_test

import (
	"io/fs"
	"strings"
	"testing"

	"halo-canvas/migrations"
)

func TestBaselineGooseMigrationEmbedded(t *testing.T) {
	raw, err := fs.ReadFile(migrations.FS, "00001_baseline.sql")
	if err != nil {
		t.Fatalf("read embedded 00001_baseline.sql: %v", err)
	}
	sqlText := string(raw)
	for _, required := range []string{
		"-- +goose Up",
		"-- +goose Down",
		"CREATE TABLE wallet_accounts",
		"CREATE TABLE wallet_ledger",
		"CREATE TABLE billing_holds",
		"CREATE TABLE hold_events",
		"CREATE TABLE settlement_queue",
		"CREATE TABLE model_catalog",
		"CREATE TABLE model_calls",
		"chk_wallet_accounts_invariant",
		"chk_wallet_ledger_chain",
		"chk_subscriptions_grant_cycles",
	} {
		if !strings.Contains(sqlText, required) {
			t.Errorf("00001_baseline.sql missing required DDL clause %q", required)
		}
	}

	raw0003, err := fs.ReadFile(migrations.FS, "00003_audit_hardening.sql")
	if err != nil {
		t.Fatalf("read embedded 00003_audit_hardening.sql: %v", err)
	}
	sql0003 := string(raw0003)
	for _, required := range []string{
		"-- +goose Up",
		"-- +goose Down",
		"ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version",
		"ALTER TABLE app_releases ADD COLUMN IF NOT EXISTS channel",
		"ALTER TABLE app_releases ADD COLUMN IF NOT EXISTS sha256",
		"ALTER TABLE app_releases ADD COLUMN IF NOT EXISTS is_active",
		"ALTER TABLE invoice_requests ADD COLUMN IF NOT EXISTS invoice_no",
		"ALTER TABLE invoice_requests ADD COLUMN IF NOT EXISTS remark",
		"ALTER TABLE announcements ADD COLUMN IF NOT EXISTS level",
		"ALTER TABLE announcements ADD COLUMN IF NOT EXISTS target_client",
		"ALTER TABLE moderation_records ADD COLUMN IF NOT EXISTS reviewer_id",
		"ALTER TABLE moderation_records ADD COLUMN IF NOT EXISTS review_note",
		"ALTER TABLE moderation_records ADD COLUMN IF NOT EXISTS reviewed_at",
	} {
		if !strings.Contains(sql0003, required) {
			t.Errorf("00003_audit_hardening.sql missing required DDL clause %q", required)
		}
	}
}
