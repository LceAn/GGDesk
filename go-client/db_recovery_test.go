package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func recoveryFixture(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	if err := os.Mkdir("data", 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "data", "user_data.db")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	t.Cleanup(func() {
		if db := app.currentDB(); db != nil {
			db.Close()
		}
	})
	if err := app.ensureDB(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.db.Exec("INSERT INTO shortcuts(name) VALUES ('kept')"); err != nil {
		t.Fatal(err)
	}
	return app, path
}

func TestDBRecoveryRetryAfterTruncation(t *testing.T) {
	app, path := recoveryFixture(t)
	if err := app.db.Close(); err != nil {
		t.Fatal(err)
	}
	app.db = nil
	valid, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 4096); err != nil {
		t.Fatal(err)
	}
	if err := app.ensureDB(); err == nil {
		t.Fatal("truncated database accepted")
	}
	if app.currentDB() != nil {
		t.Fatal("failed startup retained a broken connection")
	}
	if err := os.WriteFile(path, valid, 0600); err != nil {
		t.Fatal(err)
	}
	if overview, err := app.GetOverview(); err != nil || overview.Total != 1 {
		t.Fatalf("retry: total=%d err=%v", overview.Total, err)
	}
}

func TestDBRecoveryRejectsBadBackup(t *testing.T) {
	app, path := recoveryFixture(t)
	original := app.currentDB()
	bad := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(bad, []byte("broken backup"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.RestoreBackup(bad); err == nil || app.currentDB() != original {
		t.Fatal("bad backup was not rejected before closing the live database")
	}
	if err := app.RestoreBackup(path); err == nil {
		t.Fatal("live database accepted as its own backup")
	}
	unrelated := filepath.Join(t.TempDir(), "empty.db")
	if err := os.WriteFile(unrelated, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.RestoreBackup(unrelated); err == nil {
		t.Fatal("unrelated database accepted")
	}
	other, err := sql.Open("sqlite", unrelated)
	if err != nil {
		t.Fatal(err)
	}
	_, err = other.Exec("CREATE TABLE not_shortcuts (id INTEGER)")
	other.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := app.RestoreBackup(unrelated); err == nil {
		t.Fatal("valid SQLite file without shortcut tables accepted")
	}
	if overview, err := app.GetOverview(); err != nil || overview.Total != 1 {
		t.Fatalf("original data changed: total=%d err=%v", overview.Total, err)
	}
}

func TestDBRecoveryBackupRoundTrip(t *testing.T) {
	app, _ := recoveryFixture(t)
	for _, backup := range []func() (BackupReport, error){app.BackupDatabase, app.AutoBackupDatabase} {
		saved, err := backup()
		if err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", saved.Path)
		if err != nil {
			t.Fatal(err)
		}
		var name string
		err = db.QueryRow("SELECT name FROM shortcuts").Scan(&name)
		db.Close()
		if err != nil || name != "kept" {
			t.Fatalf("snapshot missing committed entry: %q %v", name, err)
		}
		if _, err := app.db.Exec("DELETE FROM shortcuts"); err != nil {
			t.Fatal(err)
		}
		if err := app.RestoreBackup(saved.Path); err != nil {
			t.Fatal(err)
		}
		if overview, err := app.GetOverview(); err != nil || overview.Total != 1 {
			t.Fatalf("restore: total=%d err=%v", overview.Total, err)
		}
	}
}
