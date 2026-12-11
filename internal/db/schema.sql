-- 所有时间字段都是 Unix 毫秒
CREATE TABLE IF NOT EXISTS users (
  id            INTEGER PRIMARY KEY,
  username      TEXT    NOT NULL UNIQUE,
  display_name  TEXT    NOT NULL,
  password_hash TEXT    NOT NULL,
  created_at    INTEGER NOT NULL
);

-- 只存令牌的 sha256，数据库泄漏也无法直接冒用会话
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT    PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL,
  created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS mirrors (
  id               TEXT    PRIMARY KEY,
  source           TEXT    NOT NULL UNIQUE, -- GitHub owner/repo
  target           TEXT    NOT NULL,        -- GitLab group/.../repo
  description      TEXT    NOT NULL DEFAULT '',
  language         TEXT    NOT NULL DEFAULT '',
  schedule         TEXT    NOT NULL,        -- 1h | 6h | daily@HH:MM | manual
  enabled          INTEGER NOT NULL DEFAULT 1,
  sync_tags        INTEGER NOT NULL DEFAULT 1,
  sync_lfs         INTEGER NOT NULL DEFAULT 0,
  sync_releases    INTEGER NOT NULL DEFAULT 0,
  last_status      TEXT    NOT NULL DEFAULT 'idle', -- idle | success | failed
  last_sync_at     INTEGER,
  last_duration_ms INTEGER,
  last_error       TEXT,
  next_run_at      INTEGER,
  size_kb          INTEGER NOT NULL DEFAULT 0,
  branches         INTEGER NOT NULL DEFAULT 0,
  tags             INTEGER NOT NULL DEFAULT 0,
  created_at       INTEGER NOT NULL
);

-- 不对 mirrors 做外键：镜像删除后运行记录仍保留，source 冗余存一份用于展示
CREATE TABLE IF NOT EXISTS runs (
  id             TEXT    PRIMARY KEY,
  mirror_id      TEXT    NOT NULL,
  source         TEXT    NOT NULL,
  started_at     INTEGER NOT NULL,
  duration_ms    INTEGER NOT NULL,
  result         TEXT    NOT NULL, -- success | failed
  trigger        TEXT    NOT NULL, -- schedule | manual | webhook
  refs_updated   INTEGER NOT NULL DEFAULT 0,
  transferred_mb REAL    NOT NULL DEFAULT 0,
  log            TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS runs_started_at ON runs(started_at DESC);
CREATE INDEX IF NOT EXISTS runs_mirror ON runs(mirror_id, started_at DESC);

-- 键值配置；令牌类的值经 AES-GCM 加密后存储
CREATE TABLE IF NOT EXISTS settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- GitSync 在 GitLab 上创建过的 Release：只更新/删除自己建的，不碰用户在 GitLab 上手动建的
-- fingerprint 是同步内容的哈希，没变化就不调用 GitLab
-- destination 是创建时的 GitLab 地址 + 项目路径；改了地址后旧记录不再算数（旧版本升级上来的记录为空）
CREATE TABLE IF NOT EXISTS release_syncs (
  mirror_id   TEXT    NOT NULL REFERENCES mirrors(id) ON DELETE CASCADE,
  tag         TEXT    NOT NULL,
  fingerprint TEXT    NOT NULL,
  synced_at   INTEGER NOT NULL,
  destination TEXT    NOT NULL DEFAULT '',
  PRIMARY KEY (mirror_id, tag)
);
