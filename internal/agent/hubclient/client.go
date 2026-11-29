// Package hubclient 是 Agent 端访问 Hub 控制面 API 的客户端。
// 只依赖标准库和平台层，不导入 internal/hub 或 internal/gateway。
package hubclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type User struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	EmailVerified bool   `json:"emailVerified"`
}

type Session struct {
	User         User      `json:"user"`
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

// APIError 表示 Hub 返回的结构化错误。
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("Hub 返回 %d（%s）", e.Status, e.Code)
}

type Client struct {
	baseURL string
	http    *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) Register(ctx context.Context, email, password, name string) (Session, error) {
	return c.sessionCall(ctx, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    email,
		"password": password,
		"name":     name,
	})
}

func (c *Client) Login(ctx context.Context, email, password string) (Session, error) {
	return c.sessionCall(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	})
}

// Refresh 用 refresh token 换一对新令牌。旧 token 随即失效。
func (c *Client) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	return c.sessionCall(ctx, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refreshToken": refreshToken,
	})
}

// Logout 吊销 refresh token 所属的会话链。未知 token 也视为成功。
func (c *Client) Logout(ctx context.Context, refreshToken string) error {
	status, data, err := c.request(ctx, http.MethodPost, "/api/v1/auth/logout", map[string]string{
		"refreshToken": refreshToken,
	}, "")
	if err != nil {
		return err
	}
	if status >= http.StatusBadRequest {
		return parseError(status, data)
	}
	return nil
}

// Me 用访问令牌读取当前用户。
func (c *Client) Me(ctx context.Context, accessToken string) (User, error) {
	status, data, err := c.request(ctx, http.MethodGet, "/api/v1/auth/me", nil, accessToken)
	if err != nil {
		return User{}, err
	}
	if status >= http.StatusBadRequest {
		return User{}, parseError(status, data)
	}

	var body struct {
		User User `json:"user"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return User{}, fmt.Errorf("解析 Hub 响应: %w", err)
	}
	return body.User, nil
}

func (c *Client) sessionCall(ctx context.Context, method, path string, body any) (Session, error) {
	status, data, err := c.request(ctx, method, path, body, "")
	if err != nil {
		return Session{}, err
	}
	if status >= http.StatusBadRequest {
		return Session{}, parseError(status, data)
	}

	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, fmt.Errorf("解析 Hub 响应: %w", err)
	}
	if session.AccessToken == "" || session.RefreshToken == "" {
		return Session{}, errors.New("Hub 响应缺少令牌")
	}
	return session, nil
}

func (c *Client) request(ctx context.Context, method, path string, body any, bearer string) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("连接 Hub 失败: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("读取 Hub 响应: %w", err)
	}
	return resp.StatusCode, data, nil
}

func parseError(status int, data []byte) error {
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &body); err == nil && body.Error.Code != "" {
		return &APIError{Status: status, Code: body.Error.Code, Message: body.Error.Message}
	}
	return &APIError{Status: status, Code: "http_error", Message: fmt.Sprintf("Hub 返回 %d", status)}
}
