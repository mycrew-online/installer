// Package sim finds Microsoft Flight Simulator 2024 on this computer: its
// Community folder, and whether it is running.
package sim

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrNotFound: no installation was found.
var ErrNotFound = errors.New("Microsoft Flight Simulator 2024 was not found on this computer")

// Community is the 2024 simulator's Community folder. With both the Steam and
// the Microsoft Store version, it is the one used last.
func Community() (string, error) {
	var found string
	var used time.Time
	for _, cfg := range []string{
		filepath.Join(os.Getenv("APPDATA"), "Microsoft Flight Simulator 2024", "UserCfg.opt"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", "Microsoft.Limitless_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"),
	} {
		fi, err := os.Stat(cfg)
		if err != nil || !filepath.IsAbs(cfg) {
			continue
		}
		packages := packagesPath(cfg)
		if packages == "" {
			continue
		}
		dir := filepath.Join(packages, "Community")
		if d, err := os.Stat(dir); err != nil || !d.IsDir() {
			continue
		}
		if found == "" || fi.ModTime().After(used) {
			found, used = dir, fi.ModTime()
		}
	}
	if found == "" {
		return "", ErrNotFound
	}
	return found, nil
}

// packagesPath reads the line InstalledPackagesPath "C:\…\Packages".
func packagesPath(cfg string) string {
	f, err := os.Open(cfg)
	if err != nil {
		return ""
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "InstalledPackagesPath"); ok {
			if p := strings.Trim(strings.TrimSpace(rest), `"`); filepath.IsAbs(p) {
				return p
			}
		}
	}
	return ""
}

// Found is a simulator on this computer that programs can talk to through
// SimConnect.
type Found struct {
	Name      string `json:"name"`
	Store     string `json:"store,omitempty"`
	Community string `json:"community,omitempty"` // its add-on folder, MSFS only
	Dir       string `json:"dir,omitempty"`       // its program folder, where known
	Running   bool   `json:"running,omitempty"`
}

// Addon is a package installed in the simulator.
type Addon struct {
	Folder    string `json:"folder"`
	Title     string `json:"title"`
	Creator   string `json:"creator,omitempty"`
	Version   string `json:"version,omitempty"`
	Community bool   `json:"community,omitempty"` // the player put it there
}
