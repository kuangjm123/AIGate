// Package edge 是本机 Local Edge：监听 127.0.0.1，校验本机 token 后按同一协议
// 把请求转发到已配置的上游供应商。第一阶段不做协议转换。
package edge

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

const maxRequestBody = 64 << 20

// Server 是 Local Edge 的 HTTP 入口。
type Server struct {
	Addr       string
	ConfigPath string
	Keys       keychain.Store
	Client     *http.Client
	Logger     *slog.Logger
}

func New(addr, configPath string, keys keychain.Store) *Server {
	return &Server{
		Addr:       addr,
		ConfigPath: configPath,
		Keys:       keys,
		Client:     newClient(),
		Logger:     slog.Default(),
	}
}

func newClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 0 && req.URL.Host != via[0].URL.Host {
				return errors.New("拒绝跨源重定向")
			}
			return nil
		},
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          32,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 120 * time.Second,
		},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("/v1/", s.auth(s.proxy))
	mux.HandleFunc("/responses", s.auth(s.proxy))
	mux.HandleFunc("/chat/completions", s.auth(s.proxy))
	mux.HandleFunc("/models", s.auth(s.proxy))
	return mux
}

func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("监听 %s: %w", s.Addr, err)
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		s.Logger.Info("local edge listening", "addr", ln.Addr().String())
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = io.WriteString(w, `{"status":"ok"}`+"\n")
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := config.Load(s.ConfigPath)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "config_error", "读取 Agent 配置失败")
			return
		}
		if cfg.LocalEdgeToken == "" {
			writeError(w, http.StatusInternalServerError, "token_missing", "Local Edge token 未配置")
			return
		}
		token := bearerToken(r)
		if token == "" {
			token = r.Header.Get("x-api-key")
		}
		if subtle.ConstantTimeCompare([]byte(token), []byte(cfg.LocalEdgeToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid_token", "本机 token 无效")
			return
		}
		next(w, r)
	}
}

func (s *Server) proxy(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load(s.ConfigPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "config_error", "读取 Agent 配置失败")
		return
	}

	if r.URL.Path == "/models" || r.URL.Path == "/v1/models" {
		s.models(w, cfg)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "读取请求体失败")
		return
	}
	if len(body) > maxRequestBody {
		writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "请求体超过 64MB")
		return
	}

	provider, body, err := routeProvider(cfg, body)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "no_provider", err.Error())
		return
	}
	switch provider.Protocol {
	case config.ProtocolOpenAIResponses, config.ProtocolOpenAIChat, config.ProtocolAnthropic:
	default:
		writeError(w, http.StatusBadRequest, "unsupported_protocol", "当前版本不支持该供应商协议")
		return
	}

	target, err := upstreamURL(provider.BaseURL, r.URL.Path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "bad_provider_url", err.Error())
		return
	}

	key, err := s.Keys.Get(keychain.ProviderAccount(provider.ID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_missing", "供应商 API Key 未配置")
		return
	}

	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, reader)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	copyRequestHeaders(req.Header, r.Header)
	if provider.Protocol == config.ProtocolAnthropic {
		req.Header.Set("x-api-key", key)
		if req.Header.Get("anthropic-version") == "" {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.ContentLength = int64(len(body))

	resp, err := s.Client.Do(req)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		s.Logger.Warn("upstream request failed", "provider", provider.ID, "err", err)
		writeError(w, http.StatusBadGateway, "provider_unreachable", "无法连接上游供应商")
		return
	}
	defer resp.Body.Close()

	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	if err := copyFlush(w, resp.Body); err != nil && r.Context().Err() == nil {
		s.Logger.Warn("stream copy failed", "provider", provider.ID, "err", err)
	}
}

// routeProvider 根据请求里的 model 选择供应商。model 形如 provider/model 时，
// 使用该供应商并把 model 改回上游模型名；否则回退到 ActiveProvider。
func routeProvider(cfg config.Config, body []byte) (config.Provider, []byte, error) {
	if len(body) == 0 {
		p, err := activeProvider(cfg)
		return p, body, err
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		p, err := activeProvider(cfg)
		return p, body, err
	}
	var model string
	if raw, ok := obj["model"]; ok {
		_ = json.Unmarshal(raw, &model)
	}
	if providerID, upstream, ok := config.SplitModelSlug(model); ok {
		if provider, exists := cfg.Provider(providerID); exists {
			rewritten, err := json.Marshal(upstream)
			if err != nil {
				return config.Provider{}, nil, err
			}
			obj["model"] = rewritten
			out, err := json.Marshal(obj)
			if err != nil {
				return config.Provider{}, nil, err
			}
			return provider, out, nil
		}
	}

	p, err := activeProvider(cfg)
	return p, body, err
}

func (s *Server) models(w http.ResponseWriter, cfg config.Config) {
	var models []map[string]any
	for _, p := range cfg.Providers {
		switch p.Protocol {
		case config.ProtocolOpenAIResponses, config.ProtocolOpenAIChat:
		default:
			continue
		}
		for _, m := range p.Models {
			models = append(models, map[string]any{
				"id":       p.ID + "/" + m,
				"object":   "model",
				"owned_by": p.ID,
			})
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": models})
}

func activeProvider(cfg config.Config) (config.Provider, error) {
	if cfg.ActiveProvider != "" {
		if p, ok := cfg.Provider(cfg.ActiveProvider); ok {
			return p, nil
		}
	}
	if len(cfg.Providers) == 1 {
		return cfg.Providers[0], nil
	}
	if len(cfg.Providers) == 0 {
		return config.Provider{}, errors.New("尚未配置供应商，请先运行 agent provider add")
	}
	return config.Provider{}, errors.New("未选择当前供应商，请重新运行 agent connect codex")
}

func upstreamURL(base, localPath string) (string, error) {
	u, err := url.Parse(config.NormalizeBaseURL(base))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("供应商 baseUrl 无效")
	}
	suffix := strings.TrimPrefix(localPath, "/v1")
	if suffix == "" {
		suffix = "/"
	}
	u.Path = strings.TrimRight(u.Path, "/") + suffix
	return u.String(), nil
}

func copyRequestHeaders(dst, src http.Header) {
	for k, values := range src {
		if hopByHop(k) || sensitiveRequestHeader(k) {
			continue
		}
		for _, v := range values {
			dst.Add(k, v)
		}
	}
}

func copyResponseHeaders(dst, src http.Header) {
	for k, values := range src {
		if hopByHop(k) || http.CanonicalHeaderKey(k) == "Content-Length" {
			continue
		}
		for _, v := range values {
			dst.Add(k, v)
		}
	}
}

func hopByHop(key string) bool {
	switch http.CanonicalHeaderKey(key) {
	case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade":
		return true
	}
	return false
}

func sensitiveRequestHeader(key string) bool {
	switch http.CanonicalHeaderKey(key) {
	case "Authorization", "X-Api-Key", "Cookie", "Host", "Content-Length", "Accept-Encoding":
		return true
	}
	return false
}

func copyFlush(w http.ResponseWriter, body io.Reader) error {
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func bearerToken(r *http.Request) string {
	const prefix = "Bearer "
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, status, map[string]any{
		"error": map[string]any{"code": code, "message": message, "retryable": false},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
