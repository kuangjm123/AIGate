package main

import (
	"os"
	"path/filepath"
	"testing"
)

type fakeKeys map[string]string

func (f fakeKeys) Set(account, secret string) error { f[account] = secret; return nil }
func (f fakeKeys) Get(account string) (string, error) {
	if v, ok := f[account]; ok {
		return v, nil
	}
	return "", errNotFound
}
func (f fakeKeys) Delete(account string) error { delete(f, account); return nil }

var errNotFound = os.ErrNotExist

func TestProviderCRUD(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "appdata"))
	t.Setenv("CODEX_HOME", filepath.Join(root, "codex"))
	if err := os.MkdirAll(filepath.Join(root, "codex"), 0o700); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	app.keychain = fakeKeys{}

	if err := app.SaveProvider("deepseek", "DeepSeek", "https://api.deepseek.com", "openai_responses", []string{"deepseek-flash"}, "sk-test"); err != nil {
		t.Fatalf("SaveProvider: %v", err)
	}
	providers, err := app.ListProviders()
	if err != nil {
		t.Fatalf("ListProviders: %v", err)
	}
	if len(providers) != 1 {
		t.Fatalf("providers = %+v", providers)
	}
	if providers[0].ID != "deepseek" || !providers[0].HasKey || !providers[0].Active {
		t.Fatalf("provider = %+v", providers[0])
	}

	// 编辑时留空 API Key 应保留钥匙串里的旧值。
	if err := app.SaveProvider("deepseek", "DeepSeek", "https://api.deepseek.com", "openai_responses", []string{"deepseek-flash", "deepseek-v4-pro"}, ""); err != nil {
		t.Fatalf("edit SaveProvider: %v", err)
	}
	providers, _ = app.ListProviders()
	if len(providers) != 1 || len(providers[0].Models) != 2 || !providers[0].HasKey {
		t.Fatalf("edited provider = %+v", providers)
	}

	agents, err := app.ListAgents()
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	var codexAgent *AgentView
	for i := range agents {
		if agents[i].ID == "codex" {
			codexAgent = &agents[i]
		}
	}
	if codexAgent == nil || !codexAgent.Detected || codexAgent.Status != "ready" {
		t.Fatalf("codex agent = %+v", codexAgent)
	}

	if err := app.DeleteProvider("deepseek"); err != nil {
		t.Fatalf("DeleteProvider: %v", err)
	}
	providers, _ = app.ListProviders()
	if len(providers) != 0 {
		t.Fatalf("providers after delete = %+v", providers)
	}
}
