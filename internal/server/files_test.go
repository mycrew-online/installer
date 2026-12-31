package server

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

func TestFilesAreHandedOver(t *testing.T) {
	const host = "127.0.0.1:1"
	it := catalog.Item{ID: "layouts", Name: "Layouts", OpensWith: "Deck", Files: []catalog.File{{Label: "Big", Name: "a (big).layout"}, {Label: "Small", Name: "b.layout"}}}
	store := install.New(t.TempDir())
	opened := ""
	s := New(Config{Version: "dev", Host: host, Items: []catalog.Item{it}, Store: store, Finder: release.New(""), OpenURL: func(u string) error { opened = u; return nil }})
	open := func(q string) int { return ask(s, "POST", host, "/api/items/layouts/open"+q, s.key).Code }
	if open("?file=0") != http.StatusConflict {
		t.Fatal("opened before it was installed")
	}
	os.MkdirAll(store.Path(it), 0o755)
	os.WriteFile(filepath.Join(store.Path(it), "installed.json"), []byte(`{"version":"v1"}`), 0o644)
	for _, q := range []string{"", "?file=2", "?file=-1", "?file=../x"} {
		if open(q) != http.StatusConflict || opened != "" {
			t.Errorf("%q opened %s", q, opened)
		}
	}
	if open("?file=0") != http.StatusAccepted || opened != filepath.Join(store.Path(it), "a (big).layout") {
		t.Fatal(opened)
	}
}
