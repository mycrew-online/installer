package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mycrew-online/installer/internal/catalog"
)

// appsBase is where the installed applications and the settings are kept.
func appsBase() (string, error) { return os.UserConfigDir() } // ~/Library/Application Support

func openURL(u string) error { return exec.Command("/usr/bin/open", u).Run() }

// openWindow shows the installer in a window of its own when a browser that can
// do that is there, or in the player's browser.
func openWindow(u string) error {
	for _, name := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium"} {
		b := filepath.Join("/Applications", name+".app", "Contents", "MacOS", name)
		if _, err := os.Stat(b); err == nil && exec.Command(b, "--app="+u, "--window-size=1100,900").Start() == nil {
			return nil
		}
	}
	return openURL(u)
}

// detach has the app's program start the installer on its own and end. While an
// app's program runs, macOS only brings it to the front when it is opened
// again, and this one has no window to bring.
func detach() (bool, error) {
	exe, err := os.Executable()
	if err != nil || len(os.Args) > 1 || !strings.Contains(exe, ".app/Contents/MacOS/") {
		return false, nil
	}
	c := exec.Command(exe, "-no-detach")
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return true, c.Start()
}

func launch(dir string, it catalog.Item) error {
	exe := filepath.Join(dir, it.Exe)
	if strings.HasSuffix(it.Exe, ".app") {
		if err := exec.Command("/usr/bin/open", exe).Run(); err != nil {
			return errors.New("macOS did not open " + it.Name + ". Open System Settings, then Privacy & Security, to see why.")
		}
		return nil
	}
	if it.Console {
		return exec.Command("/usr/bin/open", "-a", "Terminal", exe).Run()
	}
	c := exec.Command(exe, it.Args...)
	c.Dir = filepath.Dir(dir)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}

// dialog passes the text as an argument, so that nothing in it is read as code.
func dialog(text, buttons string) error {
	return exec.Command("/usr/bin/osascript", "-e", "on run argv", "-e", `display dialog (item 1 of argv) with title (item 2 of argv) `+buttons, "-e", "end run", text, title).Run()
}

func showError(text string) { dialog(text, `buttons {"OK"} default button 1 with icon stop`) }

// confirm asks a yes or no question.
func confirm(text string) bool {
	return dialog(text, `buttons {"Cancel", "Remove"} default button 1 cancel button 1`) == nil
}
