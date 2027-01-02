package release

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mycrew-online/installer/internal/catalog"
)

func TestCache(t *testing.T) {
	var asked, status atomic.Int32
	status.Store(200)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.WriteHeader(int(status.Load()))
		fmt.Fprint(w, `{"tag_name":"v1.2.3","assets":[{"name":"x-1-windows.zip","browser_download_url":"https://h/x","digest":"sha256:`+digest+`"}]}`)
	}))
	defer s.Close()
	file := filepath.Join(t.TempDir(), "versions.json")
	start := func() *Finder {
		f := New(s.URL)
		f.GitHub, f.Cache = s.URL, file
		return f
	}
	f := start()
	// Entries of one repository, looked up together: one request.
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if r, err := f.Latest(context.Background(), gh, Stable, ""); err != nil || r.Version != "v1.2.3" || r.Old {
				t.Errorf("%+v %v", r, err)
			}
		})
	}
	wg.Wait()
	// The next start still has it.
	f = start()
	if _, err := f.Latest(context.Background(), gh, Stable, ""); err != nil || asked.Load() != 1 {
		t.Fatal(err, asked.Load())
	}
	// Once it is old and GitHub refuses, it is the last known version.
	for u, a := range f.cache.answers {
		a.At = a.At.Add(-time.Hour)
		f.cache.answers[u] = a
	}
	status.Store(403)
	if r, err := f.Latest(context.Background(), gh, Stable, ""); err != nil || !r.Old || r.Version != "v1.2.3" || time.Since(r.At) < time.Hour {
		t.Fatalf("%+v %v", r, err)
	}
	// A repository that is gone has no version.
	status.Store(404)
	if _, err := f.Latest(context.Background(), gh, Stable, ""); !errors.Is(err, ErrNone) {
		t.Fatal(err)
	}
}

// Without GitHub and without a file, the built-in answers are used, for every entry.
func TestSeed(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer s.Close()
	to, _ := url.Parse(s.URL)
	f := New(s.URL)
	f.HTTP = &http.Client{Transport: refused{to}}
	items, err := catalog.Load("windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Source != catalog.GitHub {
			continue
		}
		if r, err := f.Latest(context.Background(), it, Stable, ""); err != nil || !r.Old || r.URL == "" {
			t.Errorf("%s: %+v %v", it.ID, r, err)
		}
	}
}

// refused sends every request to a server that refuses it.
type refused struct{ to *url.URL }

func (r refused) RoundTrip(q *http.Request) (*http.Response, error) {
	q = q.Clone(q.Context())
	q.URL.Scheme, q.URL.Host = r.to.Scheme, r.to.Host
	return http.DefaultTransport.RoundTrip(q)
}
