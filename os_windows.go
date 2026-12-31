package main

import (
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/mycrew-online/installer/internal/catalog"
)

func openURL(u string) error {
	// Not "cmd /c start", which reads the & in a URL as its own.
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

const createNewConsole = 0x10

func launch(dir string, it catalog.Item) error {
	c := exec.Command(filepath.Join(dir, it.Exe), it.Args...)
	// Not in its own folder: that would keep the folder from being replaced.
	c.Dir = filepath.Dir(dir)
	if it.Console {
		c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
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
