<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="GitSync：把 GitHub 仓库定时镜像到自建 GitLab，同步分支、标签、LFS 与 Releases，不镜像 refs/pull">
</p>

<p align="center">
  <a href="https://github.com/nyaasuki/GitSync/actions/workflows/ci.yml"><img src="https://github.com/nyaasuki/GitSync/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/nyaasuki/GitSync/pkgs/container/gitsync"><img src="https://github.com/nyaasuki/GitSync/actions/workflows/docker.yml/badge.svg" alt="Docker 镜像"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/nyaasuki/GitSync" alt="MIT"></a>
</p>

GitSync 是一个单租户的自托管服务：在网页里添加 GitHub 仓库，它会按你设定的频率把仓库推送到自己的 GitLab，同步进度和运行日志都能实时看到。后端是 Go + SQLite，前端是 React + HeroUI。前端可以打包进二进制，部署时只有一个文件。

- **真正的镜像**：GitHub 上删掉的分支和标签，GitLab 上也会删掉；不镜像 GitHub 的 `refs/pull/*`，避免推送被拒或仓库无谓膨胀。
- **按需同步**：可选同步标签、Git LFS 和 Releases；频率可选每小时、每 6 小时、每天 03:00 或仅手动。
- **自动建项目**（可在设置里开启）：GitLab 上还没有目标项目时，在已有分组下自动创建私有项目。
- **令牌安全**：GitLab / GitHub 令牌用 AES-GCM 加密保存；不会出现在 git 命令行参数里，日志里的令牌也会替换成 `***`。

## 一次同步做了什么

<p align="center">
  <img src="./assets/readme/sync-flow.svg" width="100%" alt="一次同步分四步：git fetch 拉取分支和标签（进度 0–45%），git push --prune 推送并删除上游已删除的引用（45–90%），开启时同步 LFS（90–100%），推送成功后通过 API 同步 Releases">
</p>

每个镜像在本地有一份 bare 缓存（`repos/<id>.git`），每次只做增量拉取。Releases 的标题、说明和发布时间都沿用 GitHub 的；说明里的 `#123`、`@user` 会改写成指向 GitHub 的链接；附件以链接的形式挂上，文件仍从 GitHub 下载。GitLab 上手动建的同名 Release 不会被覆盖。

## 快速开始（Docker）

镜像由 GitHub Actions 构建并发布到 GitHub Container Registry，支持 `linux/amd64` 和 `linux/arm64`。不需要下载源码，只要 `compose.yaml` 和 `.env`：

```bash
mkdir gitsync && cd gitsync
curl -fsSLO https://raw.githubusercontent.com/nyaasuki/GitSync/main/compose.yaml
curl -fsSL https://raw.githubusercontent.com/nyaasuki/GitSync/main/.env.example -o .env
# 按需修改 .env：端口、时区、代理、管理员初始密码
docker compose up -d
```

打开 `http://<服务器>:8686`，用 `admin` 登录，再到「设置」里填写 GitLab 地址和访问令牌，然后就可以添加第一个镜像了。

**管理员密码**：如果在 `.env` 里设置了 `GITSYNC_ADMIN_PASSWORD`，就用它作为初始密码；没设置则会随机生成一个，只在日志里打印一次：

```bash
docker compose logs --no-log-prefix gitsync
```

初始密码只在首次启动时生效，之后再改 `.env` 不会改变密码。改密码或忘记密码时运行下面的命令（加 `-password 新密码` 可以指定新密码，否则随机生成）：

```bash
docker compose exec gitsync gitsync admin reset-password
```

<details>
<summary><b>数据、升级与反向代理</b></summary>

- 数据库、加密密钥 `secret.key` 和仓库缓存都在 `gitsync-data` 卷里，备份时要整卷备份。丢了 `secret.key`，已保存的令牌就得重新填写。
- 镜像标签（在 `.env` 的 `GITSYNC_VERSION` 里选）：`latest` 是最新正式版，`1.2.3` / `1.2` 固定到某个版本，`edge` 跟随 `main` 分支的最新提交。
- 升级：`docker compose pull && docker compose up -d`，数据卷会保留。
- 从源码构建：克隆仓库后执行 `docker compose up -d --build`。
- 访问 GitHub 需要代理时，在 `.env` 里填写 `HTTPS_PROXY`，并把 GitLab 的域名加进 `NO_PROXY`。
- 部署在 nginx / Caddy 后面时，在 `.env` 里设置 `GITSYNC_BIND=127.0.0.1` 和 `GITSYNC_TRUST_PROXY=1`，并在代理上关闭 `/api/events` 的缓冲（SSE 需要）。服务本身只提供 HTTP，HTTPS 交给反向代理。

</details>

## 不用 Docker

需要 Go 1.26+ 和 git；开启 LFS 同步时还需要 git-lfs。

```bash
pnpm build
go build -tags embedui -o gitsync ./cmd/gitsync   # 把前端打进单个二进制
./gitsync serve -data /var/lib/gitsync
```

## 开发

```bash
pnpm install
go run ./cmd/gitsync serve   # 后端，默认 :8686，首次启动会在日志里打印管理员密码
pnpm dev                     # 前端，http://localhost:5173，/api 会代理到后端
```

## 已知限制

- Releases 附件目前仍链接到 GitHub 下载。如果 GitLab 所在网络访问不了 GitHub，附件就下载不了。
- 界面上的「失败通知」和「保护默认分支」开关暂时只保存设置，还没有生效。
- GitLab 新项目默认会保护默认分支。上游如果强推改写了历史，推送会被拒绝，需要在 GitLab 上允许强推。
- 目标分组必须事先存在，GitSync 不会自动创建分组。
- 没有配置 GitHub 令牌时，GitHub API 每小时只有 60 次额度。超出后只是仓库简介和语言不再更新，同步本身不受影响。

后端设计、接口列表和完整的限制说明见 [docs/backend.md](docs/backend.md)。

## 许可证

[MIT](LICENSE)
