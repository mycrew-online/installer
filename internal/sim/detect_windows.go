package sim

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Found is a simulator on this computer that programs can talk to through
// SimConnect.
type Found struct {
	Name      string `json:"name"`
	Store     string `json:"store,omitempty"`
	Community string `json:"community,omitempty"` // its add-on folder, MSFS only
	Dir       string `json:"dir,omitempty"`       // its program folder, where known
	Running   bool   `json:"running,omitempty"`
}

// Detect finds them, the newest first.
func Detect() []Found {
	run, _ := processes()
	var out []Found
	roaming, local := os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
	for _, m := range []struct{ name, store, cfg, exe string }{
		{"Microsoft Flight Simulator 2024", "Steam", filepath.Join(roaming, "Microsoft Flight Simulator 2024", "UserCfg.opt"), "flightsimulator2024.exe"},
		{"Microsoft Flight Simulator 2024", "Microsoft Store", filepath.Join(local, "Packages", "Microsoft.Limitless_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"), "flightsimulator2024.exe"},
		{"Microsoft Flight Simulator 2020", "Steam", filepath.Join(roaming, "Microsoft Flight Simulator", "UserCfg.opt"), "flightsimulator.exe"},
		{"Microsoft Flight Simulator 2020", "Microsoft Store", filepath.Join(local, "Packages", "Microsoft.FlightSimulator_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"), "flightsimulator.exe"},
	} {
		if !filepath.IsAbs(m.cfg) {
			continue
		}
		dir := filepath.Join(packagesPath(m.cfg), "Community")
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || !filepath.IsAbs(dir) {
			continue // settings can outlive the simulator
		}
		out = append(out, Found{Name: m.name, Store: m.store, Community: dir, Running: run[m.exe]})
	}
	// The older ones say in the registry where they are. Their program must be
	// there too: an uninstall leaves entries behind.
	const lm = `SOFTWARE\Lockheed Martin\Prepar3D v`
	for _, o := range []struct {
		name, exe, value string
		keys             []string
	}{
		{"Prepar3D v6", "Prepar3D.exe", "SetupPath", []string{lm + "6"}},
		{"Prepar3D v5", "Prepar3D.exe", "SetupPath", []string{lm + "5"}},
		{"Prepar3D v4", "Prepar3D.exe", "SetupPath", []string{lm + "4"}},
		{"Flight Simulator X", "fsx.exe", "SetupPath", []string{`SOFTWARE\Microsoft\Microsoft Games\Flight Simulator\10.0`}},
		{"Flight Simulator X: Steam Edition", "fsx.exe", "install_path", []string{`SOFTWARE\DovetailGames\FSX`}},
	} {
		for _, k := range o.keys {
			dir := registry(k, o.value)
			if !filepath.IsAbs(dir) {
				continue
			}
			if fi, err := os.Stat(filepath.Join(dir, o.exe)); err != nil || !fi.Mode().IsRegular() {
				continue
			}
			out = append(out, Found{Name: o.name, Dir: filepath.Clean(dir), Running: run[strings.ToLower(o.exe)]})
			break
		}
	}
	return out
}

// registry reads a text for all users, from the 64-bit or the 32-bit part.
func registry(key, value string) string {
	const wow64, wow32 = 0x0100, 0x0200
	k, err := syscall.UTF16PtrFromString(key)
	v, err2 := syscall.UTF16PtrFromString(value)
	if err != nil || err2 != nil {
		return ""
	}
	for _, view := range []uint32{wow64, wow32} {
		var h syscall.Handle
		if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, k, 0, syscall.KEY_QUERY_VALUE|view, &h) != nil {
			continue
		}
		var kind uint32
		buf := make([]uint16, 1024)
		n := uint32(len(buf) * 2)
		err := syscall.RegQueryValueEx(h, v, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &n)
		syscall.RegCloseKey(h)
		if err == nil && kind == syscall.REG_SZ {
			return syscall.UTF16ToString(buf[:n/2])
		}
	}
	return ""
}
