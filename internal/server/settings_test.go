package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

func TestToolsUpdateThemselvesWhenAsked(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	z.Create("tool.exe")
	z.Close()
	sum := sha256.Sum256(b.Bytes())
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/zip" {
			w.Write(b.Bytes())
			return
		}
		fmt.Fprintf(w, `{"tag_name":"v2","assets":[{"name":"tool.zip","browser_download_url":"%s/zip","digest":"sha256:%s"}]}`, gh.URL, hex.EncodeToString(sum[:]))
	}))
	defer gh.Close()
	const host = "127.0.0.1:1"
	dir := t.TempDir()
	tool := catalog.Item{ID: "tool", Name: "Tool", Exe: "tool.exe", Access: catalog.Guest, Source: catalog.GitHub, Repo: "a/b", Asset: "tool.zip"}
	os.MkdirAll(filepath.Join(dir, "tool"), 0o755)
	os.WriteFile(filepath.Join(dir, "tool", "installed.json"), []byte(`{"version":"v1"}`), 0o644)
	f := release.New("")
	f.GitHub = gh.URL
	open := func() *Server {
		return New(Config{Version: "dev", Host: host, Items: []catalog.Item{tool}, Store: install.New(dir), Finder: f})
	}
	installed := func(s *Server, want string, within time.Duration) bool {
		for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			ask(s, "GET", host, "/api/state", s.key)
			if in := s.cfg.Store.Get(tool); in != nil && in.Version == want && !s.busy() {
				return true
			}
		}
		return false
	}
	s := open()
	if installed(s, "v2", 500*time.Millisecond) {
		t.Fatal("updated without being asked")
	}
	r := httptest.NewRequest("POST", "http://"+host+"/api/settings", strings.NewReader(`{"updateTools":true}`))
	r.Header.Set(KeyHeader, s.key)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body)
	}
	// The choice holds for the next start.
	s = open()
	if !s.settings.UpdateTools || !s.settings.UpdateSelf {
		t.Fatalf("%+v", s.settings)
	}
	if !installed(s, "v2", 10*time.Second) {
		t.Fatal("not updated")
	}
}
