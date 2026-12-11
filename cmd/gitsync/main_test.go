package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyaasuki/GitSync/internal/auth"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestInitialPassword(t *testing.T) {
	t.Setenv("GITSYNC_ADMIN_PASSWORD", "")
	t.Setenv("GITSYNC_ADMIN_PASSWORD_FILE", "")
	if pw, err := initialPassword(); pw != "" || err != nil {
		t.Errorf("unset: %q %v", pw, err)
	}

	t.Setenv("GITSYNC_ADMIN_PASSWORD", "short")
	if _, err := initialPassword(); err == nil || !strings.Contains(err.Error(), "8 位") {
		t.Errorf("too short: %v", err)
	}
	t.Setenv("GITSYNC_ADMIN_PASSWORD", " padded-pass ")
	if _, err := initialPassword(); err == nil {
		t.Error("leading/trailing spaces should be rejected")
	}
	t.Setenv("GITSYNC_ADMIN_PASSWORD", "from-env-123")
	if pw, _ := initialPassword(); pw != "from-env-123" {
		t.Errorf("env: %q", pw)
	}

	// 文件优先；末尾换行（含 Windows 的 CRLF）不算密码
	f := filepath.Join(t.TempDir(), "pw")
	os.WriteFile(f, []byte("from-file-456\r\n"), 0o600)
	t.Setenv("GITSYNC_ADMIN_PASSWORD_FILE", f)
	if pw, err := initialPassword(); pw != "from-file-456" || err != nil {
		t.Errorf("file: %q %v", pw, err)
	}
	t.Setenv("GITSYNC_ADMIN_PASSWORD_FILE", filepath.Join(t.TempDir(), "missing"))
	if _, err := initialPassword(); err == nil {
		t.Error("missing file should be an error")
	}
}

func TestBootstrapUsesPresetOnlyOnce(t *testing.T) {
	a, err := open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	ctx := context.Background()

	t.Setenv("GITSYNC_ADMIN_PASSWORD_FILE", "")
	t.Setenv("GITSYNC_ADMIN_PASSWORD", "first-pass-123")
	if err := bootstrapAdmin(ctx, a.store, quietLog()); err != nil {
		t.Fatal(err)
	}
	u, err := a.store.UserByUsername(ctx, "admin")
	if err != nil || !auth.CheckPassword(u.PasswordHash, "first-pass-123") {
		t.Fatalf("admin not created with preset password: %v", err)
	}

	// 已有管理员：换了环境变量也不改密码
	t.Setenv("GITSYNC_ADMIN_PASSWORD", "second-pass-456")
	if err := bootstrapAdmin(ctx, a.store, quietLog()); err != nil {
		t.Fatal(err)
	}
	u, _ = a.store.UserByUsername(ctx, "admin")
	if !auth.CheckPassword(u.PasswordHash, "first-pass-123") {
		t.Error("preset password must only apply on first start")
	}
}
