// Package catalog is what the installer offers: a list built into the program,
// so nothing on the network can add an entry to it.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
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
	// Exe is the program in the zip; Console: it needs a terminal window.
	Exe     string `json:"exe,omitempty"`
	Console bool   `json:"console,omitempty"`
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
	LicenceURL  string `json:"licenceUrl,omitempty"`
}

// MCP is an MCP server's entry in an assistant's settings.
type MCP struct {
	Name string            `json:"name"`
	Env  map[string]string `json:"env,omitempty"`
}

//go:embed catalog.json
var raw []byte

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Load reads the built-in catalogue and checks it.
func Load() ([]Item, error) { return parse(raw) }

func parse(b []byte) ([]Item, error) {
	var items []Item
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	seen := map[string]bool{}
	for _, it := range items {
		switch {
		case !idPattern.MatchString(it.ID) || seen[it.ID]:
			return nil, fmt.Errorf("catalog: bad or repeated id %q", it.ID)
		case it.Name == "" || it.Licence == "":
			return nil, fmt.Errorf("catalog: %s needs a name and a licence", it.ID)
		case it.Page != "" && !strings.HasPrefix(it.Page, "http://127.0.0.1:"):
			return nil, fmt.Errorf("catalog: %s: page must be on this computer", it.ID)
		case it.Community != "" && (it.Exe != "" || !idPattern.MatchString(it.Community)):
			return nil, fmt.Errorf("catalog: %s: community must be a plain folder name, without an exe", it.ID)
		case it.Community == "" && (it.Exe == "" || filepath.Base(it.Exe) != it.Exe):
			return nil, fmt.Errorf("catalog: %s: exe must be a plain file name", it.ID)
		case it.Access != Guest && it.Access != Account:
			return nil, fmt.Errorf("catalog: %s: unknown access %q", it.ID, it.Access)
		case it.Source == GitHub && (it.Repo == "" || it.Asset == ""):
			return nil, fmt.Errorf("catalog: %s needs a repo and an asset", it.ID)
		case it.Source == MyCrew && it.Access != Account:
			return nil, fmt.Errorf("catalog: %s: the MyCrew API needs an account", it.ID)
		case it.Source != GitHub && it.Source != MyCrew:
			return nil, fmt.Errorf("catalog: %s: unknown source %q", it.ID, it.Source)
		}
		seen[it.ID] = true
	}
	return items, nil
}
