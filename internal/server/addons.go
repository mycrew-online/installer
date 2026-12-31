package server

import (
	"context"
	"errors"
	"time"

	"github.com/mycrew-online/installer/internal/addons"
	"github.com/mycrew-online/installer/internal/release"
	"github.com/mycrew-online/installer/internal/sim"
)

// addonList is the MyCrew API's list of latest add-on versions and what it
// says about the installed ones.
type addonList struct {
	token   string // whose answer it is
	loading bool
	at      time.Time
	err     error
	found   []addons.Status
}

type addonsView struct {
	Checking bool            `json:"checking,omitempty"`
	Problem  string          `json:"problem,omitempty"`
	Items    []addons.Status `json:"items"`
}

// addonsView is nil for a guest: the list is for those signed in. It does not
// wait for the network.
func (s *Server) addonsView(token string, sims []sim.Found) *addonsView {
	if token == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.addons == nil || s.addons.token != token {
		s.addons = &addonList{token: token}
	}
	l := s.addons
	keep := fresh
	if l.err != nil {
		keep = retry
	}
	if !l.loading && time.Since(l.at) > keep {
		l.loading = true
		var folders []string
		for _, f := range sims {
			if f.Community != "" {
				folders = append(folders, f.Community)
			}
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			list, err := s.cfg.Finder.Addons(ctx, token)
			found := addons.Check(list, folders)
			s.mu.Lock()
			defer s.mu.Unlock()
			l.loading, l.at, l.err = false, time.Now(), err
			if err == nil {
				l.found = found
			}
		}()
	}
	v := &addonsView{Checking: l.at.IsZero(), Items: l.found}
	if errors.Is(l.err, release.ErrNone) {
		v.Problem = "MyCrew has no list of add-on versions yet."
	} else if l.err != nil {
		v.Problem = explain(l.err)
	}
	return v
}

// sims are the simulators found, looked for every few seconds.
func (s *Server) sims() []sim.Found {
	if s.cfg.Detect == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.detected) > 4*time.Second {
		s.found, s.detected = s.cfg.Detect(), time.Now()
	}
	return s.found
}
