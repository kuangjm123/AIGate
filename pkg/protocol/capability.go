package protocol

import (
	"errors"
	"fmt"
)

type Feature string

const (
	FeatureText      Feature = "text"
	FeatureTools     Feature = "tools"
	FeatureStreaming Feature = "streaming"
	FeatureReasoning Feature = "reasoning"
)

// ErrUnsupportedConversion 对应错误码 unsupported_conversion。
var ErrUnsupportedConversion = errors.New("unsupported_conversion")

type Conversion struct {
	From     Protocol
	To       Protocol
	Features []Feature
}

// allowedConversions 为空：MVP 只做原生直通，跨协议转换一律明确拒绝，不静默丢字段。
var allowedConversions = []Conversion{}

// Check 判断 from -> to 在给定功能集合下是否允许。同协议直通总是允许。
func Check(from, to Protocol, features ...Feature) error {
	if !from.Valid() || !to.Valid() {
		return fmt.Errorf("%w: 未知协议 %s -> %s", ErrUnsupportedConversion, from, to)
	}
	if from == to {
		return nil
	}
	for _, c := range allowedConversions {
		if c.From == from && c.To == to && containsAll(c.Features, features) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s -> %s", ErrUnsupportedConversion, from, to)
}

func containsAll(allowed, wanted []Feature) bool {
	set := make(map[Feature]bool, len(allowed))
	for _, f := range allowed {
		set[f] = true
	}
	for _, f := range wanted {
		if !set[f] {
			return false
		}
	}
	return true
}
