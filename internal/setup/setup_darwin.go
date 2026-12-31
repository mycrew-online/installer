package setup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Setup installs the running app under Name.
type Setup struct {
	Name    string
	Version string
	app     string // the running app's folder, "" when it was not started as one
	target  string

	mu    sync.Mutex
	state string
}

// New finds the places for the app, which is called title.
func New(_, title, version string) (*Setup, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	s := &Setup{Name: title, Version: version, target: filepath.Join(home, "Applications", title+".app")}
	if app, _, ok := strings.Cut(exe, ".app/Contents/MacOS/"); ok {
		s.app = app + ".app"
		if filepath.Dir(s.app) == "/Applications" {
			s.target = s.app // where the player put it
		}
	}
	s.state = s.look()
	return s, nil
}

// Started is for the installed app's start: it deletes what an update that was
// cut short left behind.
func (s *Setup) Started() {
	if s.State() == Here {
		os.RemoveAll(s.beside("old"))
		os.RemoveAll(s.beside("new"))
	}
}

// State is None, Here, Same or Other.
func (s *Setup) State() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Setup) look() string {
	there, err := os.Stat(s.target)
	if err != nil {
		return None
	}
	if me, err := os.Stat(s.app); err == nil && os.SameFile(me, there) {
		return Here
	}
	a, err := sum(s.app)
	if b, err2 := sum(s.target); err == nil && err2 == nil && bytes.Equal(a, b) {
		return Same
	}
	return Other
}

const program = "Contents/MacOS/mycrew-installer"

func sum(app string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(app, program))
	h := sha256.Sum256(b)
	return h[:], err
}

func (s *Setup) beside(what string) string {
	return filepath.Join(filepath.Dir(s.target), "."+s.Name+"."+what)
}

// Put installs the app in the zip from, "" for the running one, over the
// installed one if there is one. That may be running: it goes on until it ends.
func (s *Setup) Put(from string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, old := s.beside("new"), s.beside("old")
	if err := os.MkdirAll(filepath.Dir(s.target), 0o755); err != nil {
		return err
	}
	os.RemoveAll(next)
	os.RemoveAll(old)
	defer os.RemoveAll(next)
	app := filepath.Join(next, s.Name+".app")
	// ditto keeps an app's signature whole.
	args := []string{"-x", "-k", from, next}
	if from == "" {
		if s.app == "" {
			return errors.New("The installer was not started as an app, so it cannot be put into Applications.")
		}
		args = []string{s.app, app}
	}
	if out, err := exec.Command("/usr/bin/ditto", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("The app could not be copied: %s", bytes.TrimSpace(out))
	}
	if _, err := os.Stat(filepath.Join(app, program)); err != nil {
		return errors.New("The download is not the installer, so nothing was changed.")
	}
	had := true
	if err := os.Rename(s.target, old); errors.Is(err, os.ErrNotExist) {
		had = false
	} else if err != nil {
		return err
	}
	if err := os.Rename(app, s.target); err != nil {
		if had {
			err = errors.Join(err, os.Rename(old, s.target))
		}
		return err
	}
	os.RemoveAll(old)
	if s.state != Here {
		s.state = s.look()
	}
	return nil
}

// Restart starts the installed app; the caller then ends.
func (s *Setup) Restart() error { return exec.Command("/usr/bin/open", s.target).Run() }

// Remove deletes the installed app.
func (s *Setup) Remove() error { return os.RemoveAll(s.target) }
