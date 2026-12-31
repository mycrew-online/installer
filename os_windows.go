package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/mycrew-online/installer/internal/catalog"
)

func openURL(u string) error {
	// Not "cmd /c start", which reads the & in a URL as its own.
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

// openWindow shows the installer in a window of its own (Microsoft Edge without
// tabs or address bar), or in the browser when there is no Edge.
func openWindow(u string) error {
	for _, root := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		edge := filepath.Join(os.Getenv(root), "Microsoft", "Edge", "Application", "msedge.exe")
		if !filepath.IsAbs(edge) {
			continue // the variable is not set
		}
		if exec.Command(edge, "--app="+u, "--window-size=1100,900").Start() == nil {
			return nil
		}
	}
	return openURL(u)
}

const createNewConsole = 0x10

func launch(dir string, it catalog.Item) error {
	// Not in its own folder: that would keep the folder from being replaced.
	cwd := filepath.Dir(dir)
	if it.Page != "" {
		if answers(it.Page) { // running already
			return openURL(it.Page)
		}
		// It keeps files, such as logs, where it runs: beside it, so that they
		// outlive an update.
		cwd = dir + "-files"
		if err := os.MkdirAll(cwd, 0o755); err != nil {
			return err
		}
	}
	c := exec.Command(filepath.Join(dir, it.Exe), it.Args...)
	c.Dir = cwd
	if it.Console {
		// Through cmd, which keeps the window open when the tool fails: its
		// message would be gone with it. Args are the catalogue's, never input.
		c = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
		c.Dir = cwd
		c.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: createNewConsole,
			CmdLine:       `cmd.exe /d /s /c ""` + filepath.Join(dir, it.Exe) + `" ` + strings.Join(it.Args, " ") + ` || pause"`,
		}
	}
	if err := c.Start(); err != nil {
		return err
	}
	if it.Page != "" {
		go func() {
			for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
				if answers(it.Page) {
					openURL(it.Page)
					return
				}
			}
		}()
	}
	return c.Process.Release()
}

// answers reports whether a page is served at u.
func answers(u string) bool {
	res, err := (&http.Client{Timeout: 2 * time.Second}).Get(u)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

// confirm asks a yes or no question.
func confirm(text string) bool {
	t, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	title, _ := syscall.UTF16PtrFromString("MyCrew installer")
	const yesNo, iconQuestion, yes = 0x4, 0x20, 6
	r, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(title)), yesNo|iconQuestion)
	return r == yes
}

// showError is for the release build, which has no console.
func showError(text string) {
	t, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	title, _ := syscall.UTF16PtrFromString("MyCrew installer")
	const iconError = 0x10
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(title)), iconError)
}
