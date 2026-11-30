package edge

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

type fakeKeys map[string]string

func (f fakeKeys) Set(account, secret string) error { f[account] = secret; return nil }
func (f fakeKeys) Get(account string) (string, error) {
	v, ok := f[account]
	if !ok {
		return "", keychain.ErrNotFound
	}
	return v, nil
}
func (f fakeKeys) Delete(account string) error { delete(f, account); return nil }

func TestProxyPassthrough(t *testing.T) {
	var gotPath, gotAuth, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"type\":\"response.created\"}\n\n")
	}))
	defer upstream.Close()

	cfg, cfgPath := writeConfig(t, upstream.URL)
	_ = cfg
	keys := fakeKeys{keychain.ProviderAccount("deepseek"): "vendor-key"}

	server := New("127.0.0.1:0", cfgPath, keys)
	edgeSrv := httptest.NewServer(server.Handler())
	defer edgeSrv.Close()

	req, _ := http.NewRequest(http.MethodPost, edgeSrv.URL+"/v1/responses", strings.NewReader(`{"model":"deepseek-flash"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.LocalEdgeToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if gotPath != "/responses" {
		t.Fatalf("upstream path = %q", gotPath)
	}
	if gotAuth != "Bearer vendor-key" {
		t.Fatalf("upstream auth = %q", gotAuth)
	}
	if gotBody != `{"model":"deepseek-flash"}` {
		t.Fatalf("upstream body = %q", gotBody)
	}
	if !strings.Contains(string(body), "response.created") {
		t.Fatalf("edge body = %q", body)
	}
}

func TestProxyRejectsBadToken(t *testing.T) {
	cfg, cfgPath := writeConfig(t, "http://127.0.0.1:1")
	_ = cfg
	server := New("127.0.0.1:0", cfgPath, fakeKeys{})
	edgeSrv := httptest.NewServer(server.Handler())
	defer edgeSrv.Close()

	req, _ := http.NewRequest(http.MethodPost, edgeSrv.URL+"/v1/responses", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer wrong")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestModelsWithoutKey(t *testing.T) {
	_, cfgPath := writeConfig(t, "http://127.0.0.1:1")
	server := New("127.0.0.1:0", cfgPath, fakeKeys{})
	edgeSrv := httptest.NewServer(server.Handler())
	defer edgeSrv.Close()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, edgeSrv.URL+"/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+cfg.LocalEdgeToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "deepseek-flash") {
		t.Fatalf("models body = %s", body)
	}
}

func TestProxyRoutesByModelPrefix(t *testing.T) {
	var hitA, hitB atomic.Int32
	gotB := make(chan string, 1)

	upstreamA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hitA.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstreamA.Close()
	upstreamB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitB.Add(1)
		body, _ := io.ReadAll(r.Body)
		gotB <- string(body)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstreamB.Close()

	dir := t.TempDir()
	path := dir + "/agent.json"
	cfg := config.Config{
		Mode:           config.ModeSolo,
		LocalEdgePort:  4319,
		LocalEdgeToken: "local-token",
		Providers: []config.Provider{
			{ID: "a", BaseURL: upstreamA.URL, Protocol: config.ProtocolOpenAIResponses, Models: []string{"model-a"}},
			{ID: "b", BaseURL: upstreamB.URL, Protocol: config.ProtocolOpenAIResponses, Models: []string{"model-b"}},
		},
		ActiveProvider: "a",
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	keys := fakeKeys{
		keychain.ProviderAccount("a"): "key-a",
		keychain.ProviderAccount("b"): "key-b",
	}
	edgeSrv := httptest.NewServer(New("127.0.0.1:0", path, keys).Handler())
	defer edgeSrv.Close()

	req, _ := http.NewRequest(http.MethodPost, edgeSrv.URL+"/v1/responses", strings.NewReader(`{"model":"b/model-b","input":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.LocalEdgeToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if hitA.Load() != 0 {
		t.Fatalf("provider a should not be called")
	}
	if hitB.Load() != 1 {
		t.Fatalf("provider b calls = %d", hitB.Load())
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(<-gotB), &body); err != nil {
		t.Fatal(err)
	}
	if body["model"] != "model-b" {
		t.Fatalf("upstream model = %v", body["model"])
	}
}

func writeConfig(t *testing.T, upstream string) (config.Config, string) {
	t.Helper()
	dir := t.TempDir()
	path := dir + "/agent.json"
	cfg := config.Config{
		Mode:           config.ModeSolo,
		LocalEdgePort:  4319,
		LocalEdgeToken: "local-token",
		Providers: []config.Provider{{
			ID:       "deepseek",
			Name:     "DeepSeek",
			BaseURL:  upstream,
			Protocol: config.ProtocolOpenAIResponses,
			Models:   []string{"deepseek-flash"},
		}},
		ActiveProvider: "deepseek",
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	return cfg, path
}
