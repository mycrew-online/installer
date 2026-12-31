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
	if it.Console {
		if err := startConsole(filepath.Join(dir, it.Exe), it.Args, cwd, true); err != nil {
			return err
		}
	} else {
		c := exec.Command(filepath.Join(dir, it.Exe), it.Args...)
		c.Dir = cwd
		if err := c.Start(); err != nil {
			return err
		}
		c.Process.Release()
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
	return nil
}

// startConsole runs a program in a console window of its own, through cmd, which
// keeps the window open when the program fails: its message would be gone with
// it. Not with os/exec, which gives a program NUL in place of the console's
// input and output. args are the catalogue's, never input.
func startConsole(exe string, args []string, dir string, show bool) error {
	cmd := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	app, err := syscall.UTF16PtrFromString(cmd)
	if err != nil {
		return err
	}
	line, err := syscall.UTF16PtrFromString(`cmd.exe /d /s /c ""` + exe + `" ` + strings.Join(args, " ") + ` || pause"`)
	if err != nil {
		return err
	}
	cwd, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	var si syscall.StartupInfo
	var pi syscall.ProcessInformation
	si.Cb = uint32(unsafe.Sizeof(si))
	if !show {
		si.Flags = syscall.STARTF_USESHOWWINDOW // with 0: hidden
	}
	if err := syscall.CreateProcess(app, line, nil, nil, false, createNewConsole, nil, cwd, &si, &pi); err != nil {
		return err
	}
	syscall.CloseHandle(pi.Thread)
	return syscall.CloseHandle(pi.Process)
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
