package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nyaasuki/GitSync/internal/db"
	"github.com/nyaasuki/GitSync/internal/secret"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	box, err := secret.LoadOrCreate(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	return New(d, box)
}

func TestMirrorCRUD(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	m := &Mirror{Source: "a/b", Target: "mirrors/b", Schedule: "6h", Enabled: true, SyncTags: true}
	if err := s.CreateMirror(ctx, m); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateMirror(ctx, &Mirror{Source: "a/b", Target: "x", Schedule: "1h"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate source: err = %v, want ErrConflict", err)
	}
	msg := "boom"
	if err := s.RecordSyncOutcome(ctx, m.ID, SyncOutcome{Status: "failed", At: 1, DurationMs: 2, Error: &msg, Branches: 3}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetMirror(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastStatus != "failed" || got.LastError == nil || *got.LastError != "boom" || got.Branches != 3 {
		t.Errorf("outcome not recorded: %+v", got)
	}
	if err := s.DeleteMirror(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetMirror(ctx, m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete err = %v", err)
	}
}

func TestTokensEncryptedAtRest(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if err := s.SetToken(ctx, "gitlab_token", "glpat-abc123"); err != nil {
		t.Fatal(err)
	}
	var raw string
	s.db.QueryRow(`SELECT value FROM settings WHERE key = 'gitlab_token'`).Scan(&raw)
	if raw == "" || strings.Contains(raw, "glpat") {
		t.Errorf("token stored in plaintext: %q", raw)
	}
	tok, err := s.GetToken(ctx, "gitlab_token")
	if err != nil || tok != "glpat-abc123" {
		t.Errorf("GetToken = %q, %v", tok, err)
	}
}

func TestSessionExpiry(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	s.CreateUser(ctx, "admin", "管理员", "hash")
	u, _ := s.UserByUsername(ctx, "admin")
	s.CreateSession(ctx, "live", u.ID, NowMs()+60_000)
	s.CreateSession(ctx, "dead", u.ID, NowMs()-1)
	if _, _, err := s.SessionUser(ctx, "live"); err != nil {
		t.Errorf("live session: %v", err)
	}
	if _, _, err := s.SessionUser(ctx, "dead"); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session should be rejected, err = %v", err)
	}
	// 改密码会注销所有会话
	s.SetPassword(ctx, "admin", "new")
	if _, _, err := s.SessionUser(ctx, "live"); !errors.Is(err, ErrNotFound) {
		t.Errorf("session survived password reset")
	}
}

func TestHourlyStats(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	now := time.Date(2026, 10, 30, 14, 25, 0, 0, time.Local)
	add := func(at time.Time, result string) {
		s.InsertRun(ctx, &Run{MirrorID: "m", Source: "a/b", StartedAt: at.UnixMilli(), Result: result, Trigger: "manual"})
	}
	add(now.Add(-5*time.Minute), "success")
	add(now.Add(-10*time.Minute), "failed")
	add(now.Add(-2*time.Hour), "success")
	add(now.Add(-30*time.Hour), "success") // 超出窗口
	b, err := s.HourlyStats(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 24 || b[23].Hour != 14 || b[0].Hour != 15 {
		t.Fatalf("bucket hours wrong: first=%d last=%d len=%d", b[0].Hour, b[23].Hour, len(b))
	}
	if b[23].Success != 1 || b[23].Failed != 1 || b[21].Success != 1 {
		t.Errorf("counts wrong: last=%+v two-hours-ago=%+v", b[23], b[21])
	}
	total := 0
	for _, x := range b {
		total += x.Success + x.Failed
	}
	if total != 3 {
		t.Errorf("total = %d, want 3", total)
	}
}

func TestReleaseState(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	m := &Mirror{Source: "a/b", Target: "mirrors/b", Schedule: "6h", Enabled: true, SyncTags: true}
	if err := s.CreateMirror(ctx, m); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveReleaseState(ctx, m.ID, "v1", ReleaseRecord{Fingerprint: "fp1", Destination: "https://old/mirrors/b"}); err != nil {
		t.Fatal(err)
	}
	// 同一标签再次保存：指纹和地址都要更新
	if err := s.SaveReleaseState(ctx, m.ID, "v1", ReleaseRecord{Fingerprint: "fp2", Destination: "https://new/mirrors/b"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ReleaseState(ctx, m.ID)
	if err != nil || len(got) != 1 || got["v1"] != (ReleaseRecord{Fingerprint: "fp2", Destination: "https://new/mirrors/b"}) {
		t.Fatalf("state = %+v, %v", got, err)
	}
	if err := s.DeleteReleaseState(ctx, m.ID, "v1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ReleaseState(ctx, m.ID); len(got) != 0 {
		t.Errorf("after delete: %+v", got)
	}
}
