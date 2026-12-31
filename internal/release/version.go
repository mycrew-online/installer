package release

import (
	"slices"
	"strconv"
	"strings"
)

// The branches a version can come from. Each also gets what the steadier ones
// have, when that is newer.
const (
	Stable       = "stable"
	Experimental = "experimental"
	Development  = "development"
)

// Branches are all, the steadiest first.
var Branches = []string{Stable, Experimental, Development}

// ranks are the words a pre-release tag may have, as in v1.2.0-experimental.3,
// in the order they lead up to the release.
var ranks = map[string]uint64{"dev": 0, "development": 0, "experimental": 1, "alpha": 1, "beta": 2, "rc": 3}

// BranchOf is the branch a version's name puts it on.
func BranchOf(version string) string {
	_, pre, ok := strings.Cut(version, "-")
	if !ok {
		return Stable
	}
	if word, _, _ := strings.Cut(pre, "."); word == "dev" || word == Development {
		return Development
	}
	return Experimental
}

// Offers reports whether branch includes the versions of the branch other.
func Offers(branch, other string) bool {
	return slices.Index(Branches, other) <= max(0, slices.Index(Branches, branch))
}

// Known reports whether v is a version that can be compared: vX.Y.Z, or that
// with one of the pre-release words and a number.
func Known(v string) bool {
	_, ok := key(v)
	return ok
}

// Newer reports whether version a is higher than b; false if either is not
// Known.
func Newer(a, b string) bool {
	x, ok := key(a)
	y, ok2 := key(b)
	return ok && ok2 && slices.Compare(x[:], y[:]) > 0
}

func key(v string) (k [5]uint64, ok bool) {
	base, pre, isPre := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	parts := strings.Split(base, ".")
	if len(parts) != 3 {
		return k, false
	}
	k[3] = 9 // the release itself comes after all that led up to it
	if isPre {
		word, n, ok := strings.Cut(pre, ".")
		rank, known := ranks[word]
		if !ok || !known {
			return k, false
		}
		k[3] = rank
		parts = append(parts, n)
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return k, false
		}
		if i == 3 {
			i = 4
		}
		k[i] = n
	}
	return k, true
}
