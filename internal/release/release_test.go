package release

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mycrew-online/installer/internal/catalog"
)

var digest = strings.Repeat("ab", 32)

func finder(t *testing.T, body string) *Finder {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
	t.Cleanup(s.Close)
	f := New(s.URL)
	f.GitHub = s.URL
	return f
}

var gh = catalog.Item{Source: catalog.GitHub, Repo: "a/b", Asset: "x-*-windows.zip"}

func TestGitHub(t *testing.T) {
	f := finder(t, `{"tag_name":"v1.2.3","assets":[{"name":"x-1-linux.zip"},{"name":"x-1-windows.zip","browser_download_url":"https://h/x","digest":"sha256:`+digest+`","size":5}]}`)
	r, err := f.Latest(context.Background(), gh, Stable, "secret")
	if err != nil || r.Version != "v1.2.3" || r.SHA256 != digest || r.Token != "" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestTagPrefix(t *testing.T) {
	asset := `"assets":[{"name":"x-1-windows.zip","digest":"sha256:` + digest + `"}]`
	it := gh
	it.TagPrefix = "c172-"
	f := finder(t, `[{"tag_name":"v2",`+asset+`},{"tag_name":"c172-3","draft":true,`+asset+`},{"tag_name":"c172-2",`+asset+`},{"tag_name":"c172-1",`+asset+`}]`)
	if r, err := f.Latest(context.Background(), it, Stable, ""); err != nil || r.Version != "2" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := finder(t, `[]`).Latest(context.Background(), it, Stable, ""); !errors.Is(err, ErrNone) {
		t.Fatal(err)
	}
}

func TestGitHubRefusals(t *testing.T) {
	if _, err := finder(t, `{"tag_name":"v1","assets":[]}`).Latest(context.Background(), gh, Stable, ""); !errors.Is(err, ErrNone) {
		t.Fatal(err)
	}
	if _, err := finder(t, `{"tag_name":"v1","assets":[{"name":"x-1-windows.zip"}]}`).Latest(context.Background(), gh, Stable, ""); err == nil {
		t.Fatal("a build without a checksum was accepted")
	}
}

func TestMyCrewTokenStaysHome(t *testing.T) {
	it := catalog.Item{Source: catalog.MyCrew}
	for u, want := range map[string]string{"/v1/app/files/a.zip": "tok", "https://elsewhere.example/a.zip": ""} {
		f := finder(t, `{"version":"1.0.0","files":{"zip":{"url":"`+u+`","sha256":"`+digest+`"}}}`)
		r, err := f.Latest(context.Background(), it, Stable, "tok")
		if err != nil || r.Token != want {
			t.Errorf("%s: token %q, want %q (%v)", u, r.Token, want, err)
		}
	}
	if _, err := finder(t, `{}`).Latest(context.Background(), it, Stable, ""); err == nil {
		t.Fatal("asked without a token")
	}
}

func TestGitHubTokenStaysWithGitHub(t *testing.T) {
	seen := map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.URL.Path] = r.Header.Get("Authorization")
		http.NotFound(w, r)
	}))
	defer s.Close()
	f := New(s.URL)
	f.GitHub, f.GitHubToken = s.URL, "ghtok"
	f.Latest(context.Background(), gh, Stable, "")
	f.Latest(context.Background(), catalog.Item{Source: catalog.MyCrew}, Stable, "player")
	if seen["/repos/a/b/releases/latest"] != "Bearer ghtok" || seen["/v1/app/latest"] != "Bearer player" {
		t.Fatal(seen)
	}
}
