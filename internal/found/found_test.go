package found

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mycrew-online/installer/internal/sim"
)

func TestSimulators(t *testing.T) {
	sims := []sim.Found{{Name: "Microsoft Flight Simulator 2024", Store: "Steam", Community: "c"}, {Name: "Microsoft Flight Simulator 2024", Store: "Microsoft Store", Community: "d"}, {Name: "Microsoft Flight Simulator 2020", Community: "e"}, {Name: "Prepar3D v5"}}
	if got := Find(MSFS, sims); len(got) != 2 {
		t.Fatal(got)
	}
	if got := Find(MSFS2024, sims); len(got) != 1 || !strings.HasSuffix(got[0], "2024") {
		t.Fatal(got)
	}
	if Find(MSFS, sims[3:]) != nil || Find("other", sims) != nil {
		t.Fatal("found what is not there")
	}
}

func TestSimConnect(t *testing.T) {
	dir := t.TempDir()
	env := func(k string) string { return map[string]string{"MSFS2024_SDK": dir}[k] }
	lib := filepath.Join(dir, "SimConnect SDK", "lib")
	os.MkdirAll(filepath.Join(lib, "SimConnect.dll"), 0o755) // a folder is not it
	if _, err := os.Stat(`C:\MSFS 2024 SDK`); err != nil && simConnect(env) {
		t.Fatal("took a folder for it")
	}
	os.Remove(filepath.Join(lib, "SimConnect.dll"))
	os.WriteFile(filepath.Join(lib, "SimConnect.dll"), nil, 0o644)
	if !simConnect(env) {
		t.Fatal("not found")
	}
}

func TestAssistants(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Packages", "Claude_abc"), 0o755)
	var got []string
	for _, a := range assistants("windows", dir, func(k string) string { return map[string]string{"LOCALAPPDATA": dir}[k] }) {
		if a.command = ""; a.there() { // not this computer's own
			got = append(got, a.name)
		}
	}
	if strings.Join(got, ",") != "Claude" {
		t.Fatal(got)
	}
}
