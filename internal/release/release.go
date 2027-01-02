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
	"slices"
	"strings"
	"time"

	"github.com/mycrew-online/installer/internal/addons"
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
	// At is when GitHub said so; Old, that it could not be asked again since.
	At  time.Time `json:"-"`
	Old bool      `json:"-"`
}

// ErrNone: nothing is published for this entry.
var ErrNone = errors.New("No version is published yet.")

// ErrRefused: the service limits requests from this network for now.
var ErrRefused = errors.New("The download service is limiting requests from this network. Try again in a few minutes.")

// Finder asks GitHub and the MyCrew API.
type Finder struct {
	HTTP *http.Client
	// GitHub and MyCrew are the APIs' roots.
	GitHub, MyCrew string
	// GitHubToken, if any, raises the number of requests GitHub answers.
	GitHubToken string
	// Cache is the file GitHub's answers are kept in; "" keeps them for this run.
	Cache string
	cache cache
}

// New is a Finder on the public GitHub API and the MyCrew API at mycrew.
func New(mycrew string) *Finder {
	return &Finder{
		HTTP:   &http.Client{Timeout: 20 * time.Second},
		GitHub: "https://api.github.com",
		MyCrew: strings.TrimRight(mycrew, "/"),
	}
}

// Latest is the newest build of it on branch; the MyCrew API has one only. token is the player's, for the MyCrew API.
func (f *Finder) Latest(ctx context.Context, it catalog.Item, branch, token string) (Release, error) {
	if it.Source == catalog.MyCrew {
		return f.mycrew(ctx, token)
	}
	return f.github(ctx, it, branch)
}

var sum = regexp.MustCompile(`^[0-9a-f]{64}$`)

type githubRelease struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

func (f *Finder) github(ctx context.Context, it catalog.Item, branch string) (Release, error) {
	var r githubRelease
	var at time.Time
	var old bool
	var err error
	if it.TagPrefix == "" && !Offers(branch, Experimental) {
		if at, old, err = f.ask(ctx, f.GitHub+"/repos/"+it.Repo+"/releases/latest", &r); err != nil {
			return Release{}, err
		}
	} else {
		var all []githubRelease // newest first
		if at, old, err = f.ask(ctx, f.GitHub+"/repos/"+it.Repo+"/releases?per_page=50", &all); err != nil {
			return Release{}, err
		}
		for _, x := range all {
			version, ours := strings.CutPrefix(x.Tag, it.TagPrefix)
			on := Stable
			if x.Prerelease {
				if on = BranchOf(version); on == Stable {
					on = Experimental
				}
			}
			if !ours || x.Draft || !Offers(branch, on) || !slices.ContainsFunc(x.Assets, func(a asset) bool {
				ok, _ := path.Match(it.Asset, a.Name)
				return ok
			}) {
				continue
			}
			if r.Tag == "" || Newer(version, strings.TrimPrefix(r.Tag, it.TagPrefix)) {
				r = x
			}
		}
	}
	for _, a := range r.Assets {
		if ok, _ := path.Match(it.Asset, a.Name); !ok {
			continue
		}
		s := strings.ToLower(strings.TrimPrefix(a.Digest, "sha256:"))
		if !sum.MatchString(s) {
			return Release{}, fmt.Errorf("%s has no SHA-256 checksum", a.Name)
		}
		return Release{Version: strings.TrimPrefix(r.Tag, it.TagPrefix), URL: a.URL, SHA256: s, Size: a.Size, At: at, Old: old}, nil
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

// Addons asks the MyCrew API for the latest versions of add-ons.
func (f *Finder) Addons(ctx context.Context, token string) ([]addons.Latest, error) {
	var b json.RawMessage
	if err := f.get(ctx, f.MyCrew+addons.Path, token, &b); err != nil {
		return nil, err
	}
	return addons.Parse(b)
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
		return ErrRefused
	}
	return fmt.Errorf("%s answered %d", req.URL.Host, res.StatusCode)
}
