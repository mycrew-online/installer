package release

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// keep is how long GitHub's answer is used before it is asked again. Without a
// sign-in it answers 60 requests an hour to everybody on one network.
const keep = 15 * time.Minute

// seed is what GitHub said when this installer was built, see scripts/seed.mjs:
// with it the first start works even when GitHub does not answer.
//
//go:embed seed.json
var seed []byte

// cache holds GitHub's answers, for entries that share a repository and for
// when GitHub cannot be asked.
type cache struct {
	mu      sync.Mutex
	loaded  bool
	answers map[string]answer
	asking  map[string]*sync.Mutex
}

type answer struct {
	At   time.Time       `json:"at"`
	Body json.RawMessage `json:"body"`
}

// ask reads GitHub's answer at u into into. It is the last known one, with
// old set, when GitHub does not answer now.
func (f *Finder) ask(ctx context.Context, u string, into any) (at time.Time, old bool, err error) {
	c := &f.cache
	c.mu.Lock()
	if !c.loaded {
		c.loaded, c.answers, c.asking = true, map[string]answer{}, map[string]*sync.Mutex{}
		json.Unmarshal(seed, &c.answers)
		for u, a := range c.answers {
			a.At = a.At.Add(-keep) // asked about at the first start, however new
			c.answers[u] = a
		}
		if b, err := os.ReadFile(f.Cache); err == nil {
			var kept map[string]answer
			if json.Unmarshal(b, &kept) == nil {
				for u, a := range kept {
					if a.At.After(c.answers[u].At) {
						c.answers[u] = a
					}
				}
			}
		}
	}
	one := c.asking[u]
	if one == nil {
		one = new(sync.Mutex)
		c.asking[u] = one
	}
	c.mu.Unlock()

	// A second entry waits for the first one's answer.
	one.Lock()
	defer one.Unlock()
	c.mu.Lock()
	a, have := c.answers[u]
	c.mu.Unlock()
	if age := time.Since(a.At); !have || age < 0 || age >= keep {
		var b json.RawMessage
		err := f.get(ctx, u, f.GitHubToken, &b)
		switch {
		case err == nil:
			a = answer{time.Now().UTC(), b}
			c.mu.Lock()
			c.answers[u] = a
			f.save()
			c.mu.Unlock()
		case !have || errors.Is(err, ErrNone) || ctx.Err() != nil:
			return time.Time{}, false, err
		default:
			old = true
		}
	}
	return a.At, old, json.Unmarshal(a.Body, into)
}

// save writes the answers; without them GitHub is only asked more often. The
// cache is locked.
func (f *Finder) save() {
	if f.Cache == "" {
		return
	}
	b, err := json.Marshal(f.cache.answers)
	if err != nil || os.MkdirAll(filepath.Dir(f.Cache), 0o755) != nil {
		return
	}
	if tmp := f.Cache + ".new"; os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, f.Cache)
	}
}
