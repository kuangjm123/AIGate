// Package codex 负责 Codex 配置接入：检测 config.toml、备份、写入
// model_providers.aigate、生成模型目录，并在断开时恢复接入前的顶层字段。
package codex

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/kuangjm123/AIGate/internal/agent/state"
)

const (
	ProviderID    = "aigate"
	ProviderTable = "model_providers.aigate"
	CatalogName   = "aigate-models.json"
)

var managedTopKeys = []string{"model", "model_provider", "model_catalog_json"}

// Wiring 是一次接入需要的全部参数。
type Wiring struct {
	Model       string
	EdgeBaseURL string // 例如 http://127.0.0.1:4319/v1
	Token       string
	Models      []string // 写入模型目录的模型 id
}

// Result 记录接入后需要持久化、用于回滚的信息。
type Result struct {
	Previous     map[string]*string
	Applied      map[string]string
	ConfigHash   string
	CatalogPath  string
	CatalogHash  string
	CatalogOwned bool
}

// Home 返回 Codex 配置目录：优先 $CODEX_HOME，否则 ~/.codex。
func Home() (string, error) {
	if h := os.Getenv("CODEX_HOME"); h != "" {
		return h, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".codex"), nil
}

// ConfigPath 返回 config.toml 的完整路径。
func ConfigPath() (string, error) {
	home, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "config.toml"), nil
}

// Detect 检查 Codex 是否安装（以配置目录是否存在为准）。
func Detect() (bool, string, error) {
	home, err := Home()
	if err != nil {
		return false, "", err
	}
	_, statErr := os.Stat(home)
	return statErr == nil, home, nil
}

// Inspect 读取当前顶层字段，用于展示和漂移检测。
func Inspect(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	m, err := parse(data)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(managedTopKeys))
	for _, key := range managedTopKeys {
		if v, ok := m[key].(string); ok {
			out[key] = v
		}
	}
	return out, nil
}

// Backup 把当前 config.toml 复制到备份目录；文件不存在时返回空字符串。
func Backup(path, backupDir string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("codex-config-%s.toml", timeStamp())
	dst := filepath.Join(backupDir, name)
	if err := writeFile(dst, data); err != nil {
		return "", err
	}
	return dst, nil
}

// Apply 写入 AIGate 的 provider 接线，返回回滚所需信息。
func Apply(path string, w Wiring) (Result, error) {
	if w.Model == "" {
		return Result{}, errors.New("model 不能为空")
	}
	if w.EdgeBaseURL == "" || w.Token == "" {
		return Result{}, errors.New("edge 地址或 token 为空")
	}

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	original := string(data)
	original = string(stripBOM([]byte(original)))
	crlf := strings.Contains(original, "\r\n")
	src := strings.ReplaceAll(original, "\r\n", "\n")

	prev, err := previousValues(src)
	if err != nil {
		return Result{}, err
	}

	dir := filepath.Dir(path)
	catalogPath := filepath.Join(dir, CatalogName)
	catalogRef := catalogReference(dir)
	catalogHash, catalogOwned, err := WriteCatalog(catalogPath, w.Models)
	if err != nil {
		return Result{}, err
	}

	src = setTopString(src, "model_provider", ProviderID)
	src = setTopString(src, "model", w.Model)
	src = setTopString(src, "model_catalog_json", catalogRef)
	src, err = setTableString(src, ProviderTable, "name", "AIGate")
	if err != nil {
		return Result{}, err
	}
	src, err = setTableString(src, ProviderTable, "base_url", w.EdgeBaseURL)
	if err != nil {
		return Result{}, err
	}
	src, err = setTableString(src, ProviderTable, "wire_api", "responses")
	if err != nil {
		return Result{}, err
	}
	src, err = setTableString(src, ProviderTable, "experimental_bearer_token", w.Token)
	if err != nil {
		return Result{}, err
	}

	if strings.TrimSpace(original) == "" {
		src = strings.TrimLeft(src, "\n")
	}
	if crlf {
		src = strings.ReplaceAll(src, "\n", "\r\n")
	}
	if err := writeFile(path, []byte(src)); err != nil {
		return Result{}, err
	}

	return Result{
		Previous: prev,
		Applied: map[string]string{
			"model_provider":     ProviderID,
			"model":              w.Model,
			"model_catalog_json": catalogRef,
		},
		ConfigHash:   hashBytes([]byte(src)),
		CatalogPath:  catalogPath,
		CatalogHash:  catalogHash,
		CatalogOwned: catalogOwned,
	}, nil
}

// Verify 检查 Codex 配置是否仍指向 AIGate 且字段完整。
func Verify(path, model, edgeBaseURL, token string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	m, err := parse(data)
	if err != nil {
		return err
	}
	if got, _ := m["model_provider"].(string); got != ProviderID {
		return fmt.Errorf("model_provider = %q，期望 %q", got, ProviderID)
	}
	if got, _ := m["model"].(string); model != "" && got != model {
		return fmt.Errorf("model = %q，期望 %q", got, model)
	}
	if got, _ := m["model_catalog_json"].(string); got != catalogReference(filepath.Dir(path)) {
		return fmt.Errorf("model_catalog_json = %q，期望 %q", got, catalogReference(filepath.Dir(path)))
	}
	for key, want := range map[string]string{
		"base_url":                  edgeBaseURL,
		"wire_api":                  "responses",
		"experimental_bearer_token": token,
	} {
		if got, _ := tableValue(m, ProviderTable, key); got != want {
			return fmt.Errorf("[%s].%s = %q，期望 %q", ProviderTable, key, got, want)
		}
	}
	return nil
}

// Rollback 恢复接入前的顶层字段。只有当前值仍等于我们写入的值才恢复，
// 用户手改过的字段保持不动并作为 drift 返回。
func Rollback(path string, st state.Codex) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	original := string(data)
	original = string(stripBOM([]byte(original)))
	crlf := strings.Contains(original, "\r\n")
	src := strings.ReplaceAll(original, "\r\n", "\n")

	m, err := parse([]byte(src))
	if err != nil {
		return nil, err
	}

	var drift []string
	for _, key := range managedTopKeys {
		want, ok := st.Applied[key]
		if !ok {
			continue
		}
		cur, exists := m[key].(string)
		if !exists || cur != want {
			drift = append(drift, fmt.Sprintf("%s 已被修改，保留当前值", key))
			continue
		}
		prev, had := st.Previous[key]
		if !had || prev == nil {
			src = removeTopKey(src, key)
		} else {
			src = setTopString(src, key, *prev)
		}
	}

	if crlf {
		src = strings.ReplaceAll(src, "\n", "\r\n")
	}
	if err := writeFile(path, []byte(src)); err != nil {
		return drift, err
	}

	if st.CatalogOwned && st.CatalogPath != "" {
		if data, err := os.ReadFile(st.CatalogPath); err == nil {
			if hashBytes(data) == st.CatalogHash {
				_ = os.Remove(st.CatalogPath)
			}
		}
	}
	return drift, nil
}

func previousValues(src string) (map[string]*string, error) {
	m, err := parse([]byte(src))
	if err != nil {
		return nil, err
	}
	out := make(map[string]*string, len(managedTopKeys))
	for _, key := range managedTopKeys {
		if v, ok := m[key].(string); ok {
			val := v
			out[key] = &val
		} else {
			out[key] = nil
		}
	}
	return out, nil
}

func parse(data []byte) (map[string]any, error) {
	data = stripBOM(data)
	if len(strings.TrimSpace(string(data))) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := toml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("解析 Codex config.toml: %w", err)
	}
	return m, nil
}

func stripBOM(data []byte) []byte {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return data[3:]
	}
	return data
}

func tableValue(m map[string]any, table, key string) (string, bool) {
	parts := strings.Split(table, ".")
	cur := any(m)
	for _, part := range parts {
		next, ok := cur.(map[string]any)
		if !ok {
			return "", false
		}
		cur, ok = next[part]
		if !ok {
			return "", false
		}
	}
	t, ok := cur.(map[string]any)
	if !ok {
		return "", false
	}
	v, ok := t[key].(string)
	return v, ok
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".aigate.tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// catalogReference 返回写进 config.toml 的模型目录路径。Windows 使用相对路径，
// 这样同一份配置在 WSL 里也能找到同目录下的文件；其它平台用绝对路径。
func catalogReference(configDir string) string {
	if runtime.GOOS == "windows" {
		return CatalogName
	}
	return filepath.Join(configDir, CatalogName)
}

func timeStamp() string {
	return time.Now().Format("20060102-150405.000")
}
