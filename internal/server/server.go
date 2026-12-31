// Package server is the installer's window: a page on a loopback address and
// the few calls it makes. Only that page may make them: each carries a key made
// for this run, and the Host must be the loopback address (no DNS rebinding).
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"sync"
	"time"

	"github.com/mycrew-online/installer/internal/auth"
	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
)

//go:embed static
var static embed.FS

// KeyHeader carries the run's key.
const KeyHeader = "X-Installer-Key"

// fresh is how long an answer about the latest build is kept (GitHub allows 60
// requests an hour without a sign-in).
const fresh = 10 * time.Minute

// retry is how long a failed answer is kept: a short network drop must not
// show for as long as an answer would.
const retry = 30 * time.Second

// Config is what the server works with.
type Config struct {
	Version string
	Host    string // the address it is served at, host:port
	Items   []catalog.Item
	Store   *install.Store
	Finder  *release.Finder
	Auth    auth.Config
	// OpenURL shows a page in the browser; Launch starts an installed program.
	OpenURL func(string) error
	Launch  func(dir string, it catalog.Item) error
	Quit    func()
}

type latest struct {
	rel release.Release
	err error
	at  time.Time
}

// current reports whether l can still be used.
func (l latest) current() bool {
	if l.err != nil {
		return time.Since(l.at) < retry
	}
	return time.Since(l.at) < fresh
}

type job struct {
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Error string `json:"error,omitempty"`
	Busy  bool   `json:"busy"`
}

// Server is the installer's state.
type Server struct {
	cfg Config
	key string

	mu        sync.Mutex
	session   *auth.Session
	signingIn context.CancelFunc
	attempt   *context.CancelFunc // which sign-in signingIn belongs to
	signErr   string
	latest    map[string]latest
	jobs      map[string]*job
	seen      time.Time
}

// New is a Server with a fresh key.
func New(cfg Config) *Server {
	return &Server{cfg: cfg, key: rand.Text(), latest: map[string]latest{}, jobs: map[string]*job{}, seen: time.Now()}
}

// Idle is how long the page has not asked anything; 0 while something installs.
func (s *Server) Idle() time.Duration {
	if s.busy() {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.seen)
}

// busy reports whether anything is being installed or removed.
func (s *Server) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.Busy {
			return true
		}
	}
	return false
}

// Handler serves the page and its calls.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	page := template.Must(template.ParseFS(static, "static/index.html"))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page.Execute(w, map[string]string{"Key": s.key, "Version": s.cfg.Version})
	})
	files, _ := fs.Sub(static, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(files)))

	mux.HandleFunc("GET /api/state", s.guard(s.state))
	mux.HandleFunc("POST /api/signin", s.guard(s.signIn))
	mux.HandleFunc("POST /api/signout", s.guard(s.signOut))
	mux.HandleFunc("POST /api/quit", s.guard(func(w http.ResponseWriter, r *http.Request) {
		if s.busy() {
			http.Error(w, "something is still being installed; quit when it is done", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		go s.cfg.Quit()
	}))
	mux.HandleFunc("POST /api/items/{id}/{do}", s.guard(s.item))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.cfg.Host {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(KeyHeader)), []byte(s.key)) != 1 {
			http.Error(w, "this page is from an earlier run; close it", http.StatusForbidden)
			return
		}
		s.mu.Lock()
		s.seen = time.Now()
		s.mu.Unlock()
		next(w, r)
	}
}

type itemState struct {
	catalog.Item
	Installed string `json:"installed,omitempty"`
	Path      string `json:"path,omitempty"`
	Latest    string `json:"latest,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Problem   string `json:"problem,omitempty"`
	Locked    bool   `json:"locked"`
	Job       *job   `json:"job,omitempty"`
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	token := s.token()
	items := make([]itemState, len(s.cfg.Items))
	var wg sync.WaitGroup
	for i, it := range s.cfg.Items {
		st := &items[i]
		st.Item, st.Locked = it, it.Access == catalog.Account && token == ""
		if in := s.cfg.Store.Get(it); in != nil {
			st.Installed, st.Path = in.Version, s.cfg.Store.Path(it)
		}
		if st.Locked {
			continue
		}
		wg.Go(func() {
			rel, err := s.find(r.Context(), it, token)
			if err != nil {
				st.Problem = err.Error()
				return
			}
			st.Latest, st.Size = rel.Version, rel.Size
		})
	}
	var update string
	wg.Go(func() { update = s.selfUpdate(r.Context()) })
	wg.Wait()

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range items {
		if j := s.jobs[items[i].ID]; j != nil {
			c := *j
			items[i].Job = &c
		}
	}
	reply(w, map[string]any{
		"items":  items,
		"update": update,
		"account": map[string]any{
			"available": s.cfg.Auth.Ready(),
			"signedIn":  token != "",
			"waiting":   s.signingIn != nil,
			"error":     s.signErr,
		},
	})
}

// token is the player's, "" for a guest.
func (s *Server) token() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.session.Valid() {
		return ""
	}
	return s.session.AccessToken
}

func (s *Server) find(ctx context.Context, it catalog.Item, token string) (release.Release, error) {
	s.mu.Lock()
	l, ok := s.latest[it.ID]
	s.mu.Unlock()
	if ok && l.current() {
		// The token kept with it may be an older one.
		if l.rel.Token != "" {
			l.rel.Token = token
		}
		return l.rel, l.err
	}
	rel, err := s.cfg.Finder.Latest(ctx, it, token)
	if ctx.Err() != nil {
		return rel, ctx.Err() // the page went away: not an answer to keep
	}
	s.mu.Lock()
	s.latest[it.ID] = latest{rel, err, time.Now()}
	s.mu.Unlock()
	return rel, err
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.signingIn != nil {
		s.signingIn() // a second click starts over
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	mine := new(context.CancelFunc)
	*mine = cancel
	s.signingIn, s.signErr = cancel, ""
	s.attempt = mine
	go func() {
		defer cancel()
		ses, err := auth.SignIn(ctx, s.cfg.Auth, s.cfg.OpenURL)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.attempt != mine {
			return // replaced by a later attempt, or signed out
		}
		s.signingIn, s.attempt = nil, nil
		if err != nil {
			s.signErr = err.Error()
			return
		}
		s.session = ses
		s.forgetAccount()
	}()
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.signingIn != nil {
		s.signingIn()
	}
	s.signingIn, s.attempt, s.session, s.signErr = nil, nil, nil, ""
	s.forgetAccount()
	w.WriteHeader(http.StatusNoContent)
}

// forgetAccount drops what was found for the player; s.mu is held.
func (s *Server) forgetAccount() {
	for _, it := range s.cfg.Items {
		if it.Access == catalog.Account {
			delete(s.latest, it.ID)
		}
	}
}

func (s *Server) item(w http.ResponseWriter, r *http.Request) {
	var it catalog.Item
	for _, x := range s.cfg.Items {
		if x.ID == r.PathValue("id") {
			it = x
		}
	}
	if it.ID == "" {
		http.NotFound(w, r)
		return
	}
	var err error
	switch r.PathValue("do") {
	case "install":
		err = s.install(it)
	case "remove":
		if err = s.begin(it); err == nil {
			err = s.cfg.Store.Remove(it)
			s.mu.Lock()
			delete(s.jobs, it.ID)
			s.mu.Unlock()
		}
	case "open":
		switch {
		case it.StartedByOthers:
			err = errors.New(it.Name + " is started by another program")
		case s.cfg.Store.Get(it) == nil:
			err = errors.New(it.Name + " is not installed")
		default:
			err = s.cfg.Launch(s.cfg.Store.Path(it), it)
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// begin marks it as being worked on, one piece of work at a time.
func (s *Server) begin(it catalog.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[it.ID]; j != nil && j.Busy {
		return errors.New(it.Name + " is already being installed or removed")
	}
	s.jobs[it.ID] = &job{Busy: true}
	return nil
}

func (s *Server) install(it catalog.Item) error {
	token := s.token()
	if it.Access == catalog.Account && token == "" {
		return errors.New("sign in with your MyCrew account first")
	}
	if err := s.begin(it); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		rel, err := s.find(ctx, it, token)
		if err == nil {
			s.mu.Lock()
			s.jobs[it.ID].Total = rel.Size
			s.mu.Unlock()
			err = s.cfg.Store.Install(ctx, it, rel, func(n int64) {
				s.mu.Lock()
				s.jobs[it.ID].Done = n
				s.mu.Unlock()
			})
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if err != nil {
			s.jobs[it.ID] = &job{Error: err.Error()}
			return
		}
		delete(s.jobs, it.ID)
	}()
	return nil
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
