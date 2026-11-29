package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoArgsPrintsUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run(nil, &out, &errOut); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, c := range commands {
		if !strings.Contains(out.String(), c.name) {
			t.Errorf("usage 缺少命令 %q", c.name)
		}
	}
}

func TestUnknownCommandExitsWithUsageError(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"nope"}, &out, &errOut); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "未知命令") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(out.String(), Version) {
		t.Fatalf("stdout = %q", out.String())
	}
}

func TestFindDesktopDirFromRepoSubfolders(t *testing.T) {
	root := t.TempDir()
	desktop := filepath.Join(root, "desktop")
	if err := os.MkdirAll(desktop, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(desktop, desktopMarker), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmdAgent := filepath.Join(root, "cmd", "agent")
	if err := os.MkdirAll(cmdAgent, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, wd := range []string{root, cmdAgent, desktop} {
		t.Run(wd, func(t *testing.T) {
			t.Chdir(wd)
			got, err := findDesktopDir()
			if err != nil {
				t.Fatalf("findDesktopDir: %v", err)
			}
			if got != desktop {
				t.Fatalf("findDesktopDir = %q, want %q", got, desktop)
			}
		})
	}
}

func TestUIOutsideRepoFails(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	if code := Run([]string{"ui"}, &out, &errOut); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "desktop/wails.json") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestStubCommandsReportNotImplemented(t *testing.T) {
	stubs := []string{"pair", "doctor", "agents", "apply", "rollback", "update", "logout"}
	for _, name := range stubs {
		var out, errOut bytes.Buffer
		if code := Run([]string{name}, &out, &errOut); code != 1 {
			t.Errorf("%s: exit = %d, want 1", name, code)
		}
		if !strings.Contains(errOut.String(), ErrNotImplemented.Error()) {
			t.Errorf("%s: stderr = %q", name, errOut.String())
		}
	}
}
