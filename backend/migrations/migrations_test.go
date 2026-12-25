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
}
