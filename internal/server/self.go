package server

import (
	"context"
	"strconv"
	"strings"

	"github.com/mycrew-online/installer/internal/catalog"
)

// self is the installer's own release, looked up like any other application.
var self = catalog.Item{
	ID:     "/self", // not a catalogue id, so it cannot clash with one
	Source: catalog.GitHub,
	Repo:   "mycrew-online/installer",
	Asset:  "mycrew-installer.exe",
}

// selfUpdate is the installer's newer version, "" when there is none or it
// could not be found out: the tools still work, so that is not worth a warning.
func (s *Server) selfUpdate(ctx context.Context) string {
	if _, ok := numbers(s.cfg.Version); !ok {
		return "" // a development build
	}
	rel, err := s.find(ctx, self, "")
	if err != nil || !newer(rel.Version, s.cfg.Version) {
		return ""
	}
	return rel.Version
}

// newer reports whether version a is higher than b; false if either is not
// a plain vX.Y.Z.
func newer(a, b string) bool {
	x, ok := numbers(a)
	y, ok2 := numbers(b)
	if !ok || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func numbers(v string) (n [3]uint64, ok bool) {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != len(n) {
		return n, false
	}
	for i, p := range parts {
		var err error
		if n[i], err = strconv.ParseUint(p, 10, 32); err != nil {
			return n, false
		}
	}
	return n, true
}
