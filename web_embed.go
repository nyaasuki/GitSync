//go:build embedui

package gitsync

import (
	"embed"
	"io/fs"
)

// 发布构建：先 pnpm build 生成 dist/，再 go build -tags embedui，前端会打进二进制
//
//go:embed all:dist
var dist embed.FS

func WebFS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
