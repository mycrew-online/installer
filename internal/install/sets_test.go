package install

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type setsWorld struct {
	*Sets
	community string
	running   bool
	zips      map[string][]byte
}

func newSets(t *testing.T, zips map[string][]byte) *setsWorld {
	w := &setsWorld{community: filepath.Join(t.TempDir(), "Community"), zips: zips}
	os.MkdirAll(filepath.Join(w.community, "plane-a"), 0o755)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if b, ok := w.zips[strings.TrimPrefix(r.URL.Path, "/")]; ok {
			rw.Write(b)
			return
		}
		var items []string
		for n, b := range w.zips {
			h := sha256.Sum256(b)
			items = append(items, fmt.Sprintf(`{"id":%q,"title":%q,"size":1,"unpacked":3,"sha256":%q,"url":%q}`, n, n, hex.EncodeToString(h[:]), n))
		}
		fmt.Fprintf(rw, `{"version":1,"packages":[{"folder":"my-set","title":"S","sim":"2024","requires":[{"name":"Plane","folders":["plane"]},{"name":"Gone","folders":["gone"]}],"manifest":{"title":"S"},"items":[%s]}]}`, strings.Join(items, ","))
	}))
	t.Cleanup(srv.Close)
	st := New(t.TempDir())
	st.Community = func() (string, error) { return w.community, nil }
	st.SimRunning = func() bool { return w.running }
	w.Sets = &Sets{Store: st, URL: srv.URL + "/catalog.json", Installed: folders, Explain: func(err error) string { return err.Error() }}
	w.reload(t)
	return w
}

func (w *setsWorld) reload(t *testing.T) {
	t.Helper()
	w.load()
	if w.err != nil {
		t.Fatal(w.err)
	}
}

// do makes a change and gives what went wrong with it.
func (w *setsWorld) do(t *testing.T, id string, remove bool) string {
	t.Helper()
	if err := w.Do("my-set", id, remove); err != nil {
		return err.Error()
	}
	for i := 0; w.Busy(); i++ {
		if i > 1000 {
			t.Fatal("never finished")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if es, _ := filepath.Glob(filepath.Join(filepath.Dir(w.community), packageWork+"*")); len(es) > 0 {
		t.Fatalf("left behind: %v", es)
	}
	return w.failed["my-set/"+id]
}

// layout is the files the simulator is told of, checked against the disk.
func (w *setsWorld) layout(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(w.community, "my-set")
	b, err := os.ReadFile(filepath.Join(dir, setLayout))
	if err != nil {
		return "none"
	}
	var l struct{ Content []struct{ Path string } }
	json.Unmarshal(b, &l)
	var out []string
	for _, e := range l.Content {
		if _, err := os.Stat(filepath.Join(dir, e.Path)); err != nil {
			t.Fatal(err)
		}
		out = append(out, filepath.Base(e.Path))
	}
	return strings.Join(out, " ")
}

func TestSets(t *testing.T) {
	zip := func(name, body string) []byte { return zipped(t, map[string]string{name: body}) }
	w := newSets(t, map[string][]byte{"a": zip("SimObjects/A/a.cfg", "aaa"), "b": zip("SimObjects/B/b.cfg", "bbb"), "script": zip("html_ui/x.js", "xxx"), "clash": zip("SimObjects/A/a.cfg", "ccc")})
	if v := w.View(); strings.Join(v.Sets[0].Missing, ",") != "Gone" || v.Checking {
		t.Fatalf("%+v", v)
	}
	for _, id := range []string{"a", "b"} {
		if e := w.do(t, id, false); e != "" {
			t.Fatal(e)
		}
	}
	if got := w.layout(t); got != "a.cfg b.cfg" {
		t.Fatal(got)
	}
	for _, id := range []string{"script", "clash"} {
		if e := w.do(t, id, false); e == "" {
			t.Fatalf("%s was installed", id)
		}
	}
	if got := w.layout(t); got != "a.cfg b.cfg" {
		t.Fatalf("after refused ones: %s", got)
	}
	// Another build of a, with another file.
	w.zips["a"] = zip("SimObjects/A/new.cfg", "new")
	w.reload(t)
	if e := w.do(t, "a", false); e != "" {
		t.Fatal(e)
	}
	if got := w.layout(t); got != "new.cfg b.cfg" {
		t.Fatal(got)
	}
	w.running = true
	if w.do(t, "a", true) == "" {
		t.Fatal("changed with the simulator running")
	}
	w.running = false
	if e := w.do(t, "a", true); e != "" {
		t.Fatal(e)
	}
	if got := w.layout(t); got != "b.cfg" {
		t.Fatal(got)
	}
	if e := w.do(t, "b", true); e != "" {
		t.Fatal(e)
	}
	if es, _ := os.ReadDir(w.community); len(es) != 1 || es[0].Name() != "plane-a" {
		t.Fatalf("Community has %v", es)
	}
}

func TestSetFailureChangesNothing(t *testing.T) {
	w := newSets(t, map[string][]byte{"a": zipped(t, map[string]string{"SimObjects/A/a.cfg": "aaa"})})
	if e := w.do(t, "a", false); e != "" {
		t.Fatal(e)
	}
	dir := filepath.Join(w.community, "my-set")
	state, _ := os.ReadFile(filepath.Join(dir, setState))
	// The new build cannot be moved in: its file is not there.
	p := w.sets[0]
	if err := changeSet(dir, p, p.Items[0], t.TempDir(), []string{"SimObjects/A/a.cfg"}, filepath.Join(filepath.Dir(w.community), "old")); err == nil {
		t.Fatal("no error")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "SimObjects", "A", "a.cfg")); string(b) != "aaa" || w.layout(t) != "a.cfg" {
		t.Fatalf("now %q", b)
	}
	if now, _ := os.ReadFile(filepath.Join(dir, setState)); string(now) != string(state) {
		t.Fatal("the record changed")
	}
}

func TestSetAddedByHandIsLeftAlone(t *testing.T) {
	w := newSets(t, map[string][]byte{"a": zipped(t, map[string]string{"SimObjects/A/a.cfg": "aaa"})})
	mine := filepath.Join(w.community, "my-set", "layout.json")
	os.MkdirAll(filepath.Dir(mine), 0o755)
	os.WriteFile(mine, []byte("by hand"), 0o644)
	if w.do(t, "a", false) == "" || w.do(t, "a", true) == "" || w.View().Sets[0].Blocked == "" {
		t.Fatal("not refused")
	}
	if b, _ := os.ReadFile(mine); string(b) != "by hand" {
		t.Fatalf("now %q", b)
	}
}

func TestParseSetsRefuses(t *testing.T) {
	item := `{"id":"a","sha256":"` + strings.Repeat("a", 64) + `","size":1,"unpacked":1,"url":"a.zip"}`
	ok := `{"version":1,"packages":[{"folder":"f","sim":"2024","manifest":{},"items":[` + item + `]}]}`
	if _, err := parseSets([]byte(ok), "https://x.example/c.json"); err != nil {
		t.Fatal(err)
	}
	for _, r := range [][2]string{{`"version":1`, `"version":2`}, {`"folder":"f"`, `"folder":"../f"`}, {`"id":"a"`, `"id":"../a"`}, {`a.zip`, `https://evil.example/a.zip`}, {`a.zip`, `http://x.example/a.zip`}, {`"manifest":{},`, ``}} {
		if _, err := parseSets([]byte(strings.Replace(ok, r[0], r[1], 1)), "https://x.example/c.json"); err == nil {
			t.Errorf("accepted %s", r[1])
		}
	}
}

// folders are those in Community.
func folders(packages string) []string {
	var out []string
	es, _ := os.ReadDir(filepath.Join(packages, "Community"))
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestLiveriesAreNotTheAddon(t *testing.T) {
	var p set
	p.Folder = "s"
	p.Requires = append(p.Requires, struct {
		Name    string   `json:"name"`
		Folders []string `json:"folders"`
	}{"Plane", []string{"abc-aircraft"}})
	if m := missing([]string{"abc-aircraft-319-custom-liveries"}, []set{p}); len(m["s"]) != 1 {
		t.Fatal(m)
	}
	if m := missing([]string{"ABC-aircraft-common"}, []set{p}); len(m["s"]) != 0 {
		t.Fatal(m)
	}
}
