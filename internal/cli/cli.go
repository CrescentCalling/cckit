// Package cli implements the cckit command line.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/CrescentCalling/cckit/internal/doctor"
	"github.com/CrescentCalling/cckit/internal/version"
)

// Exit codes.
const (
	ExitOK      = 0
	ExitInvalid = 1 // invalid input or directory; for doctor: a check failed
	ExitTool    = 2 // a tool or check failed
)

const usage = `cckit scaffolds and checks Roblox game projects (Rojo, Rokit, CI, agent docs).

Usage:
  cckit init [dir] [flags]   Create a project in dir (default: current folder)
  cckit doctor [dir] [--json]
                             Check this machine and the project in dir
  cckit version              Print the version
  cckit help                 Show this help

Init flags:
  --name NAME        Game name (required; prompted for unless --yes)
  --group ID         Roblox group ID that owns the game
  --user ID          Roblox user ID that owns the game (instead of --group)
  --place ID         Roblox place ID
  --universe ID      Roblox universe ID
  --yes              Do not prompt; fail if --name is missing
  --force            Allow a non-empty folder (existing files are never overwritten)
  --no-install       Skip rokit install and scripts/check.sh

Exit codes: 0 ok, 1 invalid input or folder (doctor: a check failed), 2 tool or check failure.
`

// Run runs cckit with args (without the program name) and returns the exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return ExitOK
	}
	switch args[0] {
	case "help", "-h", "--help", "-help":
		fmt.Fprint(stdout, usage)
		return ExitOK
	case "version", "--version", "-version", "-v":
		fmt.Fprintf(stdout, "cckit %s\n", version.Version)
		return ExitOK
	case "init":
		return runInit(args[1:], stdin, stdout, stderr)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "cckit: unknown command %q\n\n%s", args[0], usage)
		return ExitInvalid
	}
}

func runDoctor(args []string, stdout, stderr io.Writer) int {
	asJSON := false
	dir := "."
	var positional []string
	for _, a := range args {
		switch a {
		case "--json", "-json":
			asJSON = true
		case "-h", "--help", "-help":
			fmt.Fprint(stdout, usage)
			return ExitOK
		default:
			if len(a) > 0 && a[0] == '-' {
				fmt.Fprintf(stderr, "cckit doctor: unknown flag %s\n", a)
				return ExitInvalid
			}
			positional = append(positional, a)
		}
	}
	if len(positional) > 1 {
		fmt.Fprintln(stderr, "cckit doctor: at most one folder")
		return ExitInvalid
	}
	if len(positional) == 1 {
		dir = positional[0]
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		fmt.Fprintf(stderr, "cckit doctor: %s is not a folder\n", dir)
		return ExitInvalid
	}
	checks := doctor.Run(doctor.DefaultEnv(dir))
	return reportDoctor(checks, asJSON, stdout)
}

// doctorReport is the --json shape.
type doctorReport struct {
	Version  string         `json:"version"`
	OK       bool           `json:"ok"`
	Checks   []doctor.Check `json:"checks"`
	Pitfalls []string       `json:"pitfalls"`
}

func reportDoctor(checks []doctor.Check, asJSON bool, stdout io.Writer) int {
	failed := doctor.Failed(checks)
	if asJSON {
		b, _ := json.MarshalIndent(doctorReport{Version: version.Version, OK: !failed, Checks: checks, Pitfalls: doctor.Pitfalls}, "", "  ")
		fmt.Fprintln(stdout, string(b))
	} else {
		for _, c := range checks {
			fmt.Fprintf(stdout, "%-5s %-14s %s\n", c.Status, c.Name, c.Message)
			if c.Fix != "" && c.Status != doctor.Pass {
				fmt.Fprintf(stdout, "      %-14s fix: %s\n", "", c.Fix)
			}
		}
		fmt.Fprintln(stdout, "\nKnown pitfalls doctor cannot detect:")
		for _, p := range doctor.Pitfalls {
			fmt.Fprintf(stdout, "  - %s\n", p)
		}
	}
	if failed {
		return ExitInvalid
	}
	return ExitOK
}
