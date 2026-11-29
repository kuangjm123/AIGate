package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"solo default", Default(ModeSolo), false},
		{"solo with hub url", Config{Mode: ModeSolo, LocalEdgePort: 4319, HubURL: "https://hub.example.com"}, true},
		{"team with hub url", Config{Mode: ModeTeam, LocalEdgePort: 4319, HubURL: "https://hub.example.com"}, false},
		{"team without hub url", Default(ModeTeam), true},
		{"team with bad scheme", Config{Mode: ModeTeam, LocalEdgePort: 4319, HubURL: "ftp://hub"}, true},
		{"unknown mode", Config{Mode: "enterprise", LocalEdgePort: 4319}, true},
		{"port zero", Config{Mode: ModeSolo, LocalEdgePort: 0}, true},
		{"port too large", Config{Mode: ModeSolo, LocalEdgePort: 70000}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "agent.json")
	want := Config{Mode: ModeTeam, LocalEdgePort: 4400, HubURL: "https://hub.example.com"}

	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSaveRejectsInvalidConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.json")
	if err := Save(path, Config{Mode: ModeTeam, LocalEdgePort: 4319}); err == nil {
		t.Fatal("expected validation error")
	}
}
