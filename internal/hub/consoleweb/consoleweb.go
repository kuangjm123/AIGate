// Package consoleweb 托管嵌入 Hub 二进制的控制台前端。
// 前端构建产物由 scripts/build-console.ps1 复制到 assets/，通过 go:embed 编进二进制。
package consoleweb

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:assets
var embedded embed.FS

// NewHandler 返回托管嵌入资源的处理器。资源未构建时返回提示页。
func NewHandler() http.Handler {
	content, err := fs.Sub(embedded, "assets")
	if err != nil {
		panic("consoleweb: 嵌入资源不可用: " + err.Error())
	}
	return HandlerFor(content)
}

// HandlerFor 允许测试注入文件系统。
func HandlerFor(content fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(content))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		clean := path.Clean("/" + r.URL.Path)
		// 控制面不提供数据面端点，避免 SPA 回退把它们变成 200。
		if clean == "/v1" || strings.HasPrefix(clean, "/v1/") {
			http.NotFound(w, r)
			return
		}

		name := strings.TrimPrefix(clean, "/")
		if name == "" {
			name = "index.html"
		}

		if info, err := fs.Stat(content, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(clean, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}

		// 前端路由由 React Router 处理，未知路径回退到 index.html。
		index, err := fs.ReadFile(content, "index.html")
		if err != nil {
			writeNotBuilt(w)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(index)
	})
}

func writeNotBuilt(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>AIGate 控制台未构建</title></head>
<body style="font-family:system-ui;padding:48px;max-width:640px;margin:auto;line-height:1.7">
<h1>控制台尚未构建</h1>
<p>当前二进制里没有前端资源。先构建前端并复制到嵌入目录：</p>
<pre style="background:#eee;padding:12px">.\scripts\build-console.ps1</pre>
<p>然后重新启动 Hub。</p>
</body></html>`))
}
