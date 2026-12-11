// Package db 打开 SQLite 数据库并应用表结构。
package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"net/url"
	"path/filepath"

	_ "modernc.org/sqlite" // 纯 Go 实现，Windows 上无需 C 编译器
)

//go:embed schema.sql
var schema string

func Open(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(NORMAL)")
	d, err := sql.Open("sqlite", "file:"+filepath.ToSlash(abs)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	// SQLite 同一时间只允许一个写者；单连接写入最省心，读多写少的场景足够
	d.SetMaxOpenConns(1)
	if _, err := d.Exec(schema); err != nil {
		d.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	if err := migrate(d); err != nil {
		d.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return d, nil
}

// migrate 给旧数据库补上后来新增的列（CREATE TABLE IF NOT EXISTS 不会改已有的表）
func migrate(d *sql.DB) error {
	cols := []struct{ table, column, def string }{
		{"release_syncs", "destination", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range cols {
		var n int
		if err := d.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, c.table, c.column).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := d.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.column + " " + c.def); err != nil {
				return err
			}
		}
	}
	return nil
}
