package usage

import (
	"errors"
	"testing"
)

func TestEventValidate(t *testing.T) {
	base := Event{TenantID: "ten_1", IdempotencyKey: "req_1"}

	hub := base
	hub.Source, hub.Trust = SourceHub, TrustVerified
	if err := hub.Validate(); err != nil {
		t.Fatalf("hub event rejected: %v", err)
	}

	local := base
	local.Source, local.Trust = SourceLocal, TrustSelfReported
	if err := local.Validate(); err != nil {
		t.Fatalf("local event rejected: %v", err)
	}

	forged := base
	forged.Source, forged.Trust = SourceLocal, TrustVerified
	if err := forged.Validate(); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("local+verified accepted: %v", err)
	}

	noTenant := hub
	noTenant.TenantID = ""
	if err := noTenant.Validate(); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("missing tenant accepted: %v", err)
	}

	noKey := hub
	noKey.IdempotencyKey = ""
	if err := noKey.Validate(); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("missing idempotency key accepted: %v", err)
	}
}
