package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

func TestInstallerFollowsItsBranch(t *testing.T) {
	rel := func(tag string, pre bool) string {
		return fmt.Sprintf(`{"tag_name":"%s","prerelease":%t,"assets":[{"name":"mycrew-installer.exe","digest":"sha256:%s"}]}`, tag, pre, strings.Repeat("ab", 32))
	}
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/latest") {
			fmt.Fprint(w, rel("v0.6.0", false))
			return
		}
		fmt.Fprint(w, "["+rel("v0.7.0-development.2", true)+","+rel("v0.7.0-experimental.1", true)+","+rel("v0.6.0", false)+"]")
	}))
	defer gh.Close()
	const host = "127.0.0.1:1"
	for _, c := range []struct{ version, body, want string }{
		{"v0.6.0", `{}`, ""},
		{"v0.6.0", `{"branch":"experimental"}`, "v0.7.0-experimental.1"},
		{"v0.6.0", `{"branch":"experimental","branches":{"installer":"stable"}}`, ""},
		{"v0.7.0-development.2", `{"branch":"development"}`, "v0.7.0-experimental.1"},
		{"v0.7.0-experimental.1", `{"branch":"development"}`, ""},
		{"v0.7.0-experimental.1", `{"branch":"stable"}`, "v0.6.0"}, // left the branch: back
		{"v0.7.0", `{"branch":"stable"}`, ""},                      // never back for another reason
		{"v0.6.0", `{"branch":"nonsense"}`, ""},
		{"v0.6.0-test2", `{"branch":"development"}`, ""}, // a build of our own
	} {
		f := release.New("")
		f.GitHub = gh.URL
		s := New(Config{Version: c.version, Host: host, Store: install.New(t.TempDir()), Finder: f})
		r := httptest.NewRequest("POST", "http://"+host+"/api/settings", strings.NewReader(c.body))
		r.Header.Set(KeyHeader, s.key)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusNoContent {
			t.Fatal(w.Code, w.Body)
		}
		s.find(context.Background(), self, "")
		if got := s.selfUpdate(); got != c.want {
			t.Errorf("%s with %s: %q, want %q", c.version, c.body, got, c.want)
		}
		if again := s.loadSettings(); again.branch(self) != s.settings.branch(self) {
			t.Error("the choice was not kept")
		}
	}
}
