package server

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

func TestClosed(t *testing.T) {
	const host = "127.0.0.1:1"
	s := New(Config{Version: "dev", Host: host, Store: install.New(t.TempDir()), Finder: release.New("")})
	ago := func() { s.closed, s.seen = s.closed.Add(-time.Minute), s.seen.Add(-time.Minute) }
	if s.Closed() {
		t.Fatal("closed before it was opened")
	}
	ask(s, "POST", host, "/api/closing", s.key)
	if s.Closed() {
		t.Fatal("no time for a reload to come back")
	}
	ago()
	if !s.Closed() {
		t.Fatal("still open a minute later")
	}
	s.jobs["x"] = &job{Busy: true}
	if s.Closed() {
		t.Fatal("ended during an installation")
	}
	delete(s.jobs, "x")
	ask(s, "GET", host, "/api/state", s.key)
	if s.Closed() {
		t.Fatal("a reloaded page counts as closed")
	}
}

func TestExplainHidesSystemText(t *testing.T) {
	got := explain(&url.Error{Op: "Get", URL: "https://x", Err: context.DeadlineExceeded})
	if strings.Contains(got, "https://") || !strings.Contains(got, "internet connection") {
		t.Fatal(got)
	}
}
