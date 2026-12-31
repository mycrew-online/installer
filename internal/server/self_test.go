package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v0.99.0", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.2.0-rc1", "v0.1.0", false},
		{"v0.2.0", "dev", false},
		{"", "v0.1.0", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestSelfUpdateInState(t *testing.T) {
	status := http.StatusOK
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"tag_name":"v0.2.0","assets":[{"name":"mycrew-installer.exe","digest":"sha256:%s"}]}`, strings.Repeat("ab", 32))
	}))
	defer gh.Close()
	state := func(version string) string {
		f := release.New("")
		f.GitHub = gh.URL
		s := New(Config{Version: version, Host: "127.0.0.1:1", Store: install.New(t.TempDir()), Finder: f})
		s.find(context.Background(), self, "")
		return ask(s, "GET", "127.0.0.1:1", "/api/state", s.key).Body.String()
	}
	const offered = `"update":"v0.2.0"`
	if b := state("v0.1.0"); !strings.Contains(b, offered) {
		t.Errorf("not offered: %s", b)
	}
	for _, v := range []string{"v0.2.0", "dev"} {
		if b := state(v); strings.Contains(b, offered) {
			t.Errorf("offered to %s: %s", v, b)
		}
	}
	status = http.StatusForbidden
	if b := state("v0.1.0"); !strings.Contains(b, `"update":""`) {
		t.Errorf("GitHub refusing: %s", b)
	}
}

func TestFailuresAreRetriedSooner(t *testing.T) {
	minuteAgo := time.Now().Add(-time.Minute)
	if (latest{err: errors.New("offline"), at: minuteAgo}).current() {
		t.Error("a failure from a minute ago is still used")
	}
	if !(latest{at: minuteAgo}).current() {
		t.Error("an answer from a minute ago is asked for again")
	}
}
