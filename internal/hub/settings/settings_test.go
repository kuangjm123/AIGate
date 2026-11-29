package settings

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("HUB_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("HUB_ROLE", "")
	t.Setenv("HUB_LISTEN_ADDR", "")
	t.Setenv("HUB_ENV", "")
	t.Setenv("HUB_JWT_SECRET", "")

	s, err := Load(nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Role != RoleControl || s.ListenAddr != ":8080" {
		t.Fatalf("defaults = %+v", s)
	}
	if s.Env != EnvDevelopment || !s.DevAutoVerify() {
		t.Fatalf("env = %q, devAutoVerify = %v", s.Env, s.DevAutoVerify())
	}
	if s.JWTSecret == "" {
		t.Fatal("开发环境应生成临时 JWT 密钥")
	}
}

func TestFlagOverridesEnv(t *testing.T) {
	t.Setenv("HUB_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("HUB_ROLE", "control")

	s, err := Load([]string{"--role=gateway", "--listen=:9090"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Role != RoleGateway || s.ListenAddr != ":9090" {
		t.Fatalf("settings = %+v", s)
	}
}

func TestLoadRejectsUnknownRole(t *testing.T) {
	t.Setenv("HUB_DATABASE_URL", "postgres://localhost/test")

	if _, err := Load([]string{"--role=admin"}); err == nil {
		t.Fatal("expected error for unknown role")
	}
}

func TestLoadRequiresDatabase(t *testing.T) {
	t.Setenv("HUB_DATABASE_URL", "")

	if _, err := Load(nil); err == nil {
		t.Fatal("expected error when database url is missing")
	}
}

func TestProductionRequiresJWTSecret(t *testing.T) {
	t.Setenv("HUB_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("HUB_JWT_SECRET", "")

	if _, err := Load([]string{"--env=production"}); err == nil {
		t.Fatal("生产环境缺少密钥时应报错")
	}
}

func TestProductionDisablesAutoVerify(t *testing.T) {
	t.Setenv("HUB_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("HUB_JWT_SECRET", "production-secret")

	s, err := Load([]string{"--env=production"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.DevAutoVerify() {
		t.Fatal("生产环境不应自动验证邮箱")
	}
}
