package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// 旧版本的数据库没有 release_syncs.destination，打开时要自动补上，已有记录保留
func TestMigrateAddsDestination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`
		CREATE TABLE release_syncs (mirror_id TEXT NOT NULL, tag TEXT NOT NULL, fingerprint TEXT NOT NULL, synced_at INTEGER NOT NULL, PRIMARY KEY (mirror_id, tag));
		INSERT INTO release_syncs VALUES ('m', 'v1', 'fp', 1);`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	for i := 0; i < 2; i++ { // 第二次打开时迁移不能重复执行
		d, err := Open(path)
		if err != nil {
			t.Fatalf("open #%d: %v", i, err)
		}
		var dest string
		if err := d.QueryRow(`SELECT destination FROM release_syncs WHERE tag = 'v1'`).Scan(&dest); err != nil || dest != "" {
			t.Errorf("destination = %q, %v", dest, err)
		}
		d.Close()
	}
}
