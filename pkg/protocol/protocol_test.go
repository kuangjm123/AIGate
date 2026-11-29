package protocol

import (
	"errors"
	"testing"
)

func TestCheckAllowsNativePassthroughOnly(t *testing.T) {
	if err := Check(AnthropicMessages, AnthropicMessages, FeatureTools); err != nil {
		t.Fatalf("native passthrough rejected: %v", err)
	}
	err := Check(AnthropicMessages, OpenAIChat, FeatureText)
	if !errors.Is(err, ErrUnsupportedConversion) {
		t.Fatalf("cross-protocol error = %v, want ErrUnsupportedConversion", err)
	}
}

func TestCheckRejectsUnknownProtocol(t *testing.T) {
	if err := Check("bogus", OpenAIChat); !errors.Is(err, ErrUnsupportedConversion) {
		t.Fatalf("error = %v", err)
	}
}

func TestParseModelRef(t *testing.T) {
	tests := []struct {
		in      string
		want    ModelRef
		wantErr bool
	}{
		{"central/smart", ModelRef{NamespaceCentral, "smart"}, false},
		{"local/claude-sonnet", ModelRef{NamespaceLocal, "claude-sonnet"}, false},
		{"smart", ModelRef{}, true},
		{"remote/smart", ModelRef{}, true},
		{"central/", ModelRef{}, true},
		{"central/a/b", ModelRef{}, true},
		{"central/has space", ModelRef{}, true},
	}
	for _, tt := range tests {
		got, err := ParseModelRef(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseModelRef(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if err == nil && got != tt.want {
			t.Errorf("ParseModelRef(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
		if err != nil && !errors.Is(err, ErrInvalidModelRef) {
			t.Errorf("ParseModelRef(%q) error %v does not wrap ErrInvalidModelRef", tt.in, err)
		}
	}
}

func TestModelRefRoundTrip(t *testing.T) {
	ref, err := ParseModelRef("central/fast")
	if err != nil {
		t.Fatal(err)
	}
	if ref.String() != "central/fast" {
		t.Fatalf("String() = %q", ref.String())
	}
}
