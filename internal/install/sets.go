package install

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mycrew-online/installer/internal/release"
)

// SetsURL is where the livery sets' catalogue is published.
const SetsURL = "https://github.com/mycrew-online/liveries/releases/latest/download/catalog.json"

// Files of a set's folder that are not a livery's. The state file is shared
// with the MyCrew app, so that each sees what the other installed; a folder
// without it was put there by hand and is never changed.
const (
	setState    = "mycrew-liveries.json"
	setLayout   = "layout.json"
	setManifest = "manifest.json"
	appStaging  = "mycrew-staging" // the app's working folder
)

// Sets installs single liveries out of packages too large to take whole.
type Sets struct {
	// Installed names the folders of the add-ons under a packages folder; nil:
	// they are not looked for.
	Installed func(packages string) []string
	Store     *Store
	URL       string
	Explain   func(error) string // an error in words for the screen

	mu      sync.Mutex
	sets    []set
	err     error
	at      time.Time
	loading bool
	missing map[string][]string
	own     []string // folders in Community with a record
	checked time.Time
	queue   []*change // the first is under way
	failed  map[string]string
}

type set struct {
	Folder   string `json:"folder"`
	Title    string `json:"title"`
	Sim      string `json:"sim"`
	Requires []struct {
		Name    string   `json:"name"`
		Folders []string `json:"folders"` // beginnings of package folder names
	} `json:"requires"`
	Manifest map[string]any `json:"manifest"`
	Items    []livery       `json:"items"`
}

type livery struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	Size     int64  `json:"size"`
	Unpacked int64  `json:"unpacked"`
	SHA256   string `json:"sha256"`
	URL      string `json:"url"` // may be relative to the catalogue
}

type change struct {
	set    set
	item   livery
	remove bool
	done   int64
	ctx    context.Context
	cancel context.CancelFunc
}

type setRecord struct {
	Items map[string]setItem `json:"items"`
}

type setItem struct {
	SHA256 string   `json:"sha256"`
	Files  []string `json:"files"` // from the set's folder, with /
}

// SetsView is what the page shows.
type SetsView struct {
	Checking bool      `json:"checking,omitempty"`
	Problem  string    `json:"problem,omitempty"`
	Blocked  string    `json:"blocked,omitempty"`
	Sets     []SetView `json:"sets"`
}

// SetView is one set. Blocked is why it cannot be changed, Missing the add-ons
// it needs that were not found.
type SetView struct {
	Folder  string       `json:"folder"`
	Title   string       `json:"title"`
	Blocked string       `json:"blocked,omitempty"`
	ByHand  bool         `json:"byHand,omitempty"` // it can be taken over
	Missing []string     `json:"missing,omitempty"`
	Needs   []string     `json:"needs,omitempty"` // all the add-ons it needs
	Items   []LiveryView `json:"items"`
}

// LiveryView is one livery.
type LiveryView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Type      string `json:"type,omitempty"`
	Size      int64  `json:"size"`
	Installed bool   `json:"installed,omitempty"`
	Outdated  bool   `json:"outdated,omitempty"`
	SHA256    string `json:"-"`
	Waiting   bool   `json:"waiting,omitempty"`
	Busy      bool   `json:"busy,omitempty"`
	Done      int64  `json:"done,omitempty"`
	Cancel    bool   `json:"cancel,omitempty"` // it can still be called off
	Error     string `json:"error,omitempty"`
}

var (
	setFolder = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)
	setID     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	setSHA    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Busy reports whether anything is being changed or waits for it.
func (s *Sets) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue) > 0
}

// blocked is why nothing can be changed now.
func (s *Sets) blocked() error {
	if s.Store.Community == nil || s.Store.SimRunning == nil {
		return errors.New("Simulator packages cannot be installed here.")
	}
	if _, err := s.Store.Community(); err != nil {
		return err
	}
	if s.Store.SimRunning() {
		return errors.New("Close Microsoft Flight Simulator to install or remove these.")
	}
	return nil
}

// View never waits for the network: the catalogue is fetched meanwhile.
func (s *Sets) View() SetsView {
	s.mu.Lock()
	defer s.mu.Unlock()
	keep := 10 * time.Minute
	if s.err != nil {
		keep = 30 * time.Second
	}
	if !s.loading && time.Since(s.at) > keep {
		s.loading = true
		go s.load()
	}
	v := SetsView{Checking: s.at.IsZero(), Sets: []SetView{}}
	if s.err != nil && s.sets == nil {
		v.Problem = s.Explain(s.err)
	}
	if err := s.blocked(); err != nil {
		v.Blocked = err.Error()
	}
	community := ""
	if s.Store.Community != nil {
		community, _ = s.Store.Community()
	}
	if community != "" && time.Since(s.checked) > time.Minute {
		if s.Installed != nil {
			s.missing = missing(s.Installed(filepath.Dir(community)), s.sets)
		}
		s.checked = time.Now()
		s.own = nil
		files, _ := filepath.Glob(filepath.Join(community, "*", setState))
		for _, f := range files {
			s.own = append(s.own, filepath.Base(filepath.Dir(f)))
		}
	}
	sets := s.sets
	if !v.Checking {
		sets = s.withInstalled(community)
	}
	for _, p := range sets {
		pv := SetView{Folder: p.Folder, Title: p.Title, Missing: s.missing[p.Folder]}
		for _, r := range p.Requires {
			pv.Needs = append(pv.Needs, r.Name)
		}
		var rec setRecord
		if community != "" {
			var err error
			if rec, err = readSet(filepath.Join(community, p.Folder)); err != nil {
				pv.Blocked, pv.ByHand = err.Error(), errors.Is(err, ErrByHand)
			}
		}
		for _, it := range p.Items {
			got, ok := rec.Items[it.ID]
			iv := LiveryView{ID: it.ID, Title: it.Title, Type: it.Type, Size: it.Size, SHA256: it.SHA256, Installed: ok, Outdated: ok && it.SHA256 != "" && got.SHA256 != it.SHA256, Error: s.failed[p.Folder+"/"+it.ID]}
			for i, c := range s.queue {
				if c.set.Folder == p.Folder && c.item.ID == it.ID {
					iv.Busy, iv.Waiting, iv.Done = i == 0, i > 0, c.done
					iv.Cancel = i > 0 || !c.remove
				}
			}
			pv.Items = append(pv.Items, iv)
		}
		v.Sets = append(v.Sets, pv)
	}
	return v
}

// withInstalled is the catalogue and the installed liveries it does not have:
// it may not be reachable, or no longer list them, and they can be removed.
// Those have no download. s.mu is held.
func (s *Sets) withInstalled(community string) []set {
	sets := slices.Clone(s.sets)
	for _, folder := range s.own {
		rec, err := readSet(filepath.Join(community, folder))
		if err != nil || !setFolder.MatchString(folder) {
			continue
		}
		at := slices.IndexFunc(sets, func(p set) bool { return p.Folder == folder })
		if at < 0 {
			at = len(sets)
			sets = append(sets, set{Folder: folder, Title: folder})
		}
		p := &sets[at]
		p.Items = slices.Clone(p.Items)
		for _, id := range slices.Sorted(maps.Keys(rec.Items)) {
			if !slices.ContainsFunc(p.Items, func(it livery) bool { return it.ID == id }) {
				title := id
				if id == handItem {
					title = "Everything you added yourself"
				}
				p.Items = append(p.Items, livery{ID: id, Title: title})
			}
		}
		if len(p.Items) == 0 {
			sets = slices.Delete(sets, at, at+1)
		}
	}
	return sets
}

// Cancel calls off a livery that waits or is being downloaded.
func (s *Sets) Cancel(folder, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.queue {
		if c.set.Folder != folder || c.item.ID != id {
			continue
		}
		if i > 0 {
			c.cancel()
			s.queue = slices.Delete(s.queue, i, i+1)
		} else if !c.remove {
			c.cancel() // work goes on to the next
		}
		return
	}
}

// Refresh has the next View fetch the catalogue again.
func (s *Sets) Refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.at) > time.Minute {
		s.at = time.Time{}
	}
}

func (s *Sets) load() {
	sets, err := s.fetch()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loading, s.at, s.err, s.checked = false, time.Now(), err, time.Time{}
	if err == nil {
		s.sets = sets
	}
}

func (s *Sets) fetch() ([]set, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mycrew-installer")
	res, err := s.Store.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("The list of liveries could not be read (%d).", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	return parseSets(b, s.URL)
}

// parseSets reads a catalogue, refusing one that must not be acted on.
func parseSets(b []byte, from string) ([]set, error) {
	var c struct {
		Version  int   `json:"version"`
		Packages []set `json:"packages"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("The list of liveries could not be read: %w", err)
	}
	if c.Version != 1 {
		return nil, errors.New("The list of liveries needs a newer installer.")
	}
	base, err := url.Parse(from)
	if err != nil {
		return nil, err
	}
	bad := func(what string) ([]set, error) {
		return nil, fmt.Errorf("The list of liveries has a bad entry: %q.", what)
	}
	var out []set
	folders := map[string]bool{}
	for _, p := range c.Packages {
		if p.Sim != "2024" {
			continue
		}
		if !setFolder.MatchString(p.Folder) || folders[p.Folder] || p.Manifest == nil {
			return bad(p.Folder)
		}
		folders[p.Folder] = true
		ids := map[string]bool{}
		for i := range p.Items {
			it := &p.Items[i]
			u, err := base.Parse(it.URL)
			if err != nil || !setID.MatchString(it.ID) || ids[it.ID] || !setSHA.MatchString(it.SHA256) || it.Size <= 0 || it.Unpacked <= 0 || it.Unpacked > maxUnpacked || u.Scheme != base.Scheme || u.Host != base.Host {
				return bad(p.Folder + "/" + it.ID)
			}
			ids[it.ID], it.URL = true, u.String()
		}
		out = append(out, p)
	}
	return out, nil
}

// missing finds, for each set, the required add-ons that are not among the
// folders named.
func missing(names []string, sets []set) map[string][]string {
	// Liveries are often named after the add-on they are for.
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return strings.Contains(strings.ToLower(n), "liver") })
	out := map[string][]string{}
	for _, p := range sets {
		for _, r := range p.Requires {
			if !slices.ContainsFunc(names, func(n string) bool {
				return slices.ContainsFunc(r.Folders, func(f string) bool { return strings.HasPrefix(strings.ToLower(n), strings.ToLower(f)) })
			}) {
				out[p.Folder] = append(out[p.Folder], r.Name)
			}
		}
	}
	return out
}

// Do installs, updates or removes a livery, after what was asked before.
func (s *Sets) Do(folder, id string, remove bool) error {
	if err := s.blocked(); err != nil {
		return err
	}
	community, err := s.Store.Community()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := &change{remove: remove}
	for _, p := range s.withInstalled(community) {
		for _, it := range p.Items {
			if p.Folder == folder && it.ID == id {
				c.set, c.item = p, it
			}
		}
	}
	if c.item.ID == "" {
		return errors.New("That livery is not in the list.")
	}
	if c.item.URL == "" && !remove {
		return errors.New("That livery is no longer published.")
	}
	if _, err := readSet(filepath.Join(community, folder)); err != nil {
		return err
	}
	for _, q := range s.queue {
		if q.set.Folder == folder && q.item.ID == id {
			return errors.New(c.item.Title + " is already being installed or removed.")
		}
	}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	delete(s.failed, folder+"/"+id)
	s.queue = append(s.queue, c)
	if len(s.queue) == 1 {
		go s.work()
	}
	return nil
}

// work goes through the queue, one livery at a time.
func (s *Sets) work() {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.mu.Unlock()
			return
		}
		c := s.queue[0]
		s.mu.Unlock()
		err := s.run(c)
		s.mu.Lock()
		called := c.ctx.Err() != nil
		c.cancel()
		if err != nil && !called {
			if s.failed == nil {
				s.failed = map[string]string{}
			}
			s.failed[c.set.Folder+"/"+c.item.ID] = s.Explain(err)
		}
		s.queue = s.queue[1:]
		s.mu.Unlock()
	}
}

func (s *Sets) run(c *change) error {
	if err := s.blocked(); err != nil {
		return err
	}
	community, err := s.Store.Community()
	if err != nil {
		return err
	}
	root, err := beside(community)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(root, packageWork)
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	next := filepath.Join(work, "new")
	var files []string
	if !c.remove {
		file := filepath.Join(work, "livery.zip")
		if err := s.Store.download(c.ctx, release.Release{URL: c.item.URL, SHA256: c.item.SHA256}, file, func(n int64) {
			s.mu.Lock()
			c.done = n
			s.mu.Unlock()
		}); err != nil {
			return err
		}
		if files, err = unpackLivery(file, next, c.item.Unpacked); err != nil {
			return err
		}
		os.Remove(file)
		if err := c.ctx.Err(); err != nil {
			return err
		}
		// Again: the simulator may have been started during the download.
		if err := s.blocked(); err != nil {
			return err
		}
	}
	if c.set.Manifest == nil { // not in the catalogue: what it has stays
		if b, err := os.ReadFile(filepath.Join(community, c.set.Folder, setManifest)); err != nil || json.Unmarshal(b, &c.set.Manifest) != nil || c.set.Manifest == nil {
			return errors.New("The package's manifest.json could not be read, so nothing was changed.")
		}
	}
	return changeSet(filepath.Join(community, c.set.Folder), c.set, c.item, next, files, filepath.Join(work, "old"))
}

// unpackLivery unpacks a livery, which may hold an aircraft's files only: other
// folders of a package can run code in the simulator.
func unpackLivery(file, dir string, size int64) ([]string, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var files []string
	left := size
	for _, e := range z.File {
		if strings.HasSuffix(e.Name, "/") {
			continue
		}
		if !liveryPath(e.Name) || !e.Mode().IsRegular() {
			return nil, fmt.Errorf("The download has an unexpected file %q, so it was not installed.", e.Name)
		}
		to := filepath.Join(dir, filepath.FromSlash(e.Name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		n, err := unpackFile(e, to, left)
		if err != nil {
			return nil, err
		}
		left -= n
		files = append(files, e.Name)
	}
	if left != 0 || len(files) == 0 {
		return nil, errors.New("The download is not complete, so it was not installed.")
	}
	return files, nil
}

func liveryPath(p string) bool {
	return !strings.ContainsAny(p, `\:`) && path.Clean(p) == p && filepath.IsLocal(filepath.FromSlash(p)) && strings.HasPrefix(strings.ToLower(p), "simobjects/")
}

// readSet reads a set's record: an empty one when the folder does not exist,
// ErrByHand when it is not ours to change.
func readSet(dir string) (setRecord, error) {
	rec := setRecord{Items: map[string]setItem{}}
	_, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	// A link leads to files that are kept elsewhere.
	if !plain(dir) {
		return rec, errLink
	}
	b, err := os.ReadFile(filepath.Join(dir, setState))
	if err != nil || json.Unmarshal(b, &rec) != nil {
		return setRecord{}, ErrByHand
	}
	if rec.Items == nil {
		rec.Items = map[string]setItem{}
	}
	for _, it := range rec.Items {
		for _, f := range it.Files {
			if !liveryPath(f) {
				return setRecord{}, ErrByHand
			}
		}
	}
	return rec, nil
}

// changeSet replaces a livery's files in the set at dir with files, moved from
// next; no files removes it. The files it had go to old. After a failure the
// set is as it was.
func changeSet(dir string, p set, it livery, next string, files []string, old string) (err error) {
	rec, err := readSet(dir)
	if err != nil {
		return err
	}
	had := slices.Clone(rec.Items[it.ID].Files)
	if it.ID != handItem {
		had = append(had, fromHand(rec, files)...)
	}
	mine := map[string]bool{}
	for _, f := range had {
		mine[strings.ToLower(f)] = true
	}
	for _, f := range files {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f))); err == nil && !mine[strings.ToLower(f)] {
			return fmt.Errorf("%s is already in the package and does not belong to this livery.", f)
		}
	}
	_, statErr := os.Lstat(dir)
	created := errors.Is(statErr, fs.ErrNotExist)
	own := []string{setState, setLayout, setManifest}
	before := map[string][]byte{}
	for _, f := range own {
		if b, err := os.ReadFile(filepath.Join(dir, f)); err == nil {
			before[f] = b
		}
	}
	type move struct{ from, to string }
	var moved []move
	mv := func(from, to string) error {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := rename(from, to); err != nil {
			return errInUse
		}
		moved = append(moved, move{from, to})
		return nil
	}
	defer func() {
		if err == nil {
			return
		}
		for _, m := range slices.Backward(moved) {
			if back := rename(m.to, m.from); back != nil {
				err = errors.Join(err, fmt.Errorf("%s could not be put back: %w", m.from, back))
			}
		}
		for _, f := range own {
			if b, ok := before[f]; ok {
				os.WriteFile(filepath.Join(dir, f), b, 0o644)
			} else {
				os.Remove(filepath.Join(dir, f))
			}
		}
		prune(dir, files)
		if created {
			os.Remove(dir)
		}
	}()
	// If the computer stops half way, the record must still own every file: the
	// livery then shows as outdated, and updating or removing it puts it right.
	all := slices.Clone(had)
	for _, f := range files {
		if !mine[strings.ToLower(f)] {
			all = append(all, f)
		}
	}
	rec.Items[it.ID] = setItem{Files: all}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, setState), rec); err != nil {
		return err
	}
	for _, f := range had {
		from := filepath.Join(dir, filepath.FromSlash(f))
		if _, err := os.Lstat(from); errors.Is(err, fs.ErrNotExist) {
			continue // deleted by hand
		}
		if err := mv(from, filepath.Join(old, filepath.FromSlash(f))); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err := mv(filepath.Join(next, filepath.FromSlash(f)), filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			return err
		}
	}
	delete(rec.Items, it.ID)
	if len(files) > 0 {
		rec.Items[it.ID] = setItem{SHA256: it.SHA256, Files: files}
	}
	prune(dir, had)
	if len(rec.Items) == 0 {
		for _, f := range own {
			if err := os.Remove(filepath.Join(dir, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		os.Remove(dir) // stays when something else is in it
		return nil
	}
	if err := writeJSON(filepath.Join(dir, setState), rec); err != nil {
		return err
	}
	return describe(dir, p.Manifest)
}

// prune removes the folders files were in, where they are empty now.
func prune(dir string, files []string) {
	for _, f := range files {
		for d := path.Dir(f); d != "."; d = path.Dir(d) {
			if os.Remove(filepath.Join(dir, filepath.FromSlash(d))) != nil {
				break
			}
		}
	}
}

// describe writes what the simulator reads: the list of the package's files,
// and its manifest with their total size.
func describe(dir string, manifest map[string]any) error {
	type entry struct {
		Path string `json:"path"`
		Size int64  `json:"size"`
		Date int64  `json:"date"`
	}
	var list []entry
	var total int64
	err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir() && rel == appStaging:
			return filepath.SkipDir
		case d.IsDir(), rel == setState, rel == setLayout, rel == setManifest, strings.HasSuffix(rel, ".tmp"):
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		// Windows file time: 100 ns steps since 1601.
		list = append(list, entry{rel, fi.Size(), fi.ModTime().UnixNano()/100 + 116444736000000000})
		total += fi.Size()
		return nil
	})
	if err != nil {
		return err
	}
	slices.SortFunc(list, func(a, b entry) int { return cmp.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path)) })
	if err := writeJSON(filepath.Join(dir, setLayout), map[string]any{"content": list}); err != nil {
		return err
	}
	m := maps.Clone(manifest)
	m["total_package_size"] = fmt.Sprintf("%020d", total)
	return writeJSON(filepath.Join(dir, setManifest), m)
}

func writeJSON(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(name+".tmp", b, 0o644); err != nil {
		return err
	}
	return rename(name+".tmp", name)
}
