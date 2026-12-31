package install

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/release"
)

var item = catalog.Item{ID: "demo", Exe: "demo.exe"}

func zipped(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	z.Close()
	return b.Bytes()
}

func serve(t *testing.T, version string, b []byte) release.Release {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(b) }))
	t.Cleanup(s.Close)
	h := sha256.Sum256(b)
	return release.Release{Version: version, URL: s.URL, SHA256: hex.EncodeToString(h[:])}
}

func onlyApp(t *testing.T, s *Store, want string) {
	t.Helper()
	es, _ := os.ReadDir(s.Dir)
	if len(es) != 1 {
		t.Fatalf("left behind: %v", es)
	}
	b, _ := os.ReadFile(filepath.Join(s.Path(item), item.Exe))
	if string(b) != want {
		t.Fatalf("exe is %q, want %q", b, want)
	}
}

func TestInstallUpdateRemove(t *testing.T) {
	s := New(t.TempDir())
	ctx := context.Background()
	if s.Get(item) != nil {
		t.Fatal("installed already")
	}
	if err := s.Install(ctx, item, serve(t, "v1", zipped(t, map[string]string{"demo.exe": "one", "old.txt": "x"})), nil); err != nil {
		t.Fatal(err)
	}
	onlyApp(t, s, "one")
	if err := s.Install(ctx, item, serve(t, "v2", zipped(t, map[string]string{"demo.exe": "two"})), nil); err != nil {
		t.Fatal(err)
	}
	onlyApp(t, s, "two")
	if in := s.Get(item); in == nil || in.Version != "v2" {
		t.Fatalf("%+v", in)
	}
	if _, err := os.Stat(filepath.Join(s.Path(item), "old.txt")); !os.IsNotExist(err) {
		t.Fatal("the old version's file stayed")
	}
	if err := s.Remove(item); err != nil {
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(s.Dir); len(es) != 0 {
		t.Fatalf("left behind: %v", es)
	}
}

func TestBadDownloadsKeepTheInstalledCopy(t *testing.T) {
	s := New(t.TempDir())
	ctx := context.Background()
	if err := s.Install(ctx, item, serve(t, "v1", zipped(t, map[string]string{"demo.exe": "one"})), nil); err != nil {
		t.Fatal(err)
	}
	wrong := serve(t, "v2", zipped(t, map[string]string{"demo.exe": "two"}))
	wrong.SHA256 = item.ID
	bad := map[string]release.Release{
		"checksum":  wrong,
		"traversal": serve(t, "v2", zipped(t, map[string]string{"demo.exe": "two", "../../evil.txt": "x"})),
		"no exe":    serve(t, "v2", zipped(t, map[string]string{"readme.txt": "x"})),
		"not a zip": serve(t, "v2", []byte("hello")),
	}
	for name, r := range bad {
		if err := s.Install(ctx, item, r, nil); err == nil {
			t.Errorf("%s: installed", name)
		}
		onlyApp(t, s, "one")
	}
}

func TestRedirectDropsToken(t *testing.T) {
	b := zipped(t, map[string]string{"demo.exe": "one"})
	r := serve(t, "v1", b)
	var first, second string
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/signed" {
			second = q.Header.Get("Authorization")
			w.Write(b)
			return
		}
		first = q.Header.Get("Authorization")
		http.Redirect(w, q, "/signed", http.StatusFound)
	}))
	defer files.Close()
	r.URL, r.Token = files.URL+"/file", "tok"
	if err := New(t.TempDir()).Install(context.Background(), item, r, nil); err != nil {
		t.Fatal(err)
	}
	if first != "Bearer tok" || second != "" {
		t.Fatalf("first %q, second %q", first, second)
	}
}

func TestClean(t *testing.T) {
	s := New(t.TempDir())
	stale, recent := filepath.Join(s.Dir, ".new-1"), filepath.Join(s.Dir, ".new-2")
	os.Mkdir(stale, 0o755)
	os.Mkdir(recent, 0o755)
	old := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	s.Clean()
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("the stale folder stayed")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Error("a folder in use was deleted")
	}
}
