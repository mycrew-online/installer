package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// It works on the real list of installed apps, under a name of its own.
func TestPutAndRemove(t *testing.T) {
	t.Setenv("LOCALAPPDATA", filepath.Join(t.TempDir(), "Lo cal & more"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "Roaming"))
	name := "MyCrew Installer Test " + time.Now().Format("150405.000")
	s, err := New(name, "Title of "+name, "v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg("delete", s.key(), "/f") })
	if s.State() != None {
		t.Fatal(s.State())
	}
	// A copy from before it had its title.
	os.MkdirAll(filepath.Dir(s.oldLink), 0o755)
	os.WriteFile(s.oldLink, nil, 0o644)
	if err := s.Put(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.oldLink); !os.IsNotExist(err) {
		t.Fatal("the old Start menu entry is still there")
	}
	if s.State() != Same {
		t.Fatal(s.State())
	}
	if _, err := os.Stat(s.link); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("reg", "query", s.key()).CombinedOutput()
	if err != nil || !strings.Contains(string(out), `"`+s.target+`" -uninstall`) || !strings.Contains(string(out), "v1.2.3") {
		t.Fatalf("%v %s", err, out)
	}
	other := filepath.Join(t.TempDir(), "new.exe")
	os.WriteFile(other, []byte("another version"), 0o644)
	if err := s.Put(other); err != nil {
		t.Fatal(err)
	}
	if s.State() != Other {
		t.Fatal(s.State())
	}
	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		if _, err := os.Stat(filepath.Dir(s.target)); os.IsNotExist(err) {
			break
		}
		if i > 100 {
			es, _ := os.ReadDir(filepath.Dir(s.target))
			t.Fatalf("still there: %v", es)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if exec.Command("reg", "query", s.key()).Run() == nil {
		t.Fatal("still in the list of apps")
	}
	if _, err := os.Stat(s.link); !os.IsNotExist(err) {
		t.Fatal("still in the Start menu")
	}
}
