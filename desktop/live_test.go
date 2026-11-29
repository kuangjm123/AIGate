package main

import (
	"os"
	"testing"

	"github.com/kuangjm123/AIGate/internal/agent/hubclient"
)

// 可选的端到端测试：设置 HUB_URL 指向真实 Hub 后运行，默认跳过。
// 依赖已存在的测试账号，密码为 a-long-enough-password。
func TestLiveHubLogin(t *testing.T) {
	url := os.Getenv("HUB_URL")
	if url == "" {
		t.Skip("未设置 HUB_URL，跳过真实 Hub 测试")
	}

	app := NewApp()
	app.keychain = newFakeKeychain()
	app.client = hubclient.New(url)
	t.Setenv("HUB_URL", url)

	user, err := app.Login("zs@corp.com", "a-long-enough-password")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if user.Email != "zs@corp.com" {
		t.Fatalf("user = %+v", user)
	}
}
