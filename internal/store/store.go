// Package store 封装所有 SQLite 读写。时间统一用 Unix 毫秒。
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/nyaasuki/GitSync/internal/secret"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("conflict")

type Store struct {
	db  *sql.DB
	box *secret.Box
}

func New(db *sql.DB, box *secret.Box) *Store { return &Store{db: db, box: box} }

func NowMs() int64 { return time.Now().UnixMilli() }

func NewID(prefix string) string {
	b := make([]byte, 8)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// ---------- 用户与会话 ----------

type User struct {
	ID           int64  `json:"-"`
	Username     string `json:"username"`
	DisplayName  string `json:"displayName"`
	PasswordHash string `json:"-"`
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(ctx context.Context, username, displayName, hash string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (username, display_name, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		username, displayName, hash, NowMs())
	return err
}

func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	u := &User{}
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, display_name, password_hash FROM users WHERE username = ?`, username,
	).Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// SetPassword 修改密码并注销该用户的全部会话
func (s *Store) SetPassword(ctx context.Context, username, hash string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE username = ?`, hash, username)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE username = ?)`, username)
	return err
}

func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		tokenHash, userID, expiresAt, NowMs())
	return err
}

func (s *Store) SessionUser(ctx context.Context, tokenHash string) (*User, int64, error) {
	u := &User{}
	var exp int64
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.display_name, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, NowMs(),
	).Scan(&u.ID, &u.Username, &u.DisplayName, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, ErrNotFound
	}
	return u, exp, err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (s *Store) PurgeExpiredSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, NowMs())
	return err
}

// ---------- 镜像 ----------

type Mirror struct {
	ID             string  `json:"id"`
	Source         string  `json:"source"`
	Target         string  `json:"target"`
	Description    string  `json:"description"`
	Language       string  `json:"language"`
	Schedule       string  `json:"schedule"`
	Enabled        bool    `json:"enabled"`
	SyncTags       bool    `json:"syncTags"`
	SyncLFS        bool    `json:"syncLfs"`
	SyncReleases   bool    `json:"syncReleases"`
	LastStatus     string  `json:"lastStatus"`
	LastSyncAt     *int64  `json:"lastSyncAt"`
	LastDurationMs *int64  `json:"lastDurationMs"`
	LastError      *string `json:"lastError"`
	NextRunAt      *int64  `json:"nextRunAt"`
	SizeKB         int64   `json:"-"`
	Branches       int     `json:"branches"`
	Tags           int     `json:"tags"`
}

const mirrorCols = `id, source, target, description, language, schedule, enabled, sync_tags, sync_lfs, sync_releases,
	last_status, last_sync_at, last_duration_ms, last_error, next_run_at, size_kb, branches, tags`

func scanMirror(sc interface{ Scan(...any) error }) (*Mirror, error) {
	m := &Mirror{}
	err := sc.Scan(&m.ID, &m.Source, &m.Target, &m.Description, &m.Language, &m.Schedule, &m.Enabled,
		&m.SyncTags, &m.SyncLFS, &m.SyncReleases, &m.LastStatus, &m.LastSyncAt, &m.LastDurationMs,
		&m.LastError, &m.NextRunAt, &m.SizeKB, &m.Branches, &m.Tags)
	return m, err
}

func (s *Store) ListMirrors(ctx context.Context) ([]*Mirror, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+mirrorCols+` FROM mirrors ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Mirror{}
	for rows.Next() {
		m, err := scanMirror(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GetMirror(ctx context.Context, id string) (*Mirror, error) {
	m, err := scanMirror(s.db.QueryRowContext(ctx, `SELECT `+mirrorCols+` FROM mirrors WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

func (s *Store) CreateMirror(ctx context.Context, m *Mirror) error {
	m.ID = NewID("m_")
	m.LastStatus = "idle"
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO mirrors (id, source, target, description, language, schedule, enabled, sync_tags, sync_lfs, sync_releases, next_run_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Source, m.Target, m.Description, m.Language, m.Schedule, m.Enabled, m.SyncTags, m.SyncLFS, m.SyncReleases, m.NextRunAt, NowMs())
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrConflict
	}
	return err
}

// UpdateMirrorConfig 保存用户可编辑的字段
func (s *Store) UpdateMirrorConfig(ctx context.Context, m *Mirror) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE mirrors SET target = ?, schedule = ?, enabled = ?, sync_tags = ?, sync_lfs = ?, sync_releases = ?, next_run_at = ?
		WHERE id = ?`,
		m.Target, m.Schedule, m.Enabled, m.SyncTags, m.SyncLFS, m.SyncReleases, m.NextRunAt, m.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteMirror(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM mirrors WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type SyncOutcome struct {
	Status     string // success | failed
	At         int64
	DurationMs int64
	Error      *string
	NextRunAt  *int64
	SizeKB     int64
	Branches   int
	Tags       int
	// 来自 GitHub API 的元数据，为空时不覆盖
	Description string
	Language    string
}

func (s *Store) RecordSyncOutcome(ctx context.Context, id string, o SyncOutcome) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE mirrors SET last_status = ?, last_sync_at = ?, last_duration_ms = ?, last_error = ?, next_run_at = ?,
			size_kb = CASE WHEN ? > 0 THEN ? ELSE size_kb END,
			branches = ?, tags = ?,
			description = CASE WHEN ? <> '' THEN ? ELSE description END,
			language = CASE WHEN ? <> '' THEN ? ELSE language END
		WHERE id = ?`,
		o.Status, o.At, o.DurationMs, o.Error, o.NextRunAt, o.SizeKB, o.SizeKB, o.Branches, o.Tags,
		o.Description, o.Description, o.Language, o.Language, id)
	return err
}

func (s *Store) SetNextRun(ctx context.Context, id string, next *int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE mirrors SET next_run_at = ? WHERE id = ?`, next, id)
	return err
}

// DueMirrors 返回已到期、需要定时同步的镜像 ID
func (s *Store) DueMirrors(ctx context.Context, now int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM mirrors WHERE enabled = 1 AND next_run_at IS NOT NULL AND next_run_at <= ?`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ---------- 运行记录 ----------

type Run struct {
	ID            string   `json:"id"`
	MirrorID      string   `json:"mirrorId"`
	Source        string   `json:"source"`
	StartedAt     int64    `json:"startedAt"`
	DurationMs    int64    `json:"durationMs"`
	Result        string   `json:"result"`
	Trigger       string   `json:"trigger"`
	RefsUpdated   int      `json:"refsUpdated"`
	TransferredMB float64  `json:"transferredMB"`
	Log           []string `json:"log"`
}

func (s *Store) InsertRun(ctx context.Context, r *Run) error {
	r.ID = NewID("r_")
	logJSON, _ := json.Marshal(r.Log)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO runs (id, mirror_id, source, started_at, duration_ms, result, trigger, refs_updated, transferred_mb, log)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.MirrorID, r.Source, r.StartedAt, r.DurationMs, r.Result, r.Trigger, r.RefsUpdated, r.TransferredMB, string(logJSON))
	return err
}

func (s *Store) ListRuns(ctx context.Context, limit int) ([]*Run, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, mirror_id, source, started_at, duration_ms, result, trigger, refs_updated, transferred_mb, log
		FROM runs ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		r := &Run{}
		var logJSON string
		if err := rows.Scan(&r.ID, &r.MirrorID, &r.Source, &r.StartedAt, &r.DurationMs, &r.Result, &r.Trigger,
			&r.RefsUpdated, &r.TransferredMB, &logJSON); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(logJSON), &r.Log)
		out = append(out, r)
	}
	return out, rows.Err()
}

// PruneRuns 只保留最近 keep 条记录，防止数据库无限增长
func (s *Store) PruneRuns(ctx context.Context, keep int) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM runs WHERE id NOT IN (SELECT id FROM runs ORDER BY started_at DESC LIMIT ?)`, keep)
	return err
}

type HourBucket struct {
	Hour    int `json:"hour"`
	Success int `json:"success"`
	Failed  int `json:"failed"`
}

// HourlyStats 返回截至 now 的 24 个整点桶（本地时区），最后一个是当前小时
func (s *Store) HourlyStats(ctx context.Context, now time.Time) ([]HourBucket, error) {
	// 按本地时间取整点（time.Truncate 按 UTC 取整，在 +05:30 这类时区会错位）
	cur := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, now.Location())
	start := cur.Add(-23 * time.Hour)
	buckets := make([]HourBucket, 24)
	for i := range buckets {
		buckets[i].Hour = start.Add(time.Duration(i) * time.Hour).In(now.Location()).Hour()
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT started_at + duration_ms, result FROM runs WHERE started_at + duration_ms >= ?`, start.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var at int64
		var result string
		if err := rows.Scan(&at, &result); err != nil {
			return nil, err
		}
		i := int(time.UnixMilli(at).Sub(start) / time.Hour)
		if i < 0 || i > 23 {
			continue
		}
		if result == "success" {
			buckets[i].Success++
		} else {
			buckets[i].Failed++
		}
	}
	return buckets, rows.Err()
}

// ---------- 配置 ----------

type Settings struct {
	GitlabURL            string `json:"gitlabUrl"`
	DefaultGroup         string `json:"defaultGroup"`
	Concurrency          int    `json:"concurrency"`
	DefaultSchedule      string `json:"defaultSchedule"`
	NotifyOnFailure      bool   `json:"notifyOnFailure"`
	AutoCreateProject    bool   `json:"autoCreateProject"`
	ProtectDefaultBranch bool   `json:"protectDefaultBranch"`
}

var DefaultSettings = Settings{
	DefaultGroup:      "mirrors",
	Concurrency:       3,
	DefaultSchedule:   "6h",
	NotifyOnFailure:   true,
	AutoCreateProject: true,
}

func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	st := DefaultSettings
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'app'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	err = json.Unmarshal([]byte(raw), &st)
	return st, err
}

func (s *Store) SaveSettings(ctx context.Context, st Settings) error {
	raw, _ := json.Marshal(st)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES ('app', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(raw))
	return err
}

// 令牌单独存、加密存；key 为 gitlab_token / github_token

func (s *Store) GetToken(ctx context.Context, key string) (string, error) {
	var enc string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&enc)
	if errors.Is(err, sql.ErrNoRows) || enc == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.box.Decrypt(enc)
}

func (s *Store) SetToken(ctx context.Context, key, token string) error {
	enc := ""
	if token != "" {
		var err error
		if enc, err = s.box.Encrypt(token); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, enc)
	return err
}

// ---------- Releases 同步状态 ----------

// ReleaseRecord 是 GitSync 创建过的一个 Release
type ReleaseRecord struct {
	Fingerprint string
	// Destination 是创建时的 GitLab 地址 + 项目路径，为空表示旧版本留下的记录
	Destination string
}

// ReleaseState 返回该镜像由 GitSync 创建过的 Release：tag → 记录
func (s *Store) ReleaseState(ctx context.Context, mirrorID string) (map[string]ReleaseRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tag, fingerprint, destination FROM release_syncs WHERE mirror_id = ?`, mirrorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ReleaseRecord{}
	for rows.Next() {
		var tag string
		var r ReleaseRecord
		if err := rows.Scan(&tag, &r.Fingerprint, &r.Destination); err != nil {
			return nil, err
		}
		out[tag] = r
	}
	return out, rows.Err()
}

func (s *Store) SaveReleaseState(ctx context.Context, mirrorID, tag string, r ReleaseRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO release_syncs (mirror_id, tag, fingerprint, destination, synced_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(mirror_id, tag) DO UPDATE SET fingerprint = excluded.fingerprint, destination = excluded.destination, synced_at = excluded.synced_at`,
		mirrorID, tag, r.Fingerprint, r.Destination, NowMs())
	return err
}

func (s *Store) DeleteReleaseState(ctx context.Context, mirrorID, tag string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM release_syncs WHERE mirror_id = ? AND tag = ?`, mirrorID, tag)
	return err
}
