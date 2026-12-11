# GitSync 后端设计

单租户服务：一个实例、一个管理员账号，把 GitHub 仓库定时镜像到自建 GitLab。
Go 1.26 + SQLite（`modernc.org/sqlite`，纯 Go，无需 C 编译器）+ 系统里的 `git` / `git-lfs`。

## 运行

```bash
# 开发：后端 8686，前端由 Vite 提供并把 /api 代理过来
go run ./cmd/gitsync serve
pnpm dev

# 发布：前端打进二进制，单文件部署
pnpm build
go build -tags embedui -ldflags "-X main.version=v0.1.0" -o gitsync ./cmd/gitsync
./gitsync serve -addr :8686 -data /var/lib/gitsync

# 忘记密码（随机生成新密码并注销所有会话）
./gitsync admin reset-password -data /var/lib/gitsync
```

首次启动且库里没有用户时，自动创建 `admin`：设置了 `GITSYNC_ADMIN_PASSWORD(_FILE)` 就用它，否则随机生成并**只在启动日志里打印一次**。

| 环境变量 | 默认 | 说明 |
|---|---|---|
| `GITSYNC_ADDR` | `:8686` | 监听地址 |
| `GITSYNC_DATA_DIR` | `./data` | 数据库、密钥、仓库缓存 |
| `GITSYNC_WEB_DIR` | 空 | 从磁盘目录提供前端（优先于内嵌） |
| `GITSYNC_TRUST_PROXY` | 空 | 设为 `1` 时信任 `X-Forwarded-For/Proto`（反向代理后面才开） |
| `GITSYNC_GITHUB_URL` | `https://github.com` | 源仓库地址前缀（测试时可指向本地目录） |
| `GITSYNC_GITHUB_API` | `https://api.github.com` | 读取仓库简介/语言 |
| `GITSYNC_ADMIN_PASSWORD` | 空 | 管理员初始密码（至少 8 位），只在库里还没有用户时生效；空则随机生成并打印一次 |
| `GITSYNC_ADMIN_PASSWORD_FILE` | 空 | 从文件读取初始密码（适合 Docker secrets），优先于上一项 |

数据目录：

```
data/
  gitsync.db        SQLite（WAL 模式）
  secret.key        32 字节 AES 密钥，用于加密存储的令牌 —— 和数据库一起备份，丢了令牌就要重填
  repos/<id>.git    每个镜像的本地 bare 缓存，增量拉取用；删掉只会让下次同步变成全量
```

## 代码结构

```
cmd/gitsync/        入口：serve / admin reset-password / version，首次启动建管理员
internal/syncer/    一次同步：fetch → push → (LFS)，解析进度，令牌注入与脱敏
internal/engine/    任务队列、并发上限、实时状态、定时触发、落库运行结果
internal/api/       HTTP 接口、会话鉴权、CSRF、SSE、静态文件
internal/store/     SQLite 读写        internal/db/  建表（schema.sql）
internal/auth/      bcrypt、会话令牌、登录失败锁定
internal/schedule/  频率代码 → 下次运行时间
internal/gitlab/    GitLab API：版本、确保项目存在
internal/github/    GitHub API：仓库元数据
internal/secret/    AES-GCM
web_embed.go        -tags embedui 时内嵌 dist/
```

## 同步流程

1. 若开启「自动创建 GitLab 项目」且已配置令牌：`GET /projects/:path`，不存在则在**已有分组**下建私有项目（分组不自动创建，防止拼错路径时到处建组）。
2. 缓存仓库 `git init --bare`，每次重写 `origin`（GitHub）和 `gitlab` 两个远端地址。
3. `git fetch --prune --force origin +refs/heads/*:refs/heads/* [+refs/tags/*:refs/tags/*]`
   不用 `clone --mirror`：它会带上 GitHub 的 `refs/pull/*`，推到 GitLab 会被拒或无谓膨胀。
4. `git push --porcelain --prune --force gitlab <同样的 refspec>`，从 porcelain 输出统计变更的引用数。
   `--prune` 意味着 GitHub 上删掉的分支/标签，GitLab 上也会删掉（这是镜像语义）。
5. 开启 LFS 时：`git lfs fetch --all origin` → `git lfs push --all gitlab`。
6. 进度来自 git stderr（`Receiving objects: NN%` / `Writing objects: NN%`），映射为 fetch 0–45%、push 45–90/100%、lfs 90–100%，节流 250ms 经 SSE 推送。

**凭据**：令牌不出现在命令行参数里（`ps` 可见）。通过 `GIT_CONFIG_COUNT` 环境变量注入 `http.<前缀>.extraHeader: Authorization: Basic …`，
GitLab 用 `oauth2:<token>`，GitHub 用 `x-access-token:<token>`；同时清空 `credential.helper`，避免服务器上弹出 GCM / 1Password 等交互。
日志里出现的令牌（含 base64 形式）都会替换成 `***`。git-lfs 同样读取 `http.<url>.extraHeader`，但这一点还没有在真实 GitLab 上验证过。

**调度**：每 30 秒查一次到期镜像，先把 `next_run_at` 推到下一次再入队，避免重复触发。手动同步完成后也重新计时。
排队/同步中的状态只在内存里，进程重启后不会有卡在「同步中」的镜像。运行记录保留最近 5000 条。

## Releases 同步（第一步）

开启 `syncReleases` 时，在 git 推送成功后执行（[`internal/releases`](../internal/releases/releases.go)）：

1. 用 GitHub API 分页读取 Releases（最多 10 页 × 100 个），跳过草稿。
2. 转换为 GitLab Release：标题沿用（为空则用标签名，预发布追加「（预发布）」）；说明里的 `#123`、`@user`
   改写为指向 GitHub 的完整链接（代码块和行内代码不动），末尾注明来源；发布时间沿用 GitHub 的 `published_at`；
   附件作为 `package` 类型的链接挂上，**文件仍从 GitHub 下载**。
3. 内容哈希记在 `release_syncs` 表：没变化不调用 GitLab；有变化则删掉重建；GitHub 上已删除的，GitLab 上也删除。
   每条记录带上创建时的 GitLab 地址 + 项目路径（`destination`）。改了地址后，旧记录先到新地址确认：Release 在、且说明里有 GitSync 的来源标记才认领（例如从旧实例迁移过来的），否则丢弃记录、按新建处理；旧地址上的 Release 不会被改动。
4. GitLab 删除不存在的 Release 时返回 403 而不是 404。遇到 403 会再查一次，确认不存在就视为删除成功，存在时才按权限不足报错。
5. **只动 GitSync 自己建的 Release**：GitLab 上已有同名 Release（手动建的）会跳过并写入运行日志。
6. GitLab 的 Release 必须挂在已存在的标签上，所以开启 Releases 必须同时同步 Tags（接口会校验，前端自动联动）。
   创建时不传 `ref`，标签不存在时 GitLab 直接报错，而不是自己建一个标签。

单个 Release 失败不影响其他 Release，最后整次运行标记为失败并给出第一个错误。未配置 GitHub 令牌时每小时只有 60 次 API 额度。

## 数据表

见 [`internal/db/schema.sql`](../internal/db/schema.sql)。要点：

- `sessions` 只存令牌的 sha256；改密码会删掉该用户全部会话。
- `mirrors.enabled = 0` 在接口里表现为 `status: "paused"`；`last_status` 只有 idle / success / failed，`queued` / `syncing` 来自内存。
- `runs` 不对 `mirrors` 做外键并冗余存 `source`：镜像删除后记录仍可展示。
- `settings` 是键值表：`app` 存 JSON 配置，`gitlab_token` / `github_token` 存 AES-GCM 密文。

## 接口

所有改写类请求（非 GET）必须带 `X-GitSync: 1` 请求头（CSRF 防护，配合 `SameSite=Lax` Cookie）。
错误统一返回 `{"error": "给用户看的中文信息"}`。会话放在 HttpOnly Cookie `gitsync_session`，前端不再接触令牌。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/instance` | 公开。`{name, gitlabHost, version}` |
| POST | `/api/auth/login` | `{username, password, remember}` → `{user, expiresAt}` + Cookie。失败 401 `{error, remaining}`；锁定 429 `{error, retryAfter}` + `Retry-After` |
| POST | `/api/auth/logout` | 204 |
| GET | `/api/auth/me` | `{user, expiresAt}` 或 401（前端启动时调用以恢复登录态） |
| GET | `/api/mirrors` | 镜像列表（字段与前端 `Mirror` 类型一致，另有 `enabled`、`lastStatus`） |
| POST | `/api/mirrors` | `{source, target?, schedule?, syncTags?, syncLfs?, syncReleases?}`，target 省略时为 `默认分组/仓库名`；创建后立即同步。重复 409 |
| PATCH | `/api/mirrors/{id}` | 修改 target / schedule / enabled / 同步选项（source 不可改） |
| DELETE | `/api/mirrors/{id}` | 同步中返回 409；同时删除本地缓存 |
| POST | `/api/mirrors/{id}/sync` | 立即同步；暂停中 409 |
| POST | `/api/mirrors/sync-all` | 所有启用的镜像入队，返回 `{queued}` |
| GET | `/api/runs?limit=100` | 最近运行记录（含日志行） |
| GET | `/api/stats/hourly` | 过去 24 个整点桶 `[{hour, success, failed}]`，最后一个是当前小时 |
| GET | `/api/settings` | 配置；令牌只返回 `{set, hint: "…abcd"}` |
| PUT | `/api/settings` | 全量配置；`gitlabToken` / `githubToken` 省略=不变，`""`=清除，其他=替换 |
| POST | `/api/settings/test-gitlab` | `{url, token?}`（未填令牌则用已保存的）→ `{ok, version}` 或 `{ok:false, error}` |
| GET | `/api/events` | SSE。事件：`mirror`（完整镜像视图）、`mirror.removed`（`{id}`）、`run`（新运行记录）、`ping`（每 15 秒一次的心跳） |

同步频率用代码而非中文：`1h`、`6h`、`12h`、`daily@HH:MM`、`manual`。

## 前端对接

- `src/lib/api.ts` 是唯一的请求入口：自动带 `X-GitSync` 头；任何非登录接口返回 401 都会把页面退回登录页。
- 登录态：`auth.tsx` 启动时请求 `/api/auth/me`。只有 401 才算未登录；后端暂时不可达时显示「正在连接服务器…」并重试。
- 实时状态：`store.tsx` 订阅 `/api/events`。服务端每 15 秒发一次 `ping` 事件；前端 35 秒没收到任何消息就主动重连，
  重连后重新拉全量数据（防止开发代理或反向代理留下「半死」连接）。
- 频率代码与中文标签的映射在 `src/lib/format.ts`（`scheduleOptions` / `scheduleLabel`）。
- 「保护默认分支」「失败通知」在界面上是禁用状态，标注「即将支持」。

## 尚未实现（界面上已有开关，后端目前只保存不生效）

- **Releases 附件搬运**：目前附件仍链接到 GitHub 下载；如果 GitLab 所在网络访问不了 GitHub，需要把附件下载后上传到 GitLab 的通用包仓库（第二步）。
- **失败通知**（`notifyOnFailure`）：没有邮件或 Webhook 发送通道。
- **保护默认分支**（`protectDefaultBranch`）。另外要注意：GitLab 新项目会默认保护默认分支，
  如果上游改写了历史（force push），镜像推送会被拒绝。可选的处理方式是同步前调用 `PATCH /projects/:id/protected_branches/:branch`
  打开 `allow_force_push`，或在文档里说明需要手动调整。
- **GitHub Webhook 触发**（运行记录的 `trigger: "webhook"`）：需要 `/api/webhooks/github` 接口和 HMAC 签名校验。
- **自动创建嵌套分组**：目前分组不存在就报错。
- **上游改名默认分支**：`--prune` 会尝试删除 GitLab 上已不存在于上游的分支，但 GitLab 拒绝删除默认/受保护分支，此时推送失败，需要在 GitLab 上手动切换默认分支。
- **GitHub API 限额**：每次同步都会读取一次仓库元数据；未配置 GitHub 令牌时限额为每小时 60 次，超出后简介/语言不再更新（同步本身不受影响）。
- **HTTPS**：服务本身只提供 HTTP，请放在 nginx / Caddy 后面，并设置 `GITSYNC_TRUST_PROXY=1`；这样 Cookie 会自动带上 `Secure`。
- 前端每次拿到的是全量列表，镜像数量很多时需要分页。
