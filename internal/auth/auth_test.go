package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// issuer is a small OpenID provider that checks the PKCE proof.
func issuer(t *testing.T) (Config, func(string) url.Values) {
	t.Helper()
	var challenge string
	mux := http.NewServeMux()
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"issuer": s.URL, "authorization_endpoint": s.URL + "/authorize?p=1", "token_endpoint": s.URL + "/token"})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.FormValue("code") != "good" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
	})
	return Config{Issuer: s.URL, ClientID: "c", Scopes: []string{"api"}}, func(u string) url.Values {
		p, _ := url.Parse(u)
		challenge = p.Query().Get("code_challenge")
		return p.Query()
	}
}

func back(q url.Values, state, code string) int {
	res, err := http.Get(q.Get("redirect_uri") + "?" + url.Values{"state": {state}, "code": {code}}.Encode())
	if err != nil {
		return 0
	}
	res.Body.Close()
	return res.StatusCode
}

func TestSignIn(t *testing.T) {
	cfg, seen := issuer(t)
	s, err := SignIn(context.Background(), cfg, func(u string) error {
		q := seen(u)
		if q.Get("scope") != "openid api" || q.Get("p") != "1" {
			t.Errorf("query %v", q)
		}
		if c := back(q, "forged", "bad"); c != http.StatusBadRequest {
			t.Errorf("a forged answer got %d", c)
		}
		back(q, q.Get("state"), "good")
		return nil
	})
	if err != nil || !s.Valid() || s.AccessToken != "tok" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestSignInFailures(t *testing.T) {
	cfg, seen := issuer(t)
	if _, err := SignIn(context.Background(), cfg, func(u string) error { q := seen(u); back(q, q.Get("state"), "bad"); return nil }); err == nil {
		t.Fatal("a bad code signed in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := SignIn(ctx, cfg, func(string) error { return nil }); err == nil {
		t.Fatal("signed in with no answer")
	}
	if _, err := SignIn(context.Background(), Config{}, nil); err == nil {
		t.Fatal("signed in without a configuration")
	}
}
