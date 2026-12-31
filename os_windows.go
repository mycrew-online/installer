package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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
	c := exec.Command(filepath.Join(dir, it.Exe), it.Args...)
	// Not in its own folder: that would keep the folder from being replaced.
	c.Dir = filepath.Dir(dir)
	if it.Console {
		// Through cmd, which keeps the window open when the tool fails: its
		// message would be gone with it. Args are the catalogue's, never input.
		c = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
		c.Dir = filepath.Dir(dir)
		c.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: createNewConsole,
			CmdLine:       `cmd.exe /d /s /c ""` + filepath.Join(dir, it.Exe) + `" ` + strings.Join(it.Args, " ") + ` || pause"`,
		}
	}
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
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
