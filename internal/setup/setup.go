// Package setup installs the installer itself, for this user only: on Windows
// into the user's programs, with a Start menu entry and one in the list of
// installed apps, through which it is removed; on a Mac into Applications.
package setup

// How the running installer relates to the installed one.
const (
	None  = "none"  // not installed
	Here  = "here"  // the running one is the installed one
	Same  = "same"  // installed, and the running file is a copy of it
	Other = "other" // another version is installed
)
