package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mycrew-online/installer/internal/auth"
	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
	"github.com/mycrew-online/installer/internal/sim"
)

// service stands in for the sign-in service and the MyCrew API.
func service(t *testing.T) *httptest.Server {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.Create("paid.exe")
	io.WriteString(f, "app")
	z.Close()
	sum := sha256.Sum256(b.Bytes())

	var challenge string
	mux := http.NewServeMux()
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	signedIn := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer good" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]string{"issuer": s.URL, "authorization_endpoint": s.URL + "/authorize", "token_endpoint": s.URL + "/token"})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		challenge = q.Get("code_challenge")
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"state": {q.Get("state")}, "code": {"c"}}.Encode(), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		v := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(v[:]) != challenge {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply(w, map[string]any{"access_token": "good", "expires_in": 3600})
	})
	mux.HandleFunc("/v1/app/latest", signedIn(func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"version": "9.9.9", "files": map[string]any{
			"zip": map[string]any{"url": "/file", "sha256": hex.EncodeToString(sum[:]), "size": b.Len()},
		}})
	}))
	mux.HandleFunc("/v1/dict/addon-versions", signedIn(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"packages":[{"folder":"plane","addon":"Plane","latest":"2.0"}]}`)
	}))
	mux.HandleFunc("/file", signedIn(func(w http.ResponseWriter, r *http.Request) { w.Write(b.Bytes()) }))
	return s
}

func TestAccountInstall(t *testing.T) {
	const host = "127.0.0.1:1"
	svc := service(t)
	community := t.TempDir()
	os.Mkdir(filepath.Join(community, "plane"), 0o755)
	os.WriteFile(filepath.Join(community, "plane", "manifest.json"), []byte(`{"package_version":"1.0"}`), 0o644)
	paid := catalog.Item{ID: "paid", Name: "Paid", Exe: "paid.exe", Access: catalog.Account, Source: catalog.MyCrew}
	s := New(Config{
		Version: "dev",
		Host:    host,
		Items:   []catalog.Item{paid},
		Store:   install.New(t.TempDir()),
		Finder:  release.New(svc.URL),
		Auth:    auth.Config{Issuer: svc.URL, ClientID: "test"},
		Detect:  func() []sim.Found { return []sim.Found{{Name: "Sim", Community: community}} },
		OpenURL: func(u string) error {
			go func() {
				if res, err := http.Get(u); err == nil {
					res.Body.Close()
				}
			}()
			return nil
		},
	})
	type view struct {
		Items   []itemState
		Addons  *addonsView
		Account struct {
			SignedIn, Waiting bool
			Error             string
		}
	}
	until := func(what string, ok func(view) bool) {
		t.Helper()
		var v view
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			v = view{}
			if err := json.NewDecoder(ask(s, "GET", host, "/api/state", s.key).Body).Decode(&v); err != nil {
				t.Fatal(err)
			}
			if ok(v) {
				return
			}
		}
		t.Fatalf("never %s: %+v", what, v)
	}

	ask(s, "POST", host, "/api/signin", s.key)
	until("signed in", func(v view) bool { return v.Account.SignedIn && !v.Items[0].Locked && v.Items[0].Latest == "9.9.9" })
	until("told of the old add-on", func(v view) bool { return v.Addons != nil && len(v.Addons.Items) == 1 && v.Addons.Items[0].Outdated })
	if w := ask(s, "POST", host, "/api/items/paid/install", s.key); w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	until("installed", func(v view) bool { return v.Items[0].Installed == "9.9.9" && v.Items[0].Job == nil })

	ask(s, "POST", host, "/api/signout", s.key)
	until("signed out", func(v view) bool {
		return !v.Account.SignedIn && v.Addons == nil && v.Items[0].Locked && v.Items[0].Latest == "" && v.Items[0].Installed == "9.9.9"
	})
	if w := ask(s, "POST", host, "/api/items/paid/install", s.key); w.Code != http.StatusConflict {
		t.Errorf("install after signing out: %d", w.Code)
	}
}
