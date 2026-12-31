package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/release"
)

// self is the installer's own release, looked up like any other application.
var self = catalog.Item{
	ID:     "/self", // not a catalogue id, so it cannot clash with one
	Source: catalog.GitHub,
	Repo:   "mycrew-online/installer",
	Asset:  "mycrew-installer.exe",
}

func init() {
	if runtime.GOOS == "darwin" {
		self.Asset = "mycrew-installer-macos.zip"
	}
}

// selfUpdate is the version the installer should change to, "" when there is none or it
// could not be found out: the tools still work, so that is not worth a warning.
func (s *Server) selfUpdate() string {
	if !release.Known(s.cfg.Version) {
		return "" // a development build
	}
	l, _ := s.look(self, "")
	if l.err != nil || l.rel.Version == s.cfg.Version {
		return ""
	}
	s.mu.Lock()
	left := !release.Offers(s.settings.branch(self), release.BranchOf(s.cfg.Version))
	s.mu.Unlock()
	// Back to an older one only when this one's branch is no longer chosen.
	if !release.Newer(l.rel.Version, s.cfg.Version) && !left {
		return ""
	}
	return l.rel.Version
}

// selfView is how the installer itself is installed; s.mu is held.
func (s *Server) selfView() map[string]any {
	v := map[string]any{}
	if s.cfg.Setup != nil {
		v["state"] = s.cfg.Setup.State()
	}
	if j := s.jobs[self.ID]; j != nil {
		v["job"] = *j
	}
	return v
}

// self installs the running installer, or replaces the installed one with the
// latest version and starts that.
func (s *Server) self(w http.ResponseWriter, r *http.Request) {
	do := r.PathValue("do")
	if s.cfg.Setup == nil || (do != "install" && do != "update") {
		http.NotFound(w, r)
		return
	}
	refuse := func(err error) { http.Error(w, explain(err), http.StatusConflict) }
	if do == "install" {
		if err := s.cfg.Setup.Put(""); err != nil {
			refuse(err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.startSelfUpdate(); err != nil {
		refuse(err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) startSelfUpdate() error {
	if s.selfUpdate() == "" {
		return errors.New("There is no newer version.")
	}
	if err := s.begin(self, nil); err != nil {
		return err
	}
	go func() {
		err := s.replaceSelf()
		if err == nil {
			s.cfg.Quit() // still marked as busy: nothing may begin now
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.jobs[self.ID] = &job{Error: explain(err)}
	}()
	return nil
}

func (s *Server) replaceSelf() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	rel, err := s.find(ctx, self, "")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "mycrew-installer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, self.Asset)
	if err := s.cfg.Store.Fetch(ctx, rel, file, func(n int64) {
		s.mu.Lock()
		s.jobs[self.ID] = &job{Busy: true, Done: n, Total: rel.Size}
		s.mu.Unlock()
	}); err != nil {
		return err
	}
	if err := s.cfg.Setup.Put(file); err != nil {
		return err
	}
	s.mu.Lock()
	gone := !s.closed.IsZero() && !s.seen.After(s.closed)
	s.mu.Unlock()
	if gone {
		return nil // its window was closed meanwhile: do not open another
	}
	return s.cfg.Setup.Restart()
}
