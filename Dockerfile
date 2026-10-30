# syntax=docker/dockerfile:1

# ---------- 1. 构建前端 ----------
FROM node:24-slim AS web
WORKDIR /src
RUN npm install -g pnpm@11.9.0
COPY package.json pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile
COPY index.html vite.config.ts tsconfig.json tsconfig.app.json tsconfig.node.json ./
COPY public public
COPY src src
RUN pnpm build

# ---------- 2. 编译后端（前端打进二进制） ----------
FROM golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY *.go ./
COPY cmd cmd
COPY internal internal
COPY --from=web /src/dist dist
ARG VERSION=dev
# modernc.org/sqlite 是纯 Go 实现，可以关掉 CGO 得到静态二进制
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -tags embedui -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/gitsync ./cmd/gitsync

# ---------- 3. 运行镜像 ----------
FROM alpine:3.22
# git / git-lfs 是同步引擎的依赖；tzdata 让 daily@03:00 这类计划按 TZ 指定的时区执行
RUN apk add --no-cache git git-lfs ca-certificates tzdata \
 && adduser -D -u 10001 -h /home/gitsync gitsync \
 && mkdir -p /data \
 && chown gitsync:gitsync /data
COPY --from=server /out/gitsync /usr/local/bin/gitsync

USER gitsync
ENV GITSYNC_ADDR=:8686 \
    GITSYNC_DATA_DIR=/data
VOLUME /data
EXPOSE 8686
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8686/api/instance || exit 1
ENTRYPOINT ["gitsync"]
CMD ["serve"]
