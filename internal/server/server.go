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
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/mycrew-online/installer/internal/auth"
	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/found"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
	"github.com/mycrew-online/installer/internal/sim"
)

//go:embed static
var static embed.FS

// KeyHeader carries the run's key.
const KeyHeader = "X-Installer-Key"

// fresh is how long an answer about the latest build is kept. GitHub's own
// answers are kept by the finder, see release.Finder.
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
	Sets    *install.Sets // nil: none
	Auth    auth.Config
	// OpenURL shows a page in the browser; Launch starts an installed program.
	OpenURL func(string) error
	Launch  func(dir string, it catalog.Item) error
	Quit    func()
	Detect  func() []sim.Found // nil: none are looked for
	Addons  func(packages string) []sim.Addon
	Setup   Setup // nil: the installer cannot install itself
}

// Setup installs the installer itself; see package setup for the states.
type Setup interface {
	State() string
	Put(file string) error // "": the running one
	Restart() error
}

type latest struct {
	rel release.Release
	err error
	at  time.Time
}

// current reports whether l can still be used.
func (l latest) current() bool {
	if l.err != nil && !errors.Is(l.err, release.ErrRefused) {
		return time.Since(l.at) < retry
	}
	if l.rel.Old {
		return time.Since(l.at) < fresh/2
	}
	return time.Since(l.at) < fresh
}

type job struct {
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Error string `json:"error,omitempty"`
	Busy  bool   `json:"busy"`
	// Cancel: it can still be called off.
	Cancel bool `json:"cancel,omitempty"`
	cancel context.CancelFunc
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
	looking   map[string]bool // lookups under way
	settings  settings
	tried     map[string]bool   // automatic updates begun, by item and version
	elses     map[string]string // copies the player has elsewhere, by item
	elseAt    map[string]time.Time
	hasOf     map[string][]string // what was found, by kind
	hasAt     map[string]time.Time
	addons    *addonList
	found     []sim.Found
	detected  time.Time
	seen      time.Time
	closed    time.Time // the page said it was closing then
}

// New is a Server with a fresh key.
func New(cfg Config) *Server {
	if cfg.Sets != nil {
		cfg.Sets.Explain = explain
	}
	s := &Server{cfg: cfg, tried: map[string]bool{}, elses: map[string]string{}, elseAt: map[string]time.Time{}, hasOf: map[string][]string{}, hasAt: map[string]time.Time{}, key: rand.Text(), latest: map[string]latest{}, jobs: map[string]*job{}, looking: map[string]bool{}, seen: time.Now()}
	s.settings = s.loadSettings()
	return s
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

// Touch counts as the page having asked something.
func (s *Server) Touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = time.Now()
}

// Closed reports whether the page was closed and did not come back (a reload
// closes it too). What is being installed is finished first.
func (s *Server) Closed() bool {
	if s.busy() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed.IsZero() && !s.seen.After(s.closed) && time.Since(s.closed) > 8*time.Second
}

// busy reports whether anything is being installed or removed.
func (s *Server) busy() bool {
	if s.cfg.Sets != nil && s.cfg.Sets.Busy() {
		return true
	}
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
		s.Touch() // a second start brings a closed window back
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page.Execute(w, map[string]string{"Key": s.key, "Version": s.cfg.Version})
	})
	files, _ := fs.Sub(static, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(files)))

	mux.HandleFunc("GET /api/state", s.guard(s.state))
	mux.HandleFunc("POST /api/signin", s.guard(s.signIn))
	mux.HandleFunc("POST /api/signout", s.guard(s.signOut))
	mux.HandleFunc("POST /api/closing", s.guard(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.closed = s.seen
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/quit", s.guard(func(w http.ResponseWriter, r *http.Request) {
		if s.busy() {
			http.Error(w, "Something is still being installed. Quit when it is done.", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		go s.cfg.Quit()
	}))
	mux.HandleFunc("POST /api/settings", s.guard(s.saveSettings))
	mux.HandleFunc("POST /api/check", s.guard(s.check))
	mux.HandleFunc("POST /api/self/{do}", s.guard(s.self))
	mux.HandleFunc("POST /api/sets/{folder}/{id}/{do}", s.guard(s.livery))
	mux.HandleFunc("GET /api/addons", s.guard(func(w http.ResponseWriter, r *http.Request) {
		list := []sim.Addon{}
		if community, err := s.cfg.Store.Community(); err == nil && s.cfg.Addons != nil {
			list = append(list, s.cfg.Addons(filepath.Dir(community))...)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list)
	}))
	mux.HandleFunc("POST /api/sets/{folder}/adopt", s.guard(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Sets == nil {
			http.NotFound(w, r)
			return
		}
		if err := s.cfg.Sets.Adopt(r.PathValue("folder")); err != nil {
			http.Error(w, explain(err), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusAccepted)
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
			http.Error(w, "This window is from an earlier run. Close it and start the installer again.", http.StatusForbidden)
			return
		}
		s.Touch()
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
	// AsOf: GitHub cannot be asked now, and Latest was the latest then.
	AsOf *time.Time `json:"asOf,omitempty"`
	// Soon: no version is published yet.
	Soon bool `json:"soon,omitempty"`
	// Blocked is why it cannot be installed or removed now.
	Blocked string `json:"blocked,omitempty"`
	// ByHand: the player put it there; it can be taken over.
	ByHand bool `json:"byHand,omitempty"`
	// Elsewhere is where the player has another copy.
	Elsewhere string `json:"elsewhere,omitempty"`
	// Has are the programs it works with that are on this computer, Lacks those
	// that are not.
	Has   []string       `json:"has,omitempty"`
	Lacks []catalog.Need `json:"lacks,omitempty"`
	// Checking: the latest version is being looked up.
	Checking bool `json:"checking,omitempty"`
	Locked   bool `json:"locked"`
	// Back: the latest on the chosen branch is older than the installed one.
	Back bool `json:"back,omitempty"`
	// Branched: its branch can be chosen.
	Branched bool `json:"branched,omitempty"`
	Job      *job `json:"job,omitempty"`
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	token := s.token()
	sims := s.sims()
	items := make([]itemState, len(s.cfg.Items))
	for i, it := range s.cfg.Items {
		st := &items[i]
		st.Branched = branched(it)
		st.Item, st.Locked = it, it.Access == catalog.Account && token == ""
		if in := s.cfg.Store.Get(it); in != nil {
			st.Installed, st.Path = in.Version, s.cfg.Store.Path(it)
		}
		for _, n := range it.Needs {
			if has := s.has(n.Kind, sims); len(has) > 0 {
				st.Has = append(st.Has, has...)
			} else {
				st.Lacks = append(st.Lacks, n)
			}
		}
		if st.Installed == "" {
			st.Elsewhere = s.elsewhere(it)
		}
		if st.Locked {
			continue
		}
		if err := s.cfg.Store.Blocked(it); err != nil {
			st.Blocked, st.ByHand = err.Error(), errors.Is(err, install.ErrByHand)
		}
		l, known := s.look(it, token)
		switch {
		case !known:
			st.Checking = true
		case errors.Is(l.err, release.ErrNone):
			st.Soon = true
		case l.err != nil:
			st.Problem = explain(l.err)
		default:
			st.Latest, st.Size = l.rel.Version, l.rel.Size
			if l.rel.Old {
				st.AsOf = &l.rel.At
			}
			st.Back = release.Newer(st.Installed, st.Latest)
		}
	}
	update := s.selfUpdate()
	s.auto(items, update)
	own := s.addonsView(token, sims)
	folders := map[string]string{"tools": s.cfg.Store.Dir}
	if s.cfg.Store.Community != nil {
		folders["community"], _ = s.cfg.Store.Community()
	}
	var sets install.SetsView
	if s.cfg.Sets != nil {
		sets = s.cfg.Sets.View()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range items {
		if j := s.jobs[items[i].ID]; j != nil {
			c := *j
			items[i].Job = &c
		}
	}
	reply(w, map[string]any{
		"items":    items,
		"sets":     sets,
		"platform": runtime.GOOS,
		"update":   update,
		"self":     s.selfView(),
		"settings": s.settings,
		"folders":  folders,
		"sims":     sims,
		"addons":   own,
		"account": map[string]any{
			"available": s.cfg.Auth.Ready(),
			"signedIn":  token != "",
			"waiting":   s.signingIn != nil,
			"error":     s.signErr,
		},
	})
}

// has is found.Find, looked up twice a minute.
func (s *Server) has(kind string, sims []sim.Found) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.hasAt[kind]) > 30*time.Second {
		s.hasOf[kind], s.hasAt[kind] = found.Find(kind, sims), time.Now()
	}
	return s.hasOf[kind]
}

// elsewhere is Store.Elsewhere, looked up twice a minute.
func (s *Server) elsewhere(it catalog.Item) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.elseAt[it.ID]) > 30*time.Second {
		s.elses[it.ID], s.elseAt[it.ID] = s.cfg.Store.Elsewhere(it), time.Now()
	}
	return s.elses[it.ID]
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

// latestKey is where it's latest build is kept: a build of a branch that is no
// longer chosen is not offered. s.mu is held.
func (s *Server) latestKey(it catalog.Item) string { return it.ID + "@" + s.settings.branch(it) }

// look is what is known of it's latest build, without waiting: a missing or old
// answer is looked up meanwhile, the old one staying until then.
func (s *Server) look(it catalog.Item, token string) (latest, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.latestKey(it)
	l, ok := s.latest[key]
	if (!ok || !l.current()) && !s.looking[key] {
		s.looking[key] = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			s.find(ctx, it, token)
			s.mu.Lock()
			delete(s.looking, key)
			s.mu.Unlock()
		}()
	}
	return l, ok
}

// explain is err for the person at the screen, without the system's own words.
func explain(err error) string {
	// Not net.Error: Windows' own errors, such as a full disk, would be one.
	var u *url.Error
	var n *net.OpError
	if errors.As(err, &u) || errors.As(err, &n) || errors.Is(err, install.ErrConnection) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "No connection to the download service. Check your internet connection."
	}
	if errors.Is(err, diskFull) || errors.Is(err, syscall.ENOSPC) {
		return "There is not enough free disk space."
	}
	if errors.Is(err, fs.ErrPermission) || runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(32)) {
		if runtime.GOOS != "windows" {
			return "The system did not allow a file to be changed. Check that you may write to the folder."
		}
		return "Windows did not allow a file to be changed. Another program, such as a virus scanner, may be using it. Try again in a moment."
	}
	return err.Error()
}

// diskFull is Windows' ERROR_DISK_FULL.
const diskFull = syscall.Errno(112)

func (s *Server) find(ctx context.Context, it catalog.Item, token string) (release.Release, error) {
	s.mu.Lock()
	branch, key := s.settings.branch(it), s.latestKey(it)
	l, ok := s.latest[key]
	s.mu.Unlock()
	if ok && l.current() {
		// The token kept with it may be an older one.
		if l.rel.Token != "" {
			l.rel.Token = token
		}
		return l.rel, l.err
	}
	rel, err := s.cfg.Finder.Latest(ctx, it, branch, token)
	if ctx.Err() != nil {
		return rel, ctx.Err() // the page went away: not an answer to keep
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Not for an account that has signed out or changed meanwhile.
	if it.Access != catalog.Account || (s.session != nil && s.session.AccessToken == token) {
		s.latest[key] = latest{rel, err, time.Now()}
	}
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
	s.addons = nil
	for _, it := range s.cfg.Items {
		if it.Access == catalog.Account {
			delete(s.latest, s.latestKey(it))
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
		if err = s.begin(it, nil); err == nil {
			err = s.cfg.Store.Remove(it)
			s.mu.Lock()
			delete(s.jobs, it.ID)
			s.mu.Unlock()
		}
	case "adopt":
		err = s.cfg.Store.Adopt(it)
	case "cancel":
		s.mu.Lock()
		if j := s.jobs[it.ID]; j != nil && j.cancel != nil {
			j.cancel()
		}
		s.mu.Unlock()
	case "open":
		switch {
		case len(it.Files) > 0 && s.cfg.Store.Get(it) != nil:
			i, bad := strconv.Atoi(r.FormValue("file"))
			if bad != nil || i < 0 || i >= len(it.Files) {
				err = errors.New("That file is not in the list.")
				break
			}
			// The files are the catalogue's; what opens them asks the player.
			err = s.cfg.OpenURL(filepath.Join(s.cfg.Store.Path(it), it.Files[i].Name))
		case it.Exe == "":
			err = errors.New(it.Name + " is not a program")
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
		http.Error(w, explain(err), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// livery installs or removes one livery of a set.
func (s *Server) livery(w http.ResponseWriter, r *http.Request) {
	do := r.PathValue("do")
	if s.cfg.Sets == nil || (do != "install" && do != "remove" && do != "cancel") {
		http.NotFound(w, r)
		return
	}
	if do == "cancel" {
		s.cfg.Sets.Cancel(r.PathValue("folder"), r.PathValue("id"))
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if err := s.changeSet(r.PathValue("folder"), r.PathValue("id"), do == "remove"); err != nil {
		http.Error(w, explain(err), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

var errUpdating = errors.New("The installer is updating itself. Try again when it has restarted.")

// changeSet is Sets.Do, but not while the installer replaces itself: it would
// end in the middle.
func (s *Server) changeSet(folder, id string, remove bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[self.ID]; j != nil && j.Busy {
		return errUpdating
	}
	return s.cfg.Sets.Do(folder, id, remove)
}

// begin marks it as being worked on, one piece of work at a time; cancel, if
// any, calls it off. The installer itself is replaced only when nothing else is
// under way, and nothing else begins then.
func (s *Server) begin(it catalog.Item, cancel context.CancelFunc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it.ID == self.ID {
		busy := s.cfg.Sets != nil && s.cfg.Sets.Busy()
		for _, j := range s.jobs {
			busy = busy || j.Busy
		}
		if busy {
			return errors.New("Something is still being installed. Update when it is done.")
		}
	} else if j := s.jobs[self.ID]; j != nil && j.Busy {
		return errUpdating
	}
	if j := s.jobs[it.ID]; j != nil && j.Busy {
		return errors.New(it.Name + " is already being installed or removed")
	}
	s.jobs[it.ID] = &job{Busy: true, Cancel: cancel != nil, cancel: cancel}
	return nil
}

func (s *Server) install(it catalog.Item) error {
	token := s.token()
	if it.Access == catalog.Account && token == "" {
		return errors.New("Sign in with your MyCrew account first.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	if err := s.begin(it, cancel); err != nil {
		cancel()
		return err
	}
	go func() {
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
		if err != nil && ctx.Err() != context.Canceled { // not called off
			s.jobs[it.ID] = &job{Error: explain(err)}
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
