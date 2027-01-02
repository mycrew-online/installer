// Package catalog is what the installer offers: a list built into the program,
// so nothing on the network can add an entry to it.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Who an entry is offered to.
const (
	Guest   = "guest"   // everyone, no sign-in
	Account = "account" // signed in with a MyCrew account
)

// Where an entry's files come from.
const (
	GitHub = "github" // the latest release of a public repository
	MyCrew = "mycrew" // the MyCrew API, as the signed-in player
)

// Item is one application on offer.
type Item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is the line above the name.
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	Access  string `json:"access"`
	Source  string `json:"source"`
	// Repo and Asset (a pattern, as path.Match) find the zip of a GitHub entry.
	Repo  string `json:"repo,omitempty"`
	Asset string `json:"asset,omitempty"`
	// TagPrefix picks the newest release whose tag starts so, for a repository
	// that releases several things; "" is its latest release.
	TagPrefix string `json:"tagPrefix,omitempty"`
	// Community, when set, is the simulator package in the zip: that folder goes
	// into the simulator's Community folder, and there is no program to open.
	Community string `json:"community,omitempty"`
	// Plane is the aircraft a livery pack is shown with, an id of the page's
	// list, and Type the one of its family.
	Plane string `json:"plane,omitempty"`
	Type  string `json:"type,omitempty"`
	// Exe is the program in the zip; Console: it needs a terminal window.
	Exe     string `json:"exe,omitempty"`
	Console bool   `json:"console,omitempty"`
	// Needs are looked for on this computer, to suggest the entry or to say what
	// is missing.
	Needs []Need `json:"needs,omitempty"`
	// Files, instead of a program, are handed to the application they belong to,
	// OpensWith, which asks the player what to do with them.
	Files     []File `json:"files,omitempty"`
	OpensWith string `json:"opensWith,omitempty"`
	// Args go to Exe when the installer opens it.
	Args []string `json:"args,omitempty"`
	// Page is where the program shows itself: opened in the browser once the
	// program answers there. On this computer only.
	Page string `json:"page,omitempty"`
	// StartedByOthers: another program starts it, so no Open button.
	StartedByOthers bool `json:"startedByOthers,omitempty"`
	// MCP is how an AI assistant starts it, for the settings to copy.
	MCP *MCP `json:"mcp,omitempty"`
	// SelfUpdates: once installed it updates itself, so no Update button.
	SelfUpdates bool   `json:"selfUpdates,omitempty"`
	Docs        string `json:"docs,omitempty"`
	Requires    string `json:"requires,omitempty"`
	Licence     string `json:"licence"`
	// Game puts it on the page of games.
	Game bool `json:"game,omitempty"`
	// AppX is its name as a packaged Windows app, to find one installed so.
	AppX string `json:"appx,omitempty"`
	// On is what differs on another system than Windows, by GOOS, with {arch} for
	// the processor in Asset; without an entry for it, it is not offered there.
	On         map[string]json.RawMessage `json:"on,omitempty"`
	LicenceURL string                     `json:"licenceUrl,omitempty"`
}

// Single reports whether the download is the entry's one file itself, and not
// an archive.
func (it Item) Single() bool {
	return len(it.Files) == 1 && !strings.HasSuffix(it.Asset, ".zip") && !strings.HasSuffix(it.Asset, ".tar.gz")
}

// Need is something else an entry works with. Kind is one of package found;
// For is what it is needed for, when the entry is of use without it.
type Need struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	For  string `json:"for,omitempty"`
	URL  string `json:"url,omitempty"` // how to get it
}

// File is one of an entry's files: Label is its button, under the heading Group.
type File struct {
	Label string `json:"label"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
}

// MCP is an MCP server's entry in an assistant's settings.
type MCP struct {
	Name string            `json:"name"`
	Env  map[string]string `json:"env,omitempty"`
}

//go:embed catalog.json
var raw []byte

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Load reads the built-in catalogue for a system and checks it.
func Load(goos, goarch string) ([]Item, error) {
	items, err := parse(raw)
	if err != nil || goos == "windows" {
		return items, err
	}
	return on(items, goos, goarch)
}

func on(items []Item, goos, goarch string) ([]Item, error) {
	here := []Item{}
	for _, it := range items {
		diff, ok := it.On[goos]
		if !ok {
			continue
		}
		if err := json.Unmarshal(diff, &it); err != nil {
			return nil, fmt.Errorf("catalog: %s on %s: %w", it.ID, goos, err)
		}
		it.Asset, it.On = strings.ReplaceAll(it.Asset, "{arch}", goarch), nil
		here = append(here, it)
	}
	return here, check(here)
}

func parse(b []byte) ([]Item, error) {
	var items []Item
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	return items, check(items)
}

func check(items []Item) error {
	seen := map[string]bool{}
	for _, it := range items {
		switch {
		case !idPattern.MatchString(it.ID) || seen[it.ID]:
			return fmt.Errorf("catalog: bad or repeated id %q", it.ID)
		case it.Name == "" || it.Licence == "":
			return fmt.Errorf("catalog: %s needs a name and a licence", it.ID)
		case it.Page != "" && !strings.HasPrefix(it.Page, "http://127.0.0.1:"):
			return fmt.Errorf("catalog: %s: page must be on this computer", it.ID)
		case (it.Community == "") != (it.Plane == ""):
			return fmt.Errorf("catalog: %s: a livery pack needs its plane, and only that has one", it.ID)
		case it.Community != "" && (it.Exe != "" || !idPattern.MatchString(it.Community)):
			return fmt.Errorf("catalog: %s: community must be a plain folder name, without an exe", it.ID)
		case len(it.Files) > 0 && (it.Exe != "" || it.Community != "" || it.OpensWith == "" || slices.ContainsFunc(it.Files, func(f File) bool { return f.Label == "" || f.Name == "" || filepath.Base(f.Name) != f.Name })):
			return fmt.Errorf("catalog: %s: files must be plain names with a label and what opens them, without an exe", it.ID)
		case it.Community == "" && len(it.Files) == 0 && (it.Exe == "" || filepath.Base(it.Exe) != it.Exe):
			return fmt.Errorf("catalog: %s: exe must be a plain file name", it.ID)
		case it.Access != Guest && it.Access != Account:
			return fmt.Errorf("catalog: %s: unknown access %q", it.ID, it.Access)
		case it.Source == GitHub && (it.Repo == "" || it.Asset == ""):
			return fmt.Errorf("catalog: %s needs a repo and an asset", it.ID)
		case it.Source == MyCrew && it.Access != Account:
			return fmt.Errorf("catalog: %s: the MyCrew API needs an account", it.ID)
		case it.Source != GitHub && it.Source != MyCrew:
			return fmt.Errorf("catalog: %s: unknown source %q", it.ID, it.Source)
		}
		seen[it.ID] = true
	}
	return nil
}
