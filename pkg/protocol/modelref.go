package protocol

import (
	"errors"
	"fmt"
	"strings"
)

type Namespace string

const (
	// NamespaceCentral 表示 Hub 管理的模型别名，形如 central/smart。
	NamespaceCentral Namespace = "central"
	// NamespaceLocal 表示本机订阅模型，形如 local/claude-sonnet。两个命名空间互不覆盖。
	NamespaceLocal Namespace = "local"
)

var ErrInvalidModelRef = errors.New("invalid model reference")

type ModelRef struct {
	Namespace Namespace
	Name      string
}

func ParseModelRef(s string) (ModelRef, error) {
	ns, name, ok := strings.Cut(s, "/")
	if !ok {
		return ModelRef{}, fmt.Errorf("%w: %q 缺少命名空间前缀（central/ 或 local/）", ErrInvalidModelRef, s)
	}

	ref := ModelRef{Namespace: Namespace(ns), Name: name}
	switch ref.Namespace {
	case NamespaceCentral, NamespaceLocal:
	default:
		return ModelRef{}, fmt.Errorf("%w: 未知命名空间 %q", ErrInvalidModelRef, ns)
	}
	if name == "" || strings.ContainsAny(name, " \t\r\n/") {
		return ModelRef{}, fmt.Errorf("%w: 模型名 %q 无效", ErrInvalidModelRef, name)
	}
	return ref, nil
}

func (r ModelRef) String() string {
	return string(r.Namespace) + "/" + r.Name
}
