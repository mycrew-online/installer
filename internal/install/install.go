// Package install puts a release's zip on this computer, for this user only: it
// downloads it, checks its SHA-256, unpacks it beside the installed copy and
// then swaps the two, so a failure leaves the installed copy as it was.
package install

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/release"
)

const (
	record = "installed.json"
	// Limits on what is taken from the network.
	maxDownload = 2 << 30
	maxUnpacked = 4 << 30
	stallAfter  = time.Minute
)

// Installed is the record kept in an installed application's folder.
type Installed struct {
	Version string    `json:"version"`
	SHA256  string    `json:"sha256"`
	At      time.Time `json:"at"`
}

// Store is the folder the applications are installed in.
type Store struct {
	Dir  string
	HTTP *http.Client
	// Community finds the simulator's Community folder and SimRunning whether it
	// runs; both are needed for simulator packages only.
	Community  func() (string, error)
	SimRunning func() bool
}

// New is a Store in dir.
func New(dir string) *Store { return &Store{Dir: dir, HTTP: &http.Client{}} }

// Clean deletes the working folders an installer that was killed left behind.
// Only old ones: another installer may be at work now.
func (s *Store) Clean() {
	where := []string{filepath.Join(s.Dir, ".new-*"), filepath.Join(s.Dir, ".old-*")}
	if s.Community != nil {
		if c, err := s.Community(); err == nil {
			if root, err := beside(c); err == nil {
				where = append(where, filepath.Join(root, packageWork+"*"))
			}
		}
	}
	for _, pattern := range where {
		dirs, _ := filepath.Glob(pattern)
		for _, d := range dirs {
			if fi, err := os.Stat(d); err == nil && time.Since(fi.ModTime()) > 2*time.Hour {
				os.RemoveAll(d)
			}
		}
	}
}

// Path is it's folder, "" for a simulator package with no simulator.
func (s *Store) Path(it catalog.Item) string {
	if it.Community == "" {
		return filepath.Join(s.Dir, it.ID)
	}
	if s.Community == nil {
		return ""
	}
	c, err := s.Community()
	if err != nil {
		return ""
	}
	return filepath.Join(c, it.Community)
}

// Blocked is why it cannot be installed or removed now, nil when it can.
func (s *Store) Blocked(it catalog.Item) error {
	if it.Community == "" {
		return nil
	}
	if s.Community == nil || s.SimRunning == nil {
		return errors.New("Simulator packages cannot be installed here.")
	}
	c, err := s.Community()
	if err != nil {
		return err
	}
	if dir := filepath.Join(c, it.Community); s.Get(it) == nil {
		if _, err := os.Lstat(dir); err == nil {
			if !plain(dir) {
				return errLink
			}
			return ErrByHand
		}
	}
	if s.SimRunning() {
		return errSim
	}
	return nil
}

var errSim = errors.New("Close Microsoft Flight Simulator to install or remove this.")

// packageWork starts the names of working folders for simulator packages.
const packageWork = ".mycrew-installer-"

// beside is the folder the Community folder c really is in: on the same drive,
// so a package moves in at once, and not read by the simulator.
func beside(c string) (string, error) {
	real, err := realPath(c)
	if err != nil {
		return "", err
	}
	return filepath.Dir(real), nil
}

// work makes an empty working folder on the drive it goes to.
func (s *Store) work(it catalog.Item, kind string) (string, error) {
	if it.Community == "" {
		if err := os.MkdirAll(s.Dir, 0o755); err != nil {
			return "", err
		}
		return os.MkdirTemp(s.Dir, kind)
	}
	root, err := beside(filepath.Dir(s.Path(it)))
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(root, packageWork)
}

// Get is it's record, nil when it is not installed.
func (s *Store) Get(it catalog.Item) *Installed {
	dir := s.Path(it)
	if dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, record))
	if err != nil {
		return nil
	}
	var in Installed
	if json.Unmarshal(b, &in) != nil {
		return nil
	}
	return &in
}

// Install downloads r and installs it, replacing an older copy. progress is
// told the bytes downloaded so far.
func (s *Store) Install(ctx context.Context, it catalog.Item, r release.Release, progress func(int64)) error {
	if err := s.Blocked(it); err != nil {
		return err
	}
	work, err := s.work(it, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	file := filepath.Join(work, "download")
	if err := s.download(ctx, r, file, progress); err != nil {
		return err
	}
	next := filepath.Join(work, "app")
	open := unpack
	switch {
	case strings.HasSuffix(it.Asset, ".tar.gz"):
		open = untar
	case it.Single():
		open = func(file, dir string) error {
			if err := os.Mkdir(dir, 0o755); err != nil {
				return err
			}
			return rename(file, filepath.Join(dir, it.Files[0].Name))
		}
	}
	if err := open(file, next); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	needs := []string{it.Exe}
	if len(it.Files) > 0 {
		needs = nil
		for _, f := range it.Files {
			needs = append(needs, f.Name)
		}
	}
	if it.Community != "" {
		next = filepath.Join(next, it.Community)
		needs = []string{"manifest.json", "layout.json"}
	}
	for _, f := range needs {
		if fi, err := os.Stat(filepath.Join(next, f)); err != nil || !fi.Mode().IsRegular() && !(fi.IsDir() && strings.HasSuffix(f, ".app")) {
			return fmt.Errorf("The download has no %s, so it was not installed.", f)
		}
	}
	b, err := json.MarshalIndent(Installed{Version: r.Version, SHA256: r.SHA256, At: time.Now().UTC()}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(next, record), b, 0o644); err != nil {
		return err
	}
	// Again: the simulator may have been started during the download.
	if err := s.Blocked(it); err != nil {
		return err
	}
	return swap(next, s.Path(it), filepath.Join(work, "old"))
}

// swap puts next in place of dir, the old dir going to old.
func swap(next, dir, old string) error {
	had := true
	if err := rename(dir, old); errors.Is(err, os.ErrNotExist) {
		had = false
	} else if err != nil {
		return errInUse
	}
	if err := rename(next, dir); err != nil {
		if had {
			if back := rename(old, dir); back != nil {
				return errors.Join(err, back)
			}
		}
		return err
	}
	return nil
}

// Remove deletes it's folder. The folder is moved away first: a program still
// running stops that, and then nothing is deleted.
func (s *Store) Remove(it catalog.Item) error {
	if err := s.Blocked(it); err != nil {
		return err
	}
	work, err := s.work(it, ".old-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := rename(s.Path(it), filepath.Join(work, "app")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errInUse
	}
	return nil
}

var errInUse = errors.New("The installed files are in use. Close the application, and any AI assistant that uses it, then try again.")

const sharingViolation = syscall.Errno(32)

// ErrConnection is a download that broke off.
var ErrConnection = errors.New("the connection was lost")

// rename waits out a file held for a moment, as by a virus scan of new files.
func rename(from, to string) error {
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		err := os.Rename(from, to)
		held := errors.Is(err, fs.ErrPermission) || errors.Is(err, sharingViolation)
		if !held || time.Now().After(end) {
			return err
		}
	}
}

// Fetch downloads r into the file to and checks it.
func (s *Store) Fetch(ctx context.Context, r release.Release, to string, progress func(int64)) error {
	return s.download(ctx, r, to, progress)
}

func (s *Store) download(ctx context.Context, r release.Release, to string, progress func(int64)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stall := time.AfterFunc(stallAfter, cancel) // a download that stops is given up
	defer stall.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mycrew-installer")
	if r.Token != "" {
		req.Header.Set("Authorization", "Bearer "+r.Token)
	}
	// A redirect goes to a signed address elsewhere, which must not see the token.
	c := *s.HTTP
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
			return errors.New("redirected to an address without https")
		}
		req.Header.Del("Authorization")
		return nil
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the download answered %d", res.StatusCode)
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, &counter{tell: func(n int64) {
		stall.Reset(stallAfter)
		if progress != nil {
			progress(n)
		}
	}}), io.LimitReader(res.Body, maxDownload+1))
	if err != nil {
		if on := (*fs.PathError)(nil); errors.As(err, &on) {
			return err // the disk's
		}
		return fmt.Errorf("%w: %w", ErrConnection, err)
	}
	if n > maxDownload {
		return errors.New("the download is too large")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != r.SHA256 {
		return errors.New("The download was damaged or is not the published file, so nothing was installed. Try again.")
	}
	return f.Close()
}

type counter struct {
	n    int64
	tell func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	c.tell(c.n)
	return len(p), nil
}

func unpack(file, dir string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	left := int64(maxUnpacked)
	for _, e := range z.File {
		// Some Windows tools write \ in a zip, where the format wants /.
		slashed := strings.ReplaceAll(e.Name, `\`, "/")
		name := filepath.FromSlash(slashed)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("the zip has an unsafe path %q", e.Name)
		}
		to := filepath.Join(dir, name)
		switch {
		case strings.HasSuffix(slashed, "/"):
			if err := os.MkdirAll(to, 0o755); err != nil {
				return err
			}
			continue
		case !e.Mode().IsRegular():
			return fmt.Errorf("the zip has %q, which is not a plain file", e.Name)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		n, err := unpackFile(e, to, left)
		if err != nil {
			return err
		}
		left -= n
	}
	return nil
}

func unpackFile(e *zip.File, to string, limit int64) (int64, error) {
	in, err := e.Open()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if err != nil {
		return n, err
	}
	if n > limit {
		return n, errors.New("the zip unpacks to too much")
	}
	return n, out.Close()
}
