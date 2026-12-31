package server

import (
	"fmt"
	"io/fs"
	"net/http"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

func TestDiskErrorsAreNotTheConnection(t *testing.T) {
	cases := map[syscall.Errno]string{syscall.ENOSPC: "disk space", syscall.EACCES: "did not allow"}
	if runtime.GOOS == "windows" { // its own numbers
		cases = map[syscall.Errno]string{112: "disk space", 5: "did not allow", 32: "did not allow"}
	}
	for errno, want := range cases {
		if got := explain(fmt.Errorf("x: %w", &fs.PathError{Op: "write", Path: "a", Err: errno})); !strings.Contains(got, want) {
			t.Errorf("%d: %s", errno, got)
		}
	}
	if got := explain(fmt.Errorf("%w: %w", install.ErrConnection, syscall.Errno(10054))); !strings.Contains(got, "connection") {
		t.Error(got)
	}
}

func TestNothingBeginsDuringASelfUpdate(t *testing.T) {
	tool := catalog.Item{ID: "tool", Name: "Tool"}
	store := install.New(t.TempDir())
	s := New(Config{Version: "dev", Host: "127.0.0.1:1", Items: []catalog.Item{tool}, Store: store, Finder: release.New(""), Sets: &install.Sets{Store: store}})
	if err := s.begin(self, nil); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/items/tool/install", "/api/items/tool/remove", "/api/sets/a/b/install"} {
		if w := ask(s, "POST", "127.0.0.1:1", path, s.key); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "updating itself") {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	delete(s.jobs, self.ID)
	if err := s.begin(tool, nil); err != nil {
		t.Fatal(err)
	}
	if s.begin(self, nil) == nil {
		t.Error("updates itself while something is installed")
	}
}
