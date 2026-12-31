package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// instance is held while an installer works in a folder, so that a second one
// started there shows the first one's window instead. Windows lets go of it
// even when the program is killed.
type instance struct {
	dir, url, version string
	h                 syscall.Handle
}

const sharingViolation = syscall.Errno(32)

func (i *instance) file() string { return filepath.Join(i.dir, "running") }

func (i *instance) hold() error {
	if err := os.MkdirAll(i.dir, 0o755); err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(i.file())
	if err != nil {
		return err
	}
	// Others may read it, and that is all.
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ, nil, syscall.CREATE_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	i.h = h
	_, err = syscall.Write(h, []byte(i.version+"\n"+i.url+"\n"))
	return err
}

func (i *instance) release() {
	if i.h != 0 {
		syscall.CloseHandle(i.h)
		i.h = 0
	}
}

// only holds i, or gives the address of the installer that already does. One
// that is just ending is waited for.
func (i *instance) only() (other string, err error) {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if err = i.hold(); !errors.Is(err, sharingViolation) {
			return "", err
		}
		b, _ := os.ReadFile(i.file())
		version, url, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		if url == "" || !answers(url) {
			continue
		}
		if version != i.version {
			return "", errors.New("The MyCrew installer is already open, in version " + version + ". Close it, then start this one.")
		}
		return url, nil
	}
	return "", errors.New("Another MyCrew installer is still closing. Try again in a moment.")
}
