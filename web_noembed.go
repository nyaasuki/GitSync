//go:build !embedui

// Package gitsync 只负责把前端产物交给后端；开发时不内嵌，由 Vite 提供页面并代理 /api。
package gitsync

import "io/fs"

func WebFS() fs.FS { return nil }
