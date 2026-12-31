package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

func ask(s *Server, method, host, path, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, nil)
	r.Header.Set(KeyHeader, key)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestGuestCannotReachAccountItems(t *testing.T) {
	const host = "127.0.0.1:1"
	s := New(Config{
		Host:   host,
		Items:  []catalog.Item{{ID: "paid", Name: "Paid", Access: catalog.Account, Source: catalog.MyCrew}},
		Store:  install.New(t.TempDir()),
		Finder: release.New("http://127.0.0.1:1"),
	})
	for name, w := range map[string]*httptest.ResponseRecorder{
		"no key":     ask(s, "POST", host, "/api/items/paid/install", ""),
		"wrong host": ask(s, "GET", "evil.example", "/", s.key),
	} {
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := ask(s, "POST", host, "/api/items/paid/install", s.key); w.Code != http.StatusConflict {
		t.Errorf("guest install: %d", w.Code)
	}
	if w := ask(s, "GET", host, "/api/state", s.key); w.Code != 200 || !strings.Contains(w.Body.String(), `"locked":true`) {
		t.Errorf("state: %d %s", w.Code, w.Body)
	}
	if w := ask(s, "GET", host, "/", ""); !strings.Contains(w.Body.String(), s.key) {
		t.Error("the page has no key")
	}
}
