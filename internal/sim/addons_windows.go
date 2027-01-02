package sim

import (
	"cmp"
	"slices"
	"strings"

	"github.com/mrlm-net/simconnect/pkg/addons"
)

// Addons are the packages under a simulator's packages folder, by title. What
// it streams is left out: that it knows a package does not mean it is there.
func Addons(packages string) []Addon {
	found, _ := addons.Scan(packages)
	var out []Addon
	for _, p := range found {
		if p.Source == addons.Streamed {
			continue
		}
		a := Addon{Folder: p.Folder, Title: strings.TrimSpace(p.Title), Creator: strings.TrimSpace(p.Creator), Version: p.Version, Community: p.Source == addons.Community || p.Source == addons.Community2024}
		if a.Title == "" {
			a.Title = a.Folder
		}
		out = append(out, a)
	}
	slices.SortStableFunc(out, func(a, b Addon) int { return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return out
}
