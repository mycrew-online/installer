package sim

import (
	"strings"
	"syscall"
	"unsafe"
)

// Running reports whether the simulator runs: it holds its packages open, so
// they are not changed then. When that cannot be found out, it says yes.
func Running() bool {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), "FlightSimulator2024.exe") {
			return true
		}
	}
	return err != syscall.ERROR_NO_MORE_FILES
}
