package database

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedGooseMigrationsIntegrity(t *testing.T) {
	entries, err := fs.ReadDir(EmbeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("read embedded migrations dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatalf("at least one goose migration file is required")
	}

	seenVersions := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "_", 2)
		if len(parts) < 2 {
			t.Errorf("invalid migration filename %q: expected NNNNN_name.sql", entry.Name())
			continue
		}
		if prev, exists := seenVersions[parts[0]]; exists {
			t.Errorf("duplicate migration version %s: %s vs %s", parts[0], prev, entry.Name())
		}
		seenVersions[parts[0]] = entry.Name()

		raw, err := EmbeddedMigrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			t.Fatalf("read migration %s: %v", entry.Name(), err)
		}
		sqlText := string(raw)
		if !strings.Contains(sqlText, "-- +goose Up") || !strings.Contains(sqlText, "-- +goose Down") {
			t.Errorf("migration %s must include both '-- +goose Up' and '-- +goose Down'", entry.Name())
		}
		if entry.Name() == "00001_init.sql" {
			requiredInvariants := []string{
				"phone            VARCHAR(32) PRIMARY KEY",
				"phone         VARCHAR(32) PRIMARY KEY",
				"storage IN ('local', 'cos', 'oss')",
				"chk_subscriptions_grant_cycles CHECK (granted_cycles <= max_grant_cycles)",
				"idx_subscriptions_single_active",
				"idx_orders_single_pending",
				"grant_cycles_limit        INTEGER NOT NULL",
				"max_grant_cycles      INTEGER NOT NULL",
				"duration_unit IN ('hour', 'day', 'lifetime')",
			}
			for _, inv := range requiredInvariants {
				if !strings.Contains(sqlText, inv) {
					t.Errorf("00001_init.sql missing commercial invariant %q", inv)
				}
			}
		}
	}
}
