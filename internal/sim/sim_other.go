//go:build !windows

package sim

// Running: the simulators are for Windows only.
func Running() bool { return false }

// Detect finds none here.
func Detect() []Found { return nil }

// Addons finds none here.
func Addons(packages string) []Addon { return nil }
