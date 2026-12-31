package addons

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheck(t *testing.T) {
	c := t.TempDir()
	for folder, v := range map[string]string{"old": "1.9.0", "same": "2.0", "newer": "2.10.0", "odd": "2.0.0-dev", "not-listed": "0.1"} {
		os.Mkdir(filepath.Join(c, folder), 0o755)
		os.WriteFile(filepath.Join(c, folder, "manifest.json"), []byte("\uFEFF{\"package_version\":\""+v+"\"}"), 0o644)
	}
	list, err := Parse([]byte(`{"packages":[{"folder":"OLD","latest":"1.10","url":"javascript:x"},{"folder":"same","latest":"2.0.0"},{"folder":"newer","latest":"2.9.0"},{"folder":"odd","latest":"2.0.0"},{"folder":"absent","latest":"1"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := Check(list, []string{c})
	if len(got) != 4 || got[0].Folder != "old" || !got[0].Outdated || got[0].URL != "" {
		t.Fatalf("%+v", got)
	}
	for _, s := range got[1:] {
		if s.Outdated || s.Unknown != (s.Folder == "odd") {
			t.Errorf("%+v", s)
		}
	}
	if _, err := Parse([]byte(`{"packages":[{"folder":"x"}]}`)); err == nil {
		t.Error("a row without a version was accepted")
	}
}
