// Package setup installs the installer itself, for this user only: its file in
// the user's programs, a Start menu entry, and an entry in Windows' list of
// installed apps, through which it is removed.
package setup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
)

const file = "mycrew-installer.exe"

// How the running installer relates to the installed one.
const (
	None  = "none"  // not installed
	Here  = "here"  // the running one is the installed one
	Same  = "same"  // installed, and the running file is a copy of it
	Other = "other" // another version is installed
)

// Setup installs the running program under Name.
type Setup struct {
	Name    string
	Version string
	exe     string // the running program
	target  string
	link    string

	mu    sync.Mutex
	state string
}

// New finds the places for name.
func New(name, version string) (*Setup, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if !filepath.IsAbs(local) || !filepath.IsAbs(roaming) {
		return nil, errors.New("the user's application data folders are not known")
	}
	s := &Setup{
		Name: name, Version: version, exe: exe,
		target: filepath.Join(local, "Programs", name, file),
		link:   filepath.Join(roaming, "Microsoft", "Windows", "Start Menu", "Programs", name+".lnk"),
	}
	s.state = s.look()
	return s, nil
}

// Started is for the installed program's start: it deletes the one it replaced
// and keeps the version in Windows' list right.
func (s *Setup) Started() {
	if s.State() == Here {
		os.Remove(s.target + ".old")
		s.register()
	}
}

// State is None, Here, Same or Other.
func (s *Setup) State() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Setup) look() string {
	there, err := os.Stat(s.target)
	if err != nil {
		return None
	}
	if me, err := os.Stat(s.exe); err == nil && os.SameFile(me, there) {
		return Here
	}
	a, err := sum(s.exe)
	if b, err2 := sum(s.target); err == nil && err2 == nil && bytes.Equal(a, b) {
		return Same
	}
	return Other
}

func sum(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return h.Sum(nil), err
}

// Put installs the program in from, "" for the running one, over the installed
// one if there is one. That may be running: it goes on until it ends.
func (s *Setup) Put(from string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if from == "" {
		from = s.exe
	}
	if err := os.MkdirAll(filepath.Dir(s.target), 0o755); err != nil {
		return err
	}
	next, old := s.target+".new", s.target+".old"
	defer os.Remove(next)
	if err := copyFile(from, next); err != nil {
		return err
	}
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("An older installer is still running. Close it and try again.")
	}
	// Windows lets a running program be renamed, not replaced.
	had := true
	if err := os.Rename(s.target, old); errors.Is(err, os.ErrNotExist) {
		had = false
	} else if err != nil {
		return err
	}
	if err := os.Rename(next, s.target); err != nil {
		if had {
			err = errors.Join(err, os.Rename(old, s.target))
		}
		return err
	}
	os.Remove(old) // not while it runs: then Started does it
	if err := s.shortcut(); err != nil {
		return fmt.Errorf("The Start menu entry could not be made: %w", err)
	}
	if err := s.register(); err != nil {
		return fmt.Errorf("Windows' list of apps could not be changed: %w", err)
	}
	if s.state != Here {
		s.state = s.look()
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// Restart starts the installed program; the caller then ends.
func (s *Setup) Restart() error {
	c := exec.Command(s.target)
	c.Dir = filepath.Dir(s.target)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

// shortcut goes through Windows' own scripting object. The paths are passed as
// variables, so that nothing in them is read as code.
func (s *Setup) shortcut() error {
	c := hidden(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference='Stop'; $l=(New-Object -ComObject WScript.Shell).CreateShortcut($env:MCI_LINK); $l.TargetPath=$env:MCI_TARGET; $l.WorkingDirectory=Split-Path $env:MCI_TARGET; $l.Description=$env:MCI_NAME; $l.Save()")
	c.Env = append(os.Environ(), "MCI_LINK="+s.link, "MCI_TARGET="+s.target, "MCI_NAME="+s.Name)
	if err := os.MkdirAll(filepath.Dir(s.link), 0o755); err != nil {
		return err
	}
	return c.Run()
}

func (s *Setup) key() string {
	return `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\` + s.Name
}

func (s *Setup) register() error {
	for _, v := range [][3]string{
		{"DisplayName", "REG_SZ", s.Name},
		{"DisplayVersion", "REG_SZ", s.Version},
		{"Publisher", "REG_SZ", "WANTED.solutions s.r.o."},
		{"DisplayIcon", "REG_SZ", s.target},
		{"InstallLocation", "REG_SZ", filepath.Dir(s.target)},
		{"UninstallString", "REG_SZ", `"` + s.target + `" -uninstall`},
		{"URLInfoAbout", "REG_SZ", "https://github.com/mycrew-online/installer"},
		{"NoModify", "REG_DWORD", "1"},
		{"NoRepair", "REG_DWORD", "1"},
	} {
		if err := reg("add", s.key(), "/v", v[0], "/t", v[1], "/d", v[2], "/f"); err != nil {
			return err
		}
	}
	return nil
}

// Remove takes the installer off this computer. Its file goes a moment later,
// when the program that asked has ended.
func (s *Setup) Remove() error {
	if err := os.Remove(s.link); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := reg("delete", s.key(), "/f"); err != nil {
		return err
	}
	// Tried for a minute: a program that runs cannot be deleted. The variables
	// are written !so!, as their values are then not read as commands.
	c := hidden(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	c.Dir = os.TempDir()
	c.SysProcAttr.CmdLine = `cmd.exe /d /v:on /s /c "(for /l %i in (1,1,60) do @if exist "!MCI_TARGET!" (del /q "!MCI_TARGET!" "!MCI_TARGET!.old" & if exist "!MCI_TARGET!" ping -n 2 127.0.0.1)) & rmdir "!MCI_DIR!""`
	c.Env = append(os.Environ(), "MCI_TARGET="+s.target, "MCI_DIR="+filepath.Dir(s.target))
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func reg(args ...string) error {
	return hidden(filepath.Join(os.Getenv("SystemRoot"), "System32", "reg.exe"), args...).Run()
}

func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}
