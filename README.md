# GitSync

把 GitHub 仓库定时镜像到自建 GitLab 的单租户工具。前端是 React + HeroUI，后端是 Go + SQLite。

## 开发

```bash
pnpm install
go run ./cmd/gitsync serve   # 后端，默认 :8686，首次启动会在日志里打印管理员密码
pnpm dev                     # 前端，http://localhost:5173
```

## Docker 部署（推荐）

```bash
cp .env.example .env              # 按需修改端口、时区、代理、管理员初始密码
docker compose up -d --build
```

管理员用户名是 `admin`。在 `.env` 里设置了 `GITSYNC_ADMIN_PASSWORD` 就用它作为初始密码；没设置则随机生成，
用 `docker compose logs --no-log-prefix gitsync` 查看（只打印一次）。初始密码只在首次启动时生效，之后改 `.env` 不会改密码。

打开 `http://<服务器>:8686` 登录，在「设置」里填写 GitLab 地址和令牌。

- 数据（数据库、加密密钥 `secret.key`、仓库缓存）都在 `gitsync-data` 卷里，备份时整卷备份；丢了 `secret.key` 已保存的令牌就要重填。
- 改密码 / 忘记密码：`docker compose exec gitsync gitsync admin reset-password`（加 `-password 新密码` 指定，否则随机生成）
- 升级：拉取新代码后 `docker compose up -d --build`，数据卷保留。
- 放在 nginx / Caddy 后面时：`.env` 里设 `GITSYNC_BIND=127.0.0.1`、`GITSYNC_TRUST_PROXY=1`，代理需关闭对 `/api/events` 的缓冲（SSE）。

## 不用 Docker 发布

```bash
pnpm build
go build -tags embedui -o gitsync ./cmd/gitsync   # 前端打进单个二进制
./gitsync serve -data /var/lib/gitsync
```

需要 Go 1.26+、git，开启 LFS 同步时还需要 git-lfs。后端设计、接口与已知限制见 [docs/backend.md](docs/backend.md)。

## 许可证

[MIT](LICENSE)
