package api

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// events 通过 Server-Sent Events 推送镜像状态与运行记录。浏览器断线会自动重连。
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "不支持流式响应")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // 让 nginx 不要缓冲
	ch, cancel := s.Hub.Subscribe()
	defer cancel()

	fmt.Fprint(w, "retry: 3000\n: connected\n\n")
	flusher.Flush()
	// 心跳用真正的事件而不是注释行：前端据此判断连接是否「半死」（代理没把断开传过来）
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, "event: ping\ndata: {}\n\n")
			flusher.Flush()
		case e, ok := <-ch:
			if !ok {
				return
			}
			data, err := json.Marshal(e.Data)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data)
			flusher.Flush()
		}
	}
}

// spaHandler 提供前端静态文件；未知路径回退到 index.html，交给前端路由
func spaHandler(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(web, p); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		if strings.HasPrefix(p, "assets/") {
			// Vite 产物文件名带哈希，可以长期缓存
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// noWebPage：只提供接口、没有前端时，打开根地址给出提示，而不是一个光秃秃的 404
func noWebPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>GitSync 后端</title>
<style>
:root{color-scheme:light dark;--bg:#fff;--fg:#111;--muted:#666;--card:#f5f5f7}
@media (prefers-color-scheme:dark){:root{--bg:#000;--fg:#f5f5f7;--muted:#999;--card:#1c1c1e}}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);font:15px/1.6 -apple-system,"PingFang SC","Microsoft YaHei UI",system-ui,sans-serif;padding:16px}
main{max-width:460px}h1{font-size:20px;margin:0 0 8px}p{color:var(--muted);margin:0 0 12px}
code{display:block;background:var(--card);border-radius:10px;padding:10px 12px;margin:6px 0 14px;color:var(--fg);font:13px ui-monospace,Consolas,monospace}
a{color:#0a84ff}
</style>
<main>
<h1>GitSync 后端已在运行</h1>
<p>这个地址只提供接口（/api），还没有前端页面。</p>
<p><b>开发时</b>：在项目目录另开一个终端运行下面的命令，然后打开 <a href="http://localhost:5173">http://localhost:5173</a></p>
<code>pnpm dev</code>
<p><b>想直接从这里访问</b>：先构建前端，再重启后端</p>
<code>pnpm build</code>
</main></html>`)
}
