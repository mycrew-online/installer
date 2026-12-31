package install

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
)

// HandVersion stands for the version of something put there by hand.
const HandVersion = "added by hand"

// handItem owns what was in a set's folder before it was managed here.
const handItem = "added-by-hand"

// ErrByHand: a package was put into Community by hand. It is left alone until
// the player has it managed here.
var ErrByHand = errors.New("You added this yourself, so it is left alone. The installer can take it over: nothing changes in it until you update or remove it.")

var errLink = errors.New("This folder is a link to files kept elsewhere, so it is left alone.")

// plain reports whether dir is a folder and not a link to one.
func plain(dir string) bool {
	fi, err := os.Lstat(dir)
	return err == nil && fi.IsDir() && fi.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0
}

// Adopt takes over a package that was put into Community by hand. Only the
// record is written.
func (s *Store) Adopt(it catalog.Item) error {
	if err := s.Blocked(it); !errors.Is(err, ErrByHand) {
		return cmpErr(err, errors.New(it.Name+" is not there, or is managed already."))
	}
	if s.SimRunning() {
		return errSim
	}
	b, _ := json.MarshalIndent(Installed{Version: HandVersion, At: time.Now().UTC()}, "", "  ")
	return os.WriteFile(filepath.Join(s.Path(it), record), b, 0o644)
}

func cmpErr(err, other error) error {
	if err != nil {
		return err
	}
	return other
}

// Adopt takes over a set's folder that was filled by hand: its liveries become
// one entry, out of which those of the catalogue move when they are installed.
func (s *Sets) Adopt(folder string) error {
	if err := s.blocked(); err != nil {
		return err
	}
	community, err := s.Store.Community()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.ContainsFunc(s.sets, func(p set) bool { return p.Folder == folder }) {
		return errors.New("That set is not in the list.")
	}
	dir := filepath.Join(community, folder)
	if _, err := readSet(dir); !errors.Is(err, ErrByHand) {
		return cmpErr(err, errors.New("This set is managed already."))
	}
	if _, err := os.Lstat(filepath.Join(dir, setState)); err == nil {
		return errors.New("The record in this folder is damaged, so it is left alone.")
	}
	var files []string
	err = filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if rel = filepath.ToSlash(rel); err == nil && liveryPath(rel) {
			if !d.Type().IsRegular() {
				return errLink
			}
			files = append(files, rel)
		}
		return err
	})
	if err != nil {
		return err
	}
	s.checked = time.Time{} // look again which folders have a record
	return writeJSON(filepath.Join(dir, setState), setRecord{Items: map[string]setItem{handItem: {Files: files}}})
}

// fromHand moves those of files that were added by hand out of that entry.
func fromHand(rec setRecord, files []string) (taken []string) {
	hand, ok := rec.Items[handItem]
	if !ok {
		return nil
	}
	want := map[string]bool{}
	for _, f := range files {
		want[strings.ToLower(f)] = true
	}
	var rest []string
	for _, f := range hand.Files {
		if want[strings.ToLower(f)] {
			taken = append(taken, f)
		} else {
			rest = append(rest, f)
		}
	}
	if rec.Items[handItem] = (setItem{Files: rest}); len(rest) == 0 {
		delete(rec.Items, handItem)
	}
	return taken
}

// Elsewhere is where else on this computer it is installed, in words; "" when
// it was not found.
func (s *Store) Elsewhere(it catalog.Item) string {
	if it.AppX != "" && runtime.GOOS == "windows" {
		if found, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", it.AppX+"_*")); len(found) > 0 {
			return "as a Windows app, in the Start menu"
		}
	}
	if it.Exe == "" || strings.HasSuffix(it.Exe, ".app") {
		return ""
	}
	p, err := exec.LookPath(it.Exe)
	if err != nil || strings.HasPrefix(strings.ToLower(p), strings.ToLower(s.Dir)) {
		return ""
	}
	return "in " + filepath.Dir(p)
}
