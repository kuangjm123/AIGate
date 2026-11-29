// Package server 是 Hub 数据面的 HTTP 入口（DESIGN.md §6、§9.1）。
// 数据面不暴露任何管理接口。
package server

import (
	"net/http"

	"github.com/kuangjm123/AIGate/internal/platform/httpx"
)

var endpoints = []string{
	"POST /v1/messages",
	"POST /v1/messages/count_tokens",
	"POST /v1/chat/completions",
	"POST /v1/responses",
	"GET /v1/models",
}

func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.Healthz())
	for _, pattern := range endpoints {
		mux.Handle(pattern, httpx.NotImplemented())
	}
	return mux
}
