// Package release finds the latest build of a catalogue entry: its version, and
// the zip with its checksum. A build without a checksum is refused.
package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
)

// Release is one downloadable build.
type Release struct {
	Version string `json:"version"`
	URL     string `json:"-"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	// Token, when set, goes with the request for URL and nowhere else.
	Token string `json:"-"`
}

// ErrNone: nothing is published for this entry.
var ErrNone = errors.New("no build is published yet")

// Finder asks GitHub and the MyCrew API.
type Finder struct {
	HTTP *http.Client
	// GitHub and MyCrew are the APIs' roots.
	GitHub, MyCrew string
}

// New is a Finder on the public GitHub API and the MyCrew API at mycrew.
func New(mycrew string) *Finder {
	return &Finder{
		HTTP:   &http.Client{Timeout: 20 * time.Second},
		GitHub: "https://api.github.com",
		MyCrew: strings.TrimRight(mycrew, "/"),
	}
}

// Latest is the newest build of it; token is the player's, for the MyCrew API.
func (f *Finder) Latest(ctx context.Context, it catalog.Item, token string) (Release, error) {
	if it.Source == catalog.MyCrew {
		return f.mycrew(ctx, token)
	}
	return f.github(ctx, it)
}

var sum = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (f *Finder) github(ctx context.Context, it catalog.Item) (Release, error) {
	var r struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := f.get(ctx, f.GitHub+"/repos/"+it.Repo+"/releases/latest", "", &r); err != nil {
		return Release{}, err
	}
	for _, a := range r.Assets {
		if ok, _ := path.Match(it.Asset, a.Name); !ok {
			continue
		}
		s := strings.ToLower(strings.TrimPrefix(a.Digest, "sha256:"))
		if !sum.MatchString(s) {
			return Release{}, fmt.Errorf("%s has no SHA-256 checksum", a.Name)
		}
		return Release{Version: r.Tag, URL: a.URL, SHA256: s, Size: a.Size}, nil
	}
	return Release{}, ErrNone
}

func (f *Finder) mycrew(ctx context.Context, token string) (Release, error) {
	if token == "" {
		return Release{}, errors.New("sign in first")
	}
	var r struct {
		Version string `json:"version"`
		Files   map[string]struct {
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"files"`
	}
	if err := f.get(ctx, f.MyCrew+"/v1/app/latest?os=windows&arch=amd64&mode=portable", token, &r); err != nil {
		return Release{}, err
	}
	z, ok := r.Files["zip"]
	if !ok || r.Version == "" {
		return Release{}, ErrNone
	}
	s := strings.ToLower(z.SHA256)
	if !sum.MatchString(s) {
		return Release{}, errors.New("the MyCrew build has no SHA-256 checksum")
	}
	base, err := url.Parse(f.MyCrew + "/")
	if err != nil {
		return Release{}, err
	}
	u, err := base.Parse(z.URL)
	if err != nil {
		return Release{}, err
	}
	out := Release{Version: r.Version, URL: u.String(), SHA256: s, Size: z.Size}
	// The token is for the MyCrew API only.
	if u.Scheme == base.Scheme && u.Host == base.Host {
		out.Token = token
	}
	return out, nil
}

func (f *Finder) get(ctx context.Context, u, token string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mycrew-installer")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := f.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(http.MaxBytesReader(nil, res.Body, 8<<20)).Decode(into)
	case http.StatusNotFound:
		return ErrNone
	case http.StatusForbidden, http.StatusTooManyRequests:
		return fmt.Errorf("%s refused the request (%d); try again later", req.URL.Host, res.StatusCode)
	}
	return fmt.Errorf("%s answered %d", req.URL.Host, res.StatusCode)
}
