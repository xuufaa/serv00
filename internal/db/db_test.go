package db

import (
	"path/filepath"
	"testing"
)

func TestMigrateCreatesPrivateGuestbookTables(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "guestbook.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"accounts", "threads", "ip_login_limits", "sessions"} {
		var count int
		if err := store.SQL.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("table %s missing", table)
		}
	}
}
