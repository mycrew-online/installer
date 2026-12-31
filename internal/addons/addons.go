// Package addons tells which of the simulator's add-ons have a newer version:
// each package's own version against the MyCrew API's list of latest ones. A
// version is never guessed: what cannot be compared is not reported as old.
package addons

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Path is where the API serves the list, to anyone signed in.
const Path = "/v1/dict/addon-versions"

// Latest is a row of the list.
type Latest struct {
	Folder string `json:"folder"`
	Addon  string `json:"addon"`
	Latest string `json:"latest"`
	URL    string `json:"url"`
}

// Status is an installed package on the list.
type Status struct {
	Addon     string `json:"addon"`
	Folder    string `json:"folder"`
	Installed string `json:"installed,omitempty"`
	Latest    string `json:"latest"`
	URL       string `json:"url,omitempty"`
	Outdated  bool   `json:"outdated,omitempty"`
	Unknown   bool   `json:"unknown,omitempty"` // the two do not compare
}

// Parse reads the list, refusing it whole when a row is not complete.
func Parse(b []byte) ([]Latest, error) {
	var t struct {
		Packages []Latest `json:"packages"`
	}
	bad := errors.New("The list of add-on versions could not be read.")
	if json.Unmarshal(b, &t) != nil {
		return nil, bad
	}
	for i, p := range t.Packages {
		if strings.TrimSpace(p.Folder) == "" || strings.TrimSpace(p.Latest) == "" {
			return nil, bad
		}
		if !strings.HasPrefix(p.URL, "https://") {
			t.Packages[i].URL = ""
		}
	}
	return t.Packages, nil
}

// Check looks for the listed packages in the Community folders, the outdated
// ones first.
func Check(list []Latest, communities []string) []Status {
	out := []Status{}
	for _, c := range communities {
		es, _ := os.ReadDir(c)
		for _, e := range es {
			i := slices.IndexFunc(list, func(l Latest) bool { return strings.EqualFold(l.Folder, e.Name()) })
			if i < 0 {
				continue
			}
			l := list[i]
			st := Status{Addon: l.Addon, Folder: e.Name(), Latest: l.Latest, URL: l.URL}
			if st.Addon == "" {
				st.Addon = e.Name()
			}
			var m struct {
				Version string `json:"package_version"`
			}
			if b, err := os.ReadFile(filepath.Join(c, e.Name(), "manifest.json")); err == nil {
				json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\uFEFF")), &m)
			}
			st.Installed = m.Version
			a, ok := numbers(m.Version)
			b, ok2 := numbers(l.Latest)
			st.Unknown = !ok || !ok2
			st.Outdated = !st.Unknown && slices.Compare(a, b) < 0
			out = append(out, st)
		}
	}
	slices.SortStableFunc(out, func(a, b Status) int {
		if a.Outdated != b.Outdated {
			if a.Outdated {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Addon+a.Folder, b.Addon+b.Folder)
	})
	return out
}

// numbers reads a plain dotted version, without zeros at its end.
func numbers(v string) ([]int, bool) {
	var out []int
	for _, p := range strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".") {
		n, err := strconv.ParseUint(p, 10, 31)
		if err != nil {
			return nil, false
		}
		out = append(out, int(n))
	}
	for len(out) > 0 && out[len(out)-1] == 0 {
		out = out[:len(out)-1]
	}
	return out, true
}
