package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The test program is also the console tool it starts.
func TestMain(m *testing.M) {
	if out := os.Getenv("MCI_CONSOLE_TEST"); out != "" {
		text := "yes"
		for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
			var mode uint32
			if syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) != nil {
				text = "no"
			}
		}
		os.WriteFile(out, []byte(text), 0o644)
		return
	}
	os.Exit(m.Run())
}

func TestConsoleToolGetsTheConsole(t *testing.T) {
	out := filepath.Join(t.TempDir(), "a b.txt")
	t.Setenv("MCI_CONSOLE_TEST", out)
	if err := startConsole(os.Args[0], nil, filepath.Dir(out), false); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if b, _ := os.ReadFile(out); len(b) > 0 {
			if string(b) != "yes" {
				t.Fatal("its input and output are not the console")
			}
			return
		}
	}
	t.Fatal("it did not run")
}

func TestOneInstallerAtATime(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer page.Close()
	dir := t.TempDir()
	first := &instance{dir: dir, url: page.URL, version: "v1"}
	if other, err := first.only(); other != "" || err != nil {
		t.Fatal(other, err)
	}
	if other, err := (&instance{dir: dir, url: "x", version: "v1"}).only(); other != page.URL || err != nil {
		t.Fatalf("%q %v", other, err)
	}
	if _, err := (&instance{dir: dir, url: "x", version: "v2"}).only(); err == nil {
		t.Fatal("another version was not told")
	}
	first.release()
	next := &instance{dir: dir, url: "x", version: "v2"}
	if other, err := next.only(); other != "" || err != nil {
		t.Fatal(other, err)
	}
	next.release()
}
