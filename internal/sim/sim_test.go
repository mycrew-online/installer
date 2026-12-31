package sim

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCommunity(t *testing.T) {
	roaming, local := t.TempDir(), t.TempDir()
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", local)
	if _, err := Community(); err != ErrNotFound {
		t.Fatalf("nothing installed: %v", err)
	}
	add := func(cfg string, at time.Time) string {
		t.Helper()
		packages := filepath.Join(t.TempDir(), "My Packages")
		os.MkdirAll(filepath.Join(packages, "Community"), 0o755)
		os.MkdirAll(filepath.Dir(cfg), 0o755)
		if err := os.WriteFile(cfg, []byte("{Video\n}\r\nInstalledPackagesPath \""+packages+"\"\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(cfg, at, at)
		return filepath.Join(packages, "Community")
	}
	now := time.Now()
	steam := add(filepath.Join(roaming, "Microsoft Flight Simulator 2024", "UserCfg.opt"), now.Add(-time.Hour))
	if got, err := Community(); err != nil || got != steam {
		t.Fatalf("steam: %q %v", got, err)
	}
	store := add(filepath.Join(local, "Packages", "Microsoft.Limitless_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"), now)
	if got, _ := Community(); got != store {
		t.Fatalf("the one used last is %q, got %q", store, got)
	}
}
