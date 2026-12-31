package sim

import (
	"strings"
	"syscall"
	"unsafe"
)

// Running reports whether MSFS 2024 runs: it holds its packages open, so they
// are not changed then. When that cannot be found out, it says yes.
func Running() bool {
	run, ok := processes()
	return !ok || run["flightsimulator2024.exe"]
}

// processes are the names of the running programs, in lower case; false when
// they are not all known.
func processes() (map[string]bool, bool) {
	out := map[string]bool{}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out, false
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		out[strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))] = true
	}
	return out, err == syscall.ERROR_NO_MORE_FILES
}
