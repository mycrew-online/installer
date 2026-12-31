//go:build windows

package install

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/release"
)

func TestBesideFollowsJunctions(t *testing.T) {
	dir, err := realPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "real", "Community"), 0o755)
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(dir, "Community"), filepath.Join(dir, "real", "Community")).CombinedOutput(); err != nil {
		t.Fatal(string(b), err)
	}
	if got, err := beside(filepath.Join(dir, "Community")); err != nil || !strings.EqualFold(got, filepath.Join(dir, "real")) {
		t.Fatal(got, err)
	}
}

func TestRenameWaitsForAHeldFile(t *testing.T) {
	from := filepath.Join(t.TempDir(), "a")
	os.WriteFile(from, nil, 0o644)
	name, _ := syscall.UTF16PtrFromString(from)
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, func() { syscall.CloseHandle(h) })
	if err := rename(from, from+"b"); err != nil {
		t.Fatal(err)
	}
}

func TestCancelKeepsWhatWasThere(t *testing.T) {
	begun, stop := make(chan bool), make(chan bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		close(begun)
		<-stop
	}))
	defer srv.Close()
	defer close(stop)
	s := New(t.TempDir())
	it := catalog.Item{ID: "tool", Exe: "tool.exe"}
	os.MkdirAll(s.Path(it), 0o755)
	os.WriteFile(filepath.Join(s.Path(it), record), []byte(`{"version":"v1"}`), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-begun; cancel() }()
	if err := s.Install(ctx, it, release.Release{URL: srv.URL, SHA256: "x"}, nil); err == nil {
		t.Fatal("installed")
	}
	if in := s.Get(it); in == nil || in.Version != "v1" {
		t.Fatal(in)
	}
	if left, _ := filepath.Glob(filepath.Join(s.Dir, ".new-*")); len(left) > 0 {
		t.Fatal(left)
	}
}

// A livery whose change was cut short, or that the catalogue no longer has, can
// still be removed.
func TestInstalledLiveryWithoutCatalogue(t *testing.T) {
	community := t.TempDir()
	dir := filepath.Join(community, "old-set")
	os.MkdirAll(filepath.Join(dir, "SimObjects"), 0o755)
	os.WriteFile(filepath.Join(dir, "SimObjects", "a.cfg"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(dir, setManifest), []byte(`{"title":"Old"}`), 0o644)
	b, _ := json.Marshal(setRecord{Items: map[string]setItem{"gone": {Files: []string{"SimObjects/a.cfg", "SimObjects/never-arrived.cfg"}}}})
	os.WriteFile(filepath.Join(dir, setState), b, 0o644)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	store := New(t.TempDir())
	store.Community, store.SimRunning = func() (string, error) { return community, nil }, func() bool { return false }
	s := &Sets{Store: store, URL: srv.URL, Explain: func(err error) string { return err.Error() }}
	until := func(what string, ok func(SetsView) bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if ok(s.View()) {
				return
			}
		}
		t.Fatalf("not %s: %+v", what, s.View())
	}
	until("listed", func(v SetsView) bool {
		return len(v.Sets) == 1 && len(v.Sets[0].Items) == 1 && v.Sets[0].Items[0].Installed
	})
	if err := s.Do("old-set", "gone", false); err == nil {
		t.Fatal("installed something that is not published")
	}
	if err := s.Do("old-set", "gone", true); err != nil {
		t.Fatal(err)
	}
	until("removed", func(v SetsView) bool { return len(v.Sets) == 0 && !s.Busy() })
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("the folder is still there")
	}
}
