package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mycrew-online/installer/internal/catalog"
)

func TestAdoptPackage(t *testing.T) {
	community := t.TempDir()
	s := New(t.TempDir())
	running := false
	s.Community, s.SimRunning = func() (string, error) { return community, nil }, func() bool { return running }
	it := catalog.Item{ID: "livery", Name: "Livery", Community: "a-livery"}
	if s.Adopt(it) == nil {
		t.Fatal("took over what is not there")
	}
	os.Mkdir(s.Path(it), 0o755)
	os.WriteFile(filepath.Join(s.Path(it), "own.txt"), []byte("mine"), 0o644)
	if !errors.Is(s.Blocked(it), ErrByHand) {
		t.Fatal(s.Blocked(it))
	}
	running = true
	if s.Adopt(it) == nil {
		t.Fatal("while the simulator runs")
	}
	running = false
	if err := s.Adopt(it); err != nil {
		t.Fatal(err)
	}
	if in := s.Get(it); in == nil || in.Version != HandVersion || s.Blocked(it) != nil {
		t.Fatalf("%+v %v", in, s.Blocked(it))
	}
	if b, _ := os.ReadFile(filepath.Join(s.Path(it), "own.txt")); string(b) != "mine" {
		t.Fatal("a file was changed")
	}
	if s.Adopt(it) == nil {
		t.Fatal("twice")
	}
}

// Liveries of the catalogue move out of what was added by hand; the rest stays.
func TestAdoptSet(t *testing.T) {
	rec := setRecord{Items: map[string]setItem{handItem: {Files: []string{"SimObjects/A/a.cfg", "SimObjects/B/b.cfg"}}}}
	if got := fromHand(rec, []string{"simobjects/a/A.cfg", "SimObjects/A/new.cfg"}); strings.Join(got, ",") != "SimObjects/A/a.cfg" {
		t.Fatal(got)
	}
	if left := rec.Items[handItem].Files; len(left) != 1 || left[0] != "SimObjects/B/b.cfg" {
		t.Fatal(left)
	}
	fromHand(rec, []string{"SimObjects/B/b.cfg"})
	if _, ok := rec.Items[handItem]; ok {
		t.Fatal("an empty entry stays")
	}
}

func TestAdoptedSetIsReplacedOneByOne(t *testing.T) {
	w := newSets(t, map[string][]byte{"a": zipped(t, map[string]string{"SimObjects/A/a.cfg": "new"})})
	dir := filepath.Join(w.community, "my-set")
	for _, f := range []string{"SimObjects/A/a.cfg", "SimObjects/B/b.cfg", "layout.json"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
		os.WriteFile(filepath.Join(dir, f), []byte("own"), 0o644)
	}
	if v := w.View().Sets[0]; !v.ByHand {
		t.Fatalf("%+v", v)
	}
	if err := w.Adopt("my-set"); err != nil {
		t.Fatal(err)
	}
	if v := w.View().Sets[0]; v.ByHand || v.Blocked != "" || len(v.Items) != 2 {
		t.Fatalf("%+v", v)
	}
	read := func(f string) string { b, _ := os.ReadFile(filepath.Join(dir, f)); return string(b) }
	if e := w.do(t, "a", false); e != "" || read("SimObjects/A/a.cfg") != "new" || read("SimObjects/B/b.cfg") != "own" {
		t.Fatal(e, read("SimObjects/A/a.cfg"), read("SimObjects/B/b.cfg"))
	}
	if e := w.do(t, handItem, true); e != "" || read("SimObjects/A/a.cfg") != "new" || read("SimObjects/B/b.cfg") != "" {
		t.Fatal(e, "the wrong files went")
	}
}

// A download that is the file itself, for another application to open.
func TestSingleFile(t *testing.T) {
	s := New(t.TempDir())
	it := catalog.Item{ID: "plugin", Name: "Plugin", Asset: "plugin-*.deck", OpensWith: "Deck", Files: []catalog.File{{Label: "Open in Deck", Name: "plugin.deck"}}}
	// It can be a zip inside; it is kept as it is.
	b := zipped(t, map[string]string{"a": "b"})
	if err := s.Install(context.Background(), it, serve(t, "v1", b), nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(s.Path(it), "plugin.deck")); string(got) != string(b) {
		t.Fatal("not the file that was downloaded")
	}
	if err := s.Remove(it); err != nil || s.Get(it) != nil {
		t.Fatal(err)
	}
}
