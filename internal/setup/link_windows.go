package setup

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	ole32            = syscall.NewLazyDLL("ole32.dll")
	coInitializeEx   = ole32.NewProc("CoInitializeEx")
	coUninitialize   = ole32.NewProc("CoUninitialize")
	coCreateInstance = ole32.NewProc("CoCreateInstance")

	clsidShellLink = syscall.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 7: 0x46}}
	iidShellLinkW  = syscall.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 7: 0x46}}
	iidPersistFile = syscall.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 7: 0x46}}
)

// comObject is a COM object: a pointer to its table of functions.
type comObject struct{ table *[21]uintptr }

func (o *comObject) call(what string, fn int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.table[fn], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("%s answered %#x", what, uint32(r))
	}
	return nil
}

// makeLink writes a shortcut through the shell's IShellLinkW, which takes any
// name; Windows' scripting object fails on those outside the code page.
func makeLink(link, target, dir, text string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := coInitializeEx.Call(0, 2); int32(r) >= 0 { // apartment threaded
		defer coUninitialize.Call()
	}
	var l, f *comObject
	if r, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&l))); int32(r) < 0 {
		return fmt.Errorf("ShellLink answered %#x", uint32(r))
	}
	defer l.call("Release", 2)
	for _, v := range []struct {
		what string
		fn   int
		text string
	}{{"SetPath", 20, target}, {"SetWorkingDirectory", 9, dir}, {"SetDescription", 7, text}} {
		p, err := syscall.UTF16PtrFromString(v.text)
		if err != nil {
			return err
		}
		if err := l.call(v.what, v.fn, uintptr(unsafe.Pointer(p))); err != nil {
			return err
		}
	}
	if err := l.call("QueryInterface", 0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&f))); err != nil {
		return err
	}
	defer f.call("Release", 2)
	p, err := syscall.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	return f.call("Save", 6, uintptr(unsafe.Pointer(p)), 1)
}
