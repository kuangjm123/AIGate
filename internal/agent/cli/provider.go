package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func runProvider(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintln(stdout, "用法: agent provider <add|list|remove> [参数]")
		return nil
	}

	switch args[0] {
	case "add":
		return providerAdd(args[1:], stdout, stderr)
	case "list", "ls":
		return providerList(stdout)
	case "remove", "rm":
		return providerRemove(args[1:], stdout)
	default:
		return fmt.Errorf("未知 provider 子命令 %q", args[0])
	}
}

func providerAdd(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: agent provider add <id> --base-url URL --model MODEL")
	}
	id := args[0]

	fs := flag.NewFlagSet("provider add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var models stringList
	baseURL := fs.String("base-url", "", "供应商 API 根地址，例如 https://api.deepseek.com")
	name := fs.String("name", "", "显示名称，默认使用 id")
	protocol := fs.String("protocol", string(config.ProtocolOpenAIResponses), "协议：openai_responses|openai_chat|anthropic_messages")
	keyFromStdin := fs.Bool("api-key-stdin", false, "从标准输入读取 API Key")
	fs.Var(&models, "model", "模型 id，可重复")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	if strings.TrimSpace(*baseURL) == "" {
		return fmt.Errorf("必须提供 --base-url")
	}
	if len(models) == 0 {
		return fmt.Errorf("至少提供一个 --model")
	}
	if !config.Protocol(*protocol).Valid() {
		return fmt.Errorf("不支持的 protocol %q", *protocol)
	}

	var key string
	var err error
	if *keyFromStdin {
		data, readErr := io.ReadAll(os.Stdin)
		if readErr != nil {
			return readErr
		}
		key = strings.TrimSpace(string(data))
	} else {
		key, err = readAPIKey(os.Stdin, stderr)
		if err != nil {
			return err
		}
	}
	if key == "" {
		return fmt.Errorf("API Key 不能为空")
	}

	c, path, err := loadConfig()
	if err != nil {
		return err
	}
	p := config.Provider{
		ID:       id,
		Name:     *name,
		BaseURL:  config.NormalizeBaseURL(*baseURL),
		Protocol: config.Protocol(*protocol),
		Models:   models,
	}
	if p.Name == "" {
		p.Name = id
	}
	if err := c.UpsertProvider(p); err != nil {
		return err
	}
	if c.ActiveProvider == "" {
		c.ActiveProvider = id
	}
	if err := config.Save(path, c); err != nil {
		return err
	}
	if err := (keychain.OSStore{}).Set(keychain.ProviderAccount(id), key); err != nil {
		return fmt.Errorf("写入系统钥匙串失败: %w", err)
	}

	fmt.Fprintf(stdout, "已添加供应商 %s（%s），API Key 已存入系统钥匙串。\n", id, p.BaseURL)
	return nil
}

func providerList(stdout io.Writer) error {
	c, _, err := loadConfig()
	if err != nil {
		return err
	}
	printProviders(stdout, c, keychain.OSStore{})
	return nil
}

func providerRemove(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: agent provider remove <id>")
	}
	id := args[0]
	c, path, err := loadConfig()
	if err != nil {
		return err
	}
	if !c.RemoveProvider(id) {
		return fmt.Errorf("供应商 %q 不存在", id)
	}
	if err := config.Save(path, c); err != nil {
		return err
	}
	if err := (keychain.OSStore{}).Delete(keychain.ProviderAccount(id)); err != nil {
		return fmt.Errorf("删除钥匙串条目失败: %w", err)
	}
	fmt.Fprintf(stdout, "已删除供应商 %s。\n", id)
	return nil
}
