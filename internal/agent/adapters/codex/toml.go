package codex

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrInlineModelProviders 表示用户的 config.toml 用内联表定义 model_providers，
// 这种情况下不能用行级编辑安全地插入 [model_providers.aigate]。
var ErrInlineModelProviders = errors.New("config.toml 使用了内联 model_providers，请改为表形式后再接入")

var (
	tableHeader = regexp.MustCompile(`^\s*\[`)
	topKeyLine  = regexp.MustCompile(`^(\s*)([A-Za-z0-9_-]+)(\s*=\s*)(.*)$`)
)

func providerHeader(table string) *regexp.Regexp {
	return regexp.MustCompile(`^\s*\[\s*` + regexp.QuoteMeta(table) + `\s*\]\s*(?:#.*)?$`)
}

// setTopString 设置顶层字符串键，保留注释、空行和其它表。
func setTopString(src, key, value string) string {
	lines := strings.Split(src, "\n")
	firstTable := len(lines)
	idx := -1

	for i, line := range lines {
		if tableHeader.MatchString(line) {
			firstTable = i
			break
		}
		if idx < 0 && topKey(line) == key {
			idx = i
		}
	}

	if idx >= 0 {
		lines[idx] = replaceValue(lines[idx], value)
		return strings.Join(lines, "\n")
	}

	insert := key + " = " + quote(value)
	if firstTable == len(lines) {
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		lines = append(lines, insert)
		return strings.Join(lines, "\n")
	}

	block := []string{insert}
	if firstTable == 0 || strings.TrimSpace(lines[firstTable-1]) != "" {
		block = append(block, "")
	}
	lines = append(lines[:firstTable], append(block, lines[firstTable:]...)...)
	return strings.Join(lines, "\n")
}

// removeTopKey 删除顶层键及其整行。
func removeTopKey(src, key string) string {
	lines := strings.Split(src, "\n")
	out := lines[:0]
	inTable := false
	for _, line := range lines {
		if tableHeader.MatchString(line) {
			inTable = true
		}
		if !inTable && topKey(line) == key {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// setTableString 设置 [table] 下的字符串键；表不存在时追加到文件末尾。
func setTableString(src, table, key, value string) (string, error) {
	if hasInlineModelProviders(src) {
		return "", ErrInlineModelProviders
	}

	header := providerHeader(table)
	lines := strings.Split(src, "\n")
	start := -1
	for i, line := range lines {
		if header.MatchString(line) {
			start = i
			break
		}
	}

	if start < 0 {
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		lines = append(lines, "["+table+"]", key+" = "+quote(value))
		return strings.Join(lines, "\n"), nil
	}

	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if tableHeader.MatchString(lines[i]) {
			end = i
			break
		}
	}

	for i := start + 1; i < end; i++ {
		if topKey(lines[i]) == key {
			lines[i] = replaceValue(lines[i], value)
			return strings.Join(lines, "\n"), nil
		}
	}

	insert := key + " = " + quote(value)
	lines = append(lines[:end], append([]string{insert}, lines[end:]...)...)
	return strings.Join(lines, "\n"), nil
}

func hasInlineModelProviders(src string) bool {
	lines := strings.Split(src, "\n")
	inTable := false
	table := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if tableHeader.MatchString(line) {
			inTable = true
			table = trimmed
			continue
		}
		if !inTable {
			if topKey(line) == "model_providers" {
				return true
			}
			continue
		}
		if strings.HasPrefix(table, "[model_providers]") {
			if strings.HasPrefix(strings.TrimSpace(line), "aigate") && strings.Contains(line, "{") {
				return true
			}
		}
	}
	return false
}

func topKey(line string) string {
	m := topKeyLine.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	return m[2]
}

// replaceValue 只替换等号右侧的值，保留缩进和行尾注释。
func replaceValue(line, value string) string {
	eq := strings.Index(line, "=")
	if eq < 0 {
		return line
	}
	rest := line[eq+1:]
	comment := ""
	if i := commentIndex(rest); i >= 0 {
		comment = strings.TrimSpace(rest[i:])
		rest = rest[:i]
	}
	lead := rest[:len(rest)-len(strings.TrimLeft(rest, " \t"))]
	tail := ""
	if comment != "" {
		tail = " " + comment
	}
	return line[:eq+1] + lead + quote(value) + tail
}

// commentIndex 返回字符串中不在引号内的 '#' 位置。
func commentIndex(s string) int {
	var inBasic, inLiteral, escape bool
	for i, r := range s {
		switch {
		case escape:
			escape = false
		case inBasic:
			if r == '\\' {
				escape = true
			} else if r == '"' {
				inBasic = false
			}
		case inLiteral:
			if r == '\'' {
				inLiteral = false
			}
		default:
			switch r {
			case '"':
				inBasic = true
			case '\'':
				inLiteral = true
			case '#':
				return i
			}
		}
	}
	return -1
}

func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(fmt.Sprintf(`\u%04X`, r))
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// normalizeNewlines 把编辑结果还原为原文件的换行风格。
func normalizeNewlines(original, edited string) string {
	if strings.Contains(original, "\r\n") {
		return strings.ReplaceAll(strings.ReplaceAll(edited, "\r\n", "\n"), "\n", "\r\n")
	}
	return strings.ReplaceAll(edited, "\r\n", "\n")
}
