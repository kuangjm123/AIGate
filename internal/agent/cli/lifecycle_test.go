package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kuangjm123/AIGate/internal/agent/adapters/codex"
	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/agent/state"
)

func TestRestoreCodexOnExit(t *testing.T) {
	root := t.TempDir()
	appdata := filepath.Join(root, "appdata")
	codexHome := filepath.Join(root, "codex")
	t.Setenv("APPDATA", appdata)
	t.Setenv("CODEX_HOME", codexHome)

	configPath := filepath.Join(appdata, "aigate", "agent.json")
	cfg := config.Default(config.ModeSolo)
	cfg.LocalEdgeToken = "local-token"
	cfg.Providers = []config.Provider{{
		ID:       "deepseek",
		BaseURL:  "https://api.deepseek.com",
		Protocol: config.ProtocolOpenAIResponses,
		Models:   []string{"deepseek-flash"},
	}}
	cfg.ActiveProvider = "deepseek"
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}

	codexPath := filepath.Join(codexHome, "config.toml")
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codexPath, []byte("model_provider = \"magpie\"\nmodel = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := codex.Apply(codexPath, codex.Wiring{
		Model:       "deepseek-flash",
		EdgeBaseURL: "http://127.0.0.1:4319/v1",
		Token:       cfg.LocalEdgeToken,
		Models:      []string{"deepseek-flash"},
	})
	if err != nil {
		t.Fatal(err)
	}
	st := state.Codex{
		Connected:    true,
		ProviderID:   "deepseek",
		Model:        "deepseek-flash",
		CodexPath:    codexPath,
		Previous:     res.Previous,
		Applied:      res.Applied,
		CatalogPath:  res.CatalogPath,
		CatalogHash:  res.CatalogHash,
		CatalogOwned: res.CatalogOwned,
	}
	statePath := config.StatePath(configPath)
	if err := state.Save(statePath, st); err != nil {
		t.Fatal(err)
	}

	if err := restoreCodexOnExit(configPath, io.Discard); err != nil {
		t.Fatalf("restore: %v", err)
	}

	data, err := os.ReadFile(codexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `model_provider = "magpie"`) {
		t.Fatalf("config not restored:\n%s", data)
	}
	got, err := state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if got.Connected {
		t.Fatal("state still connected")
	}
	if _, err := os.Stat(res.CatalogPath); !os.IsNotExist(err) {
		t.Fatalf("catalog not removed: %v", err)
	}
}
