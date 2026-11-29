// Package keychain 封装操作系统钥匙串（Windows Credential Manager、macOS Keychain、
// Linux Secret Service），用于保存 refresh token。Agent 配置文件和前端都不接触它。
package keychain

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// ServiceName 是所有条目的统一服务名。
const ServiceName = "aigate-agent"

var ErrNotFound = errors.New("keychain: item not found")

// ProviderAccount 返回供应商 API Key 在钥匙串中的条目名。
func ProviderAccount(id string) string {
	return "provider/" + id
}

// Store 允许测试注入假实现。
type Store interface {
	Set(account, secret string) error
	Get(account string) (string, error)
	Delete(account string) error
}

// OSStore 使用系统钥匙串。
type OSStore struct{}

func (OSStore) Set(account, secret string) error {
	return keyring.Set(ServiceName, account, secret)
}

func (OSStore) Get(account string) (string, error) {
	secret, err := keyring.Get(ServiceName, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return secret, err
}

func (OSStore) Delete(account string) error {
	err := keyring.Delete(ServiceName, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
