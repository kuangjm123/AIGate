package settings

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
)

type Role string

const (
	RoleControl Role = "control"
	RoleGateway Role = "gateway"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

type Settings struct {
	Role          Role
	ListenAddr    string
	DatabaseURL   string
	RedisURL      string
	Env           string
	JWTSecret     string
	ConsoleOrigin string
}

// Load 按 flag > 环境变量 > 默认值的顺序读取配置。
func Load(args []string) (Settings, error) {
	fs := flag.NewFlagSet("hub", flag.ContinueOnError)
	role := fs.String("role", envOr("HUB_ROLE", string(RoleControl)), "进程角色：control（控制面）或 gateway（数据面）")
	listen := fs.String("listen", envOr("HUB_LISTEN_ADDR", ":8080"), "监听地址")
	dbURL := fs.String("database-url", os.Getenv("HUB_DATABASE_URL"), "PostgreSQL 连接串")
	redisURL := fs.String("redis-url", os.Getenv("HUB_REDIS_URL"), "Redis 地址（可选，多副本限流用）")
	env := fs.String("env", envOr("HUB_ENV", EnvDevelopment), "运行环境：development 或 production")
	jwtSecret := fs.String("jwt-secret", os.Getenv("HUB_JWT_SECRET"), "JWT 签名密钥")
	consoleOrigin := fs.String("console-origin", envOr("HUB_CONSOLE_ORIGIN", "http://localhost:5173"), "控制台来源，用于 Cookie 会话的 Origin 校验和邀请链接")

	if err := fs.Parse(args); err != nil {
		return Settings{}, err
	}

	s := Settings{
		Role:          Role(*role),
		ListenAddr:    *listen,
		DatabaseURL:   *dbURL,
		RedisURL:      *redisURL,
		Env:           *env,
		JWTSecret:     *jwtSecret,
		ConsoleOrigin: *consoleOrigin,
	}
	if err := s.Validate(); err != nil {
		return Settings{}, err
	}
	if s.JWTSecret == "" {
		secret, err := randomSecret()
		if err != nil {
			return Settings{}, fmt.Errorf("生成 JWT 密钥: %w", err)
		}
		s.JWTSecret = secret
		slog.Warn("未配置 HUB_JWT_SECRET，已生成临时密钥；重启后已签发的令牌失效")
	}
	return s, nil
}

func (s Settings) Validate() error {
	switch s.Role {
	case RoleControl, RoleGateway:
	default:
		return fmt.Errorf("无效的 role %q，应为 control 或 gateway", s.Role)
	}
	if s.ListenAddr == "" {
		return errors.New("监听地址不能为空")
	}
	if s.DatabaseURL == "" {
		return errors.New("必须配置 HUB_DATABASE_URL 或 --database-url")
	}
	switch s.Env {
	case EnvDevelopment, EnvProduction:
	default:
		return fmt.Errorf("无效的 env %q，应为 development 或 production", s.Env)
	}
	if s.Env == EnvProduction && s.JWTSecret == "" {
		return errors.New("生产环境必须配置 HUB_JWT_SECRET")
	}
	return nil
}

// DevAutoVerify 开发环境注册即视为邮箱已验证；生产必须先验证邮箱。
func (s Settings) DevAutoVerify() bool {
	return s.Env != EnvProduction
}

// SecureCookies 生产环境的控制台 Cookie 必须带 Secure。
func (s Settings) SecureCookies() bool {
	return s.Env == EnvProduction
}

func randomSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
