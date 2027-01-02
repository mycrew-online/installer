// Package found looks for programs on this computer that the catalogue's
// entries work with. It only looks: files, folders and the PATH.
package found

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/mycrew-online/installer/internal/sim"
)

// The kinds that can be looked for.
const (
	MSFS       = "msfs"       // the simulator, 2020 or 2024
	MSFS2024   = "msfs2024"   // the 2024 one
	SimConnect = "simconnect" // SimConnect.dll of the simulator's SDK
	Assistant  = "assistant"  // AI assistants that use MCP servers
)

// Kinds are all of them.
var Kinds = []string{MSFS, MSFS2024, SimConnect, Assistant}

// Find names those of a kind that are on this computer.
func Find(kind string, sims []sim.Found) []string {
	var out []string
	switch kind {
	case MSFS, MSFS2024:
		for _, s := range sims {
			if s.Community != "" && (kind == MSFS || strings.HasSuffix(s.Name, "2024")) && !slices.Contains(out, s.Name) {
				out = append(out, s.Name)
			}
		}
	case SimConnect:
		if simConnect(os.Getenv) {
			out = append(out, "the SimConnect SDK")
		}
	case Assistant:
		home, _ := os.UserHomeDir()
		for _, a := range assistants(runtime.GOOS, home, os.Getenv) {
			if a.there() {
				out = append(out, a.name)
			}
		}
	}
	return out
}

// program is found by a command on the PATH or by one of its places.
type program struct {
	name, command string
	places        []string // patterns; those not absolute are passed over
}

func (p program) there() bool {
	if p.command != "" {
		if _, err := exec.LookPath(p.command); err == nil {
			return true
		}
	}
	return slices.ContainsFunc(p.places, func(s string) bool {
		if !filepath.IsAbs(s) {
			return false
		}
		m, _ := filepath.Glob(s)
		return len(m) > 0
	})
}

func assistants(goos, home string, env func(string) string) []program {
	if goos == "darwin" {
		app := func(n string) []string {
			return []string{"/Applications/" + n + ".app", filepath.Join(home, "Applications", n+".app")}
		}
		return []program{
			{"Claude", "", app("Claude")},
			{"Claude Code", "claude", []string{filepath.Join(home, ".local", "bin", "claude")}},
			{"Visual Studio Code", "", app("Visual Studio Code")},
			{"Cursor", "", app("Cursor")},
		}
	}
	local, programs := env("LOCALAPPDATA"), env("ProgramFiles")
	return []program{
		{"Claude", "", []string{filepath.Join(local, "AnthropicClaude", "claude.exe"), filepath.Join(local, "Packages", "Claude_*")}},
		{"Claude Code", "claude", []string{filepath.Join(home, ".local", "bin", "claude.exe")}},
		{"Visual Studio Code", "", []string{filepath.Join(local, "Programs", "Microsoft VS Code", "Code.exe"), filepath.Join(programs, "Microsoft VS Code", "Code.exe")}},
		{"Cursor", "", []string{filepath.Join(local, "Programs", "cursor", "Cursor.exe"), filepath.Join(programs, "cursor", "Cursor.exe")}},
	}
}

// simConnect looks where our SDK looks, so that what is found here is found by
// the tools too.
func simConnect(env func(string) string) bool {
	file := func(p string) bool {
		fi, err := os.Stat(p)
		return err == nil && fi.Mode().IsRegular()
	}
	if p := env("SIMCONNECT_DLL"); p != "" && file(p) {
		return true
	}
	roots := []string{env("MSFS_SDK"), env("MSFS2024_SDK"), env("MSFS2020_SDK")}
	for _, in := range []string{`C:\`, `C:\Program Files`, `C:\Program Files (x86)`, env("USERPROFILE")} {
		if in != "" {
			roots = append(roots, filepath.Join(in, "MSFS 2024 SDK"), filepath.Join(in, "MSFS SDK"), filepath.Join(in, "MSFS 2020 SDK"))
		}
	}
	return slices.ContainsFunc(roots, func(r string) bool {
		return r != "" && (file(filepath.Join(r, "SimConnect SDK", "lib", "SimConnect.dll")) || file(filepath.Join(r, "lib", "SimConnect.dll")))
	})
}
