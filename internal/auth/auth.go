// Package auth signs a player in with OpenID Connect: the authorization code
// flow with PKCE, in the system's browser, coming back to a loopback address.
// A desktop program is a public client, so there is no client secret.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Config is the public registration of this program at the issuer.
type Config struct {
	Issuer   string
	ClientID string
	Scopes   []string
}

// Ready reports whether this build can sign anyone in.
func (c Config) Ready() bool { return c.Issuer != "" && c.ClientID != "" }

// Session is a signed-in player. It is kept in memory only.
type Session struct {
	AccessToken string
	Expires     time.Time
}

// Valid reports whether the token can still be used.
func (s *Session) Valid() bool {
	return s != nil && s.AccessToken != "" && time.Now().Add(time.Minute).Before(s.Expires)
}

var client = &http.Client{Timeout: 15 * time.Second}

type endpoints struct {
	Issuer        string `json:"issuer"`
	Authorization string `json:"authorization_endpoint"`
	Token         string `json:"token_endpoint"`
}

// SignIn sends the player to the issuer through open (which shows a URL in the
// browser) and waits for them to come back, until ctx ends.
func SignIn(ctx context.Context, cfg Config, open func(string) error) (*Session, error) {
	if !cfg.Ready() {
		return nil, errors.New("sign-in is not set up in this build")
	}
	var ep endpoints
	if err := getJSON(ctx, strings.TrimRight(cfg.Issuer, "/")+"/.well-known/openid-configuration", &ep); err != nil {
		return nil, fmt.Errorf("sign-in service: %w", err)
	}
	if strings.TrimRight(ep.Issuer, "/") != strings.TrimRight(cfg.Issuer, "/") {
		return nil, fmt.Errorf("sign-in service names itself %q", ep.Issuer)
	}
	if ep.Authorization == "" || ep.Token == "" {
		return nil, errors.New("sign-in service: incomplete configuration")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", ln.Addr().(*net.TCPAddr).Port)
	verifier, state := random(), random()
	challenge := sha256.Sum256([]byte(verifier))

	type answer struct {
		code string
		err  error
	}
	got := make(chan answer, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		// Anything without this attempt's state is not an answer to it.
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
			http.Error(w, "This page did not come from the sign-in the installer started.", http.StatusBadRequest)
			return
		}
		a := answer{code: q.Get("code")}
		text := "You are signed in. Close this tab and go back to the installer."
		if a.code == "" {
			a.err = fmt.Errorf("sign-in did not complete: %s", q.Get("error"))
			text = "Sign-in did not complete. Close this tab and try again in the installer."
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, text)
		select {
		case got <- a:
		default:
		}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	defer func() {
		// Shutdown lets the browser's page finish.
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()

	u, err := url.Parse(ep.Authorization)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	for k, v := range map[string]string{
		"client_id":             cfg.ClientID,
		"response_type":         "code",
		"redirect_uri":          redirect,
		"scope":                 scopes(cfg.Scopes),
		"state":                 state,
		"code_challenge":        base64.RawURLEncoding.EncodeToString(challenge[:]),
		"code_challenge_method": "S256",
	} {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	if err := open(u.String()); err != nil {
		return nil, err
	}

	select {
	case <-ctx.Done():
		return nil, errors.New("sign-in was not finished")
	case a := <-got:
		if a.err != nil {
			return nil, a.err
		}
		return exchange(ctx, ep.Token, url.Values{
			"client_id":     {cfg.ClientID},
			"grant_type":    {"authorization_code"},
			"code":          {a.code},
			"redirect_uri":  {redirect},
			"code_verifier": {verifier},
		})
	}
}

func exchange(ctx context.Context, endpoint string, form url.Values) (*Session, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var b struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&b); err != nil {
		return nil, fmt.Errorf("sign-in service: %w", err)
	}
	if res.StatusCode != http.StatusOK || b.AccessToken == "" {
		return nil, fmt.Errorf("sign-in service answered %d %s", res.StatusCode, b.Error)
	}
	life := time.Duration(b.ExpiresIn) * time.Second
	if life <= 0 {
		life = 5 * time.Minute
	}
	return &Session{AccessToken: b.AccessToken, Expires: time.Now().Add(life)}, nil
}

func getJSON(ctx context.Context, u string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(into)
}

func scopes(s []string) string {
	out := "openid"
	for _, x := range s {
		if x != "openid" {
			out += " " + x
		}
	}
	return out
}

// random is 256 bits, as text fit for a URL.
func random() string {
	b := make([]byte, 32)
	rand.Read(b) // never fails (crypto/rand)
	return base64.RawURLEncoding.EncodeToString(b)
}
