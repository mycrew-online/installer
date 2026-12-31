//go:build !windows

package install

import "path/filepath"

// realPath is where dir really is, through links.
func realPath(dir string) (string, error) { return filepath.EvalSymlinks(dir) }
