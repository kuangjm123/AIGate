package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kuangjm123/AIGate/internal/agent/state"
)

func TestApplyAndRollback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	original := `# 用户注释
model_provider = "magpie" # 原提供商
model = "ds/deepseek-flash"
model_catalog_json = "magpie-models.json"

[desktop]
localeOverride = "zh-CN"

[model_providers.magpie]
name = "magpie"
base_url = "http://127.0.0.1:3425/v1"
wire_api = "responses"
`
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := Apply(path, Wiring{
		Model:       "deepseek-flash",
		EdgeBaseURL: "http://127.0.0.1:4319/v1",
		Token:       "local-token",
		Models:      []string{"deepseek-flash"},
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	got := readFile(t, path)
	for _, want := range []string{
		`model_provider = "aigate"`,
		`model = "deepseek-flash"`,
		`model_catalog_json = "aigate-models.json"`,
		`[model_providers.aigate]`,
		`base_url = "http://127.0.0.1:4319/v1"`,
		`wire_api = "responses"`,
		`experimental_bearer_token = "local-token"`,
		`[model_providers.magpie]`,
		`localeOverride = "zh-CN"`,
		`# 用户注释`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("config missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `model_provider = "magpie"`) {
		t.Fatalf("magpie provider still selected:\n%s", got)
	}

	if _, err := os.Stat(filepath.Join(dir, CatalogName)); err != nil {
		t.Fatalf("catalog not written: %v", err)
	}
	catalog := readFile(t, filepath.Join(dir, CatalogName))
	if !strings.Contains(catalog, `"experimental_supported_tools"`) {
		t.Fatalf("catalog missing experimental_supported_tools:\n%s", catalog)
	}

	st := state.Codex{
		Connected:    true,
		CodexPath:    path,
		Previous:     result.Previous,
		Applied:      result.Applied,
		CatalogPath:  result.CatalogPath,
		CatalogHash:  result.CatalogHash,
		CatalogOwned: result.CatalogOwned,
	}
	drift, err := Rollback(path, st)
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if len(drift) != 0 {
		t.Fatalf("unexpected drift: %v", drift)
	}
	got = readFile(t, path)
	for _, want := range []string{
		`model_provider = "magpie" # 原提供商`,
		`model = "ds/deepseek-flash"`,
		`model_catalog_json = "magpie-models.json"`,
		`[model_providers.aigate]`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("rollback missing %q:\n%s", want, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, CatalogName)); !os.IsNotExist(err) {
		t.Fatalf("catalog should be removed, stat err = %v", err)
	}
}

func TestApplyCRLF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	original := "model_provider = \"magpie\"\r\nmodel = \"x\"\r\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(path, Wiring{
		Model:       "deepseek-flash",
		EdgeBaseURL: "http://127.0.0.1:4319/v1",
		Token:       "t",
		Models:      []string{"deepseek-flash"},
	}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got := readFile(t, path)
	if !strings.Contains(got, "\r\n") {
		t.Fatalf("CRLF not preserved:\n%q", got)
	}
	if strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Fatalf("mixed line endings:\n%q", got)
	}
}

func TestInlineModelProviders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`model_providers = { magpie = { base_url = "http://x" } }`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Apply(path, Wiring{
		Model:       "m",
		EdgeBaseURL: "http://127.0.0.1:4319/v1",
		Token:       "t",
		Models:      []string{"m"},
	})
	if err == nil {
		t.Fatal("expected inline model_providers error")
	}
}

func TestCatalogRemovesStaleManagedModels(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	catalogPath := filepath.Join(dir, CatalogName)
	existing := `{
  "models": [
    {"slug": "old/model", "description": "old/model via AIGate"},
    {"slug": "user/model", "description": "user model"}
  ]
}`
	if err := os.WriteFile(catalogPath, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(path, Wiring{
		Model:       "a/model-a",
		EdgeBaseURL: "http://127.0.0.1:4319/v1",
		Token:       "t",
		Models:      []string{"a/model-a"},
	}); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	data := readFile(t, catalogPath)
	if strings.Contains(data, "old/model") {
		t.Fatalf("stale managed model kept:\n%s", data)
	}
	if !strings.Contains(data, "user/model") {
		t.Fatalf("user model removed:\n%s", data)
	}
	if !strings.Contains(data, "a/model-a") {
		t.Fatalf("new model missing:\n%s", data)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
