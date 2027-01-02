package server

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/release"
	"github.com/mycrew-online/installer/internal/setup"
)

// settings are the player's choices, kept beside the installed tools.
type settings struct {
	// UpdateSelf: the installed installer updates itself when it is opened.
	UpdateSelf bool `json:"updateSelf"`
	// UpdateTools: so do the tools and liveries.
	UpdateTools bool `json:"updateTools"`
	// Toured: the tour was taken or declined, so it no longer starts by itself.
	Toured bool `json:"toured"`
	// Intro is the intro that was last seen; a new one plays once.
	Intro string `json:"intro"`
	// Home is the order of the front page's parts, a hidden one with a "-"
	// before it, and Quick its shortcuts; nil is the page's own choice.
	Home  []string `json:"home"`
	Quick []string `json:"quick"`
	// Theme is "light" or "dark"; empty follows the system.
	Theme string `json:"theme"`
	// Branch is where versions come from, and Branches where they do for single
	// applications, by id; "installer" is the installer itself.
	Branch   string            `json:"branch"`
	Branches map[string]string `json:"branches,omitempty"`
}

// branched reports whether it's branch can be chosen: the MyCrew API has one,
// and the livery packs are released on one.
func branched(it catalog.Item) bool { return it.Source == catalog.GitHub && it.Community == "" }

// branch is the one chosen for it.
func (v settings) branch(it catalog.Item) string {
	if !branched(it) {
		return release.Stable
	}
	id := it.ID
	if id == self.ID {
		id = "installer"
	}
	if b := v.Branches[id]; b != "" {
		return b
	}
	return v.Branch
}

// tidy drops branches there are not.
func (v *settings) tidy() {
	if !slices.Contains(release.Branches, v.Branch) {
		v.Branch = release.Stable
	}
	if len(v.Intro) > 40 {
		v.Intro = ""
	}
	v.Home, v.Quick = short(v.Home), short(v.Quick)
	if v.Theme != "light" && v.Theme != "dark" {
		v.Theme = ""
	}
	maps.DeleteFunc(v.Branches, func(id, b string) bool { return !slices.Contains(release.Branches, b) })
}

// short drops a list that the page cannot have written.
func short(l []string) []string {
	if len(l) > 40 || slices.ContainsFunc(l, func(s string) bool { return s == "" || len(s) > 40 }) {
		return nil
	}
	return l
}

func (s *Server) settingsFile() string { return filepath.Join(s.cfg.Store.Dir, "settings.json") }

func (s *Server) loadSettings() settings {
	v := settings{UpdateSelf: true}
	if b, err := os.ReadFile(s.settingsFile()); err == nil {
		json.Unmarshal(b, &v) // a damaged file leaves the defaults
	}
	v.tidy()
	return v
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.settings
	// Decode writes into these.
	v.Branches, v.Home, v.Quick = maps.Clone(v.Branches), slices.Clone(v.Home), slices.Clone(v.Quick)
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&v); err != nil {
		http.Error(w, "The settings could not be read.", http.StatusBadRequest)
		return
	}
	v.tidy()
	b, _ := json.MarshalIndent(v, "", "  ")
	err := os.MkdirAll(s.cfg.Store.Dir, 0o755)
	if err == nil {
		err = os.WriteFile(s.settingsFile(), b, 0o644)
	}
	if err != nil {
		http.Error(w, "The settings could not be saved: "+explain(err), http.StatusConflict)
		return
	}
	if v.Branch != s.settings.Branch || !maps.Equal(v.Branches, s.settings.Branches) {
		clear(s.tried)
	}
	s.settings = v
	w.WriteHeader(http.StatusNoContent)
}

// check forgets what is known of the latest versions, but not answers from the
// last minute: GitHub counts requests.
func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	for id, l := range s.latest {
		if time.Since(l.at) > time.Minute {
			delete(s.latest, id)
		}
	}
	clear(s.tried)
	if s.addons != nil && time.Since(s.addons.at) > time.Minute {
		s.addons = nil
	}
	s.mu.Unlock()
	if s.cfg.Sets != nil {
		s.cfg.Sets.Refresh()
	}
	w.WriteHeader(http.StatusNoContent)
}

// auto starts the updates the player has left to the installer, each version
// once: what failed is then theirs to try again. The installer goes first, as
// it restarts.
func (s *Server) auto(items []itemState, update string) {
	s.mu.Lock()
	on := s.settings
	_, selfKnown := s.latest[s.latestKey(self)]
	s.mu.Unlock()
	first := func(key string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.tried[key] {
			return false
		}
		s.tried[key] = true
		return true
	}
	if on.UpdateSelf && s.cfg.Setup != nil && s.cfg.Setup.State() == setup.Here {
		if release.Known(s.cfg.Version) && !selfKnown {
			return // not known yet
		}
		if update != "" && !s.busy() && first(self.ID+update) {
			s.startSelfUpdate()
			return
		}
	}
	if !on.UpdateTools || s.busySelf() {
		return
	}
	for _, st := range items {
		if st.Installed != "" && st.Latest != "" && st.Installed != st.Latest && !st.SelfUpdates && len(st.Files) == 0 && st.Blocked == "" && !st.Locked && first(st.ID+st.Latest) {
			s.install(st.Item)
		}
	}
	if s.cfg.Sets != nil {
		for _, p := range s.cfg.Sets.View().Sets {
			for _, it := range p.Items {
				if it.Outdated && !it.Busy && !it.Waiting && s.cfg.Store.Blocked(catalog.Item{Community: p.Folder}) == nil && first(p.Folder+"/"+it.ID+it.SHA256) {
					s.changeSet(p.Folder, it.ID, false)
				}
			}
		}
	}
}

func (s *Server) busySelf() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[self.ID]
	return j != nil && j.Busy
}
