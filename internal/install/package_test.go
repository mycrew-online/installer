package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mycrew-online/installer/internal/catalog"
)

var livery = catalog.Item{ID: "livery", Community: "my-livery"}

func TestSimulatorPackage(t *testing.T) {
	packages := t.TempDir()
	community := filepath.Join(packages, "Community")
	theirs := filepath.Join(community, "someone-elses")
	os.MkdirAll(theirs, 0o755)
	running := false
	s := New(filepath.Join(t.TempDir(), "apps"))
	s.Community = func() (string, error) { return community, nil }
	s.SimRunning = func() bool { return running }
	ctx := context.Background()
	// With the backslashes some Windows tools write, folders included.
	files := func(v string) map[string]string {
		return map[string]string{`my-livery\manifest.json`: v, `my-livery\layout.json`: "{}", `my-livery\SimObjects\`: "", `my-livery\SimObjects\a.cfg`: "x", `other\evil.txt`: "x"}
	}
	clean := func() {
		t.Helper()
		if es, _ := os.ReadDir(packages); len(es) != 1 {
			t.Fatalf("left behind beside Community: %v", es)
		}
		if _, err := os.Stat(theirs); err != nil {
			t.Fatal("another package was touched")
		}
	}

	running = true
	if err := s.Install(ctx, livery, serve(t, "1", zipped(t, files("one"))), nil); err == nil {
		t.Fatal("installed with the simulator running")
	}
	running = false
	if err := s.Install(ctx, livery, serve(t, "1", zipped(t, files("one"))), nil); err != nil {
		t.Fatal(err)
	}
	clean()
	if es, _ := os.ReadDir(community); len(es) != 2 {
		t.Fatalf("Community has %v", es)
	}
	if _, err := os.Stat(filepath.Join(community, "my-livery", "SimObjects", "a.cfg")); err != nil {
		t.Fatal(err)
	}
	if err := s.Install(ctx, livery, serve(t, "2", zipped(t, files("two"))), nil); err != nil {
		t.Fatal(err)
	}
	if in := s.Get(livery); in == nil || in.Version != "2" {
		t.Fatalf("%+v", in)
	}
	if err := s.Install(ctx, livery, serve(t, "3", zipped(t, map[string]string{"my-livery/manifest.json": "x"})), nil); err == nil || s.Get(livery).Version != "2" {
		t.Fatal("a package without a layout replaced the installed one")
	}
	running = true
	if err := s.Remove(livery); err == nil || s.Get(livery) == nil {
		t.Fatal("removed with the simulator running")
	}
	running = false
	if err := s.Remove(livery); err != nil {
		t.Fatal(err)
	}
	clean()
	if _, err := os.Stat(filepath.Join(community, "my-livery")); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
}

func TestPackageAddedByHandIsLeftAlone(t *testing.T) {
	community := filepath.Join(t.TempDir(), "Community")
	mine := filepath.Join(community, "my-livery", "manifest.json")
	os.MkdirAll(filepath.Dir(mine), 0o755)
	os.WriteFile(mine, []byte("by hand"), 0o644)
	s := New(t.TempDir())
	s.Community = func() (string, error) { return community, nil }
	s.SimRunning = func() bool { return false }
	r := serve(t, "1", zipped(t, map[string]string{"my-livery/manifest.json": "x", "my-livery/layout.json": "x"}))
	if s.Install(context.Background(), livery, r, nil) == nil || s.Remove(livery) == nil {
		t.Fatal("a package added by hand was changed")
	}
	if b, _ := os.ReadFile(mine); string(b) != "by hand" {
		t.Fatalf("now %q", b)
	}
	s.Community = func() (string, error) { return "", errors.New("no simulator") }
	if s.Install(context.Background(), livery, r, nil) == nil || s.Get(livery) != nil {
		t.Fatal("installed without a simulator")
	}
}
