package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// instance is held while an installer works in a folder, so that a second one
// started there shows the first one's window instead. The system lets go of it
// even when the program is killed.
type instance struct {
	dir, url, version string
	h                 handle
}

func (i *instance) file() string { return filepath.Join(i.dir, "running") }

// only holds i, or gives the address of the installer that already does. One
// that is just ending is waited for.
func (i *instance) only() (other string, err error) {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if err = i.hold(); !errors.Is(err, errHeld) {
			return "", err
		}
		b, _ := os.ReadFile(i.file())
		version, url, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		if url == "" || !answers(url) {
			continue
		}
		if version != i.version {
			return "", errors.New("DreamBuiltSim.com Installer is already open, in version " + version + ". Close it, then start this one.")
		}
		return url, nil
	}
	return "", errors.New("DreamBuiltSim.com Installer is still closing. Try again in a moment.")
}
