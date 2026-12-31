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
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/release"
)

const (
	record = "installed.json"
	// Limits on what is taken from the network.
	maxDownload = 2 << 30
	maxUnpacked = 4 << 30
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
}

// New is a Store in dir.
func New(dir string) *Store { return &Store{Dir: dir, HTTP: &http.Client{}} }

// Clean deletes the working folders an installer that was killed left behind.
// Only old ones: another installer may be at work now.
func (s *Store) Clean() {
	for _, pattern := range []string{".new-*", ".old-*"} {
		dirs, _ := filepath.Glob(filepath.Join(s.Dir, pattern))
		for _, d := range dirs {
			if fi, err := os.Stat(d); err == nil && time.Since(fi.ModTime()) > 2*time.Hour {
				os.RemoveAll(d)
			}
		}
	}
}

// Path is it's folder.
func (s *Store) Path(it catalog.Item) string { return filepath.Join(s.Dir, it.ID) }

// Get is it's record, nil when it is not installed.
func (s *Store) Get(it catalog.Item) *Installed {
	b, err := os.ReadFile(filepath.Join(s.Path(it), record))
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
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(s.Dir, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	file := filepath.Join(work, "download.zip")
	if err := s.download(ctx, r, file, progress); err != nil {
		return err
	}
	next := filepath.Join(work, "app")
	if err := unpack(file, next); err != nil {
		return err
	}
	if fi, err := os.Stat(filepath.Join(next, it.Exe)); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("the download has no %s", it.Exe)
	}
	b, err := json.MarshalIndent(Installed{Version: r.Version, SHA256: r.SHA256, At: time.Now().UTC()}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(next, record), b, 0o644); err != nil {
		return err
	}
	return swap(next, s.Path(it), filepath.Join(work, "old"))
}

// swap puts next in place of dir, the old dir going to old.
func swap(next, dir, old string) error {
	had := true
	if err := os.Rename(dir, old); errors.Is(err, os.ErrNotExist) {
		had = false
	} else if err != nil {
		return inUse(err)
	}
	if err := os.Rename(next, dir); err != nil {
		if had {
			if back := os.Rename(old, dir); back != nil {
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
	work, err := os.MkdirTemp(s.Dir, ".old-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := os.Rename(s.Path(it), filepath.Join(work, "app")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return inUse(err)
	}
	return nil
}

func inUse(err error) error {
	return fmt.Errorf("could not replace the installed files; close the application and try again: %w", err)
}

func (s *Store) download(ctx context.Context, r release.Release, to string, progress func(int64)) error {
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
	n, err := io.Copy(io.MultiWriter(f, h, &counter{tell: progress}), io.LimitReader(res.Body, maxDownload+1))
	if err != nil {
		return err
	}
	if n > maxDownload {
		return errors.New("the download is too large")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != r.SHA256 {
		return fmt.Errorf("the download does not match its checksum (got %s, want %s); nothing was installed", got, r.SHA256)
	}
	return f.Close()
}

type counter struct {
	n    int64
	tell func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	if c.tell != nil {
		c.tell(c.n)
	}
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
		name := filepath.FromSlash(e.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("the zip has an unsafe path %q", e.Name)
		}
		to := filepath.Join(dir, name)
		switch {
		case e.FileInfo().IsDir():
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
