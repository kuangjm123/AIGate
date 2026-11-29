// Package archtest 用导入检查强制 DESIGN.md §13 的依赖规则。
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/kuangjm123/AIGate"

type rule struct {
	name   string
	dirs   []string
	forbid []string
}

var rules = []rule{
	{
		name:   "Hub 与数据面不依赖本机 Agent",
		dirs:   []string{"cmd/hub", "internal/hub", "internal/gateway"},
		forbid: []string{"internal/agent"},
	},
	{
		name:   "Agent 只通过 Hub API 与中心交互",
		dirs:   []string{"cmd/agent", "internal/agent"},
		forbid: []string{"internal/platform/postgres", "internal/platform/redis", "internal/hub", "internal/gateway"},
	},
	{
		name:   "pkg 是可对外的公共库，不依赖 internal",
		dirs:   []string{"pkg"},
		forbid: []string{"internal"},
	},
}

func TestDependencyRules(t *testing.T) {
	root := filepath.Join("..", "..")

	for _, r := range rules {
		for _, dir := range r.dirs {
			err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
					return nil
				}

				file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
				if err != nil {
					return err
				}
				for _, imp := range file.Imports {
					importPath, err := strconv.Unquote(imp.Path.Value)
					if err != nil {
						return err
					}
					for _, banned := range r.forbid {
						target := module + "/" + banned
						if importPath == target || strings.HasPrefix(importPath, target+"/") {
							t.Errorf("%s 违反规则「%s」：导入 %s", path, r.name, importPath)
						}
					}
				}
				return nil
			})
			if err != nil {
				t.Fatalf("扫描 %s: %v", dir, err)
			}
		}
	}
}
