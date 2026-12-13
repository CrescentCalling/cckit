// Package doctor diagnoses a machine and a cckit project.
package doctor

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Status of one check.
type Status string

const (
	Pass Status = "pass"
	Warn Status = "warn"
	Fail Status = "fail"
	Skip Status = "skip"
)

// Check is one diagnosis.
type Check struct {
	Name    string `json:"name"`
	Status  Status `json:"status"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

// Pitfalls cannot be detected; doctor prints them as reminders.
var Pitfalls = []string{
	"Rojo can crash when a branch switch deletes a watched file: restart `rojo serve` and click Connect in Studio.",
	"An MCP server added to Claude Code mid-session is only loaded at startup: restart with `claude --continue`.",
	"`codex exec` rejects approval requests: run it with a sandbox that covers the task.",
	"Studio playtest frame time and memory include the editor, server and client in one process: they are not player-device numbers.",
	"Lune cannot read some properties (e.g. MeshPart.CollisionFidelity) from saved place files: check those in Studio.",
	"Untracked local tool folders (e.g. `.claude/`) make `git status` dirty: keep them gitignored.",
}

// RokitInstall is the command or link that installs Rokit on this OS.
func RokitInstall(goos string) string {
	if goos == "windows" {
		return "download the Windows zip from https://github.com/rojo-rbx/rokit/releases, unzip it and run `rokit self-install`"
	}
	return "curl -sSf https://raw.githubusercontent.com/rojo-rbx/rokit/main/scripts/install.sh | bash"
}

// Env is everything doctor reads from the outside world, so tests can fake it.
type Env struct {
	Dir    string // project directory
	Home   string // user home directory
	GOOS   string // "darwin", "linux", "windows"
	Getenv func(string) string
	// Path is the PATH used to find and run tools.
	Path string
}

// DefaultEnv reads the real environment.
func DefaultEnv(dir string) Env {
	home, _ := os.UserHomeDir()
	return Env{Dir: dir, Home: home, GOOS: runtime.GOOS, Getenv: os.Getenv, Path: os.Getenv("PATH")}
}

// LookPath finds an executable on e.Path.
func (e Env) LookPath(name string) (string, bool) {
	exts := []string{""}
	if e.GOOS == "windows" {
		exts = []string{".exe", ".bat", ".cmd", ""}
	}
	for _, d := range filepath.SplitList(e.Path) {
		if d == "" {
			continue
		}
		for _, ext := range exts {
			p := filepath.Join(d, name+ext)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && (e.GOOS == "windows" || st.Mode()&0o111 != 0) {
				return p, true
			}
		}
	}
	return "", false
}

// Run runs a tool found on e.Path in e.Dir and returns its combined output.
func (e Env) Run(name string, args ...string) (string, error) {
	p, ok := e.LookPath(name)
	if !ok {
		return "", exec.ErrNotFound
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, args...)
	cmd.Dir = e.Dir
	cmd.Env = append(os.Environ(), "PATH="+e.Path)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (e Env) exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Tool is one entry of rokit.toml.
type Tool struct {
	Name    string // command name, e.g. "rojo"
	Source  string // "rojo-rbx/rojo"
	Version string // "7.7.1"
}

// ParseRokitToml reads the [tools] table of a rokit.toml. It handles the
// simple `name = "owner/repo@version"` form that rokit writes.
func ParseRokitToml(data []byte) []Tool {
	var tools []Tool
	section := ""
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.Trim(line, "[] ")
			continue
		}
		if section != "tools" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		name := strings.Trim(strings.TrimSpace(k), "\"")
		spec := tomlString(strings.TrimSpace(v))
		src, ver, ok := strings.Cut(spec, "@")
		if !ok || name == "" {
			continue
		}
		tools = append(tools, Tool{Name: name, Source: src, Version: strings.TrimPrefix(ver, "v")})
	}
	return tools
}

// tomlString returns the quoted string at the start of v, ignoring anything
// after the closing quote (such as a comment).
func tomlString(v string) string {
	if v == "" || (v[0] != '"' && v[0] != '\'') {
		return ""
	}
	end := strings.IndexByte(v[1:], v[0])
	if end < 0 {
		return ""
	}
	return v[1 : end+1]
}

// Run runs every check.
func Run(e Env) []Check {
	var checks []Check
	checks = append(checks, checkRokit(e))

	tools, isProject := projectTools(e)
	checks = append(checks, checkTools(e, tools, isProject)...)
	checks = append(checks, checkRojoPlugin(e, tools))
	checks = append(checks, checkGit(e, isProject)...)
	checks = append(checks, checkAftman(e))
	checks = append(checks, checkStudioMCP(e))
	return checks
}

// Failed reports whether any check failed.
func Failed(checks []Check) bool {
	for _, c := range checks {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

func checkRokit(e Env) Check {
	if p, ok := e.LookPath("rokit"); ok {
		return Check{Name: "rokit", Status: Pass, Message: "found at " + p}
	}
	return Check{Name: "rokit", Status: Fail, Message: "rokit is not on PATH", Fix: RokitInstall(e.GOOS)}
}

func projectTools(e Env) ([]Tool, bool) {
	data, err := os.ReadFile(filepath.Join(e.Dir, "rokit.toml"))
	if err != nil {
		return nil, false
	}
	return ParseRokitToml(data), true
}

func checkTools(e Env, tools []Tool, isProject bool) []Check {
	if !isProject {
		return []Check{{Name: "tools", Status: Skip, Message: "no rokit.toml here; run doctor from a project root for project checks"}}
	}
	if len(tools) == 0 {
		return []Check{{Name: "tools", Status: Warn, Message: "rokit.toml lists no tools", Fix: "rokit add <owner/repo>"}}
	}
	var out []Check
	for _, t := range tools {
		name := "tool " + t.Name
		out1, err := e.Run(t.Name, "--version")
		switch {
		case err == exec.ErrNotFound:
			out = append(out, Check{Name: name, Status: Fail, Message: t.Name + " is not on PATH", Fix: "rokit install (and make sure ~/.rokit/bin is on PATH)"})
		case err != nil:
			out = append(out, Check{Name: name, Status: Fail, Message: t.Name + " --version failed: " + firstLine(out1), Fix: toolFix})
		case !containsVersion(out1, t.Version):
			out = append(out, Check{Name: name, Status: Fail, Message: "expected " + t.Version + ", got " + firstLine(out1), Fix: toolFix})
		default:
			out = append(out, Check{Name: name, Status: Pass, Message: t.Version})
		}
	}
	return out
}

// containsVersion reports whether out mentions version as a whole token.
func containsVersion(out, version string) bool {
	for _, f := range strings.FieldsFunc(out, func(r rune) bool { return r == ' ' || r == '\n' || r == '\t' || r == '\r' }) {
		if strings.TrimPrefix(f, "v") == version {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	if s == "" {
		return "(no output)"
	}
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// RojoPluginPaths lists where `rojo plugin install` puts the Studio plugin.
func RojoPluginPaths(e Env) []string {
	switch e.GOOS {
	case "darwin":
		return []string{filepath.Join(e.Home, "Documents", "Roblox", "Plugins", "RojoManagedPlugin.rbxm")}
	case "windows":
		if la := e.Getenv("LOCALAPPDATA"); la != "" {
			return []string{filepath.Join(la, "Roblox", "Plugins", "RojoManagedPlugin.rbxm")}
		}
	}
	return nil
}

func checkRojoPlugin(e Env, tools []Tool) Check {
	const name = "rojo plugin"
	paths := RojoPluginPaths(e)
	if len(paths) == 0 {
		return Check{Name: name, Status: Skip, Message: "Roblox Studio does not run on " + e.GOOS}
	}
	want := ""
	for _, t := range tools {
		if t.Name == "rojo" {
			want = t.Version
		}
	}
	if want == "" {
		if out, err := e.Run("rojo", "--version"); err == nil {
			for _, f := range strings.Fields(out) {
				if looksLikeVersion(f) {
					want = strings.TrimPrefix(f, "v")
				}
			}
		}
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		switch {
		case want == "":
			return Check{Name: name, Status: Warn, Message: "plugin found; no rojo version to compare it with here", Fix: "run cckit doctor from a project root that pins rojo"}
		case bytes.Contains(data, []byte(want)):
			return Check{Name: name, Status: Pass, Message: "Studio plugin matches rojo " + want}
		default:
			return Check{Name: name, Status: Warn, Message: "could not confirm the Studio plugin is rojo " + want, Fix: "rojo plugin install (from the project root), then restart Studio"}
		}
	}
	return Check{Name: name, Status: Warn, Message: "Rojo Studio plugin not found at " + strings.Join(paths, ", "), Fix: "rojo plugin install (from the project root)"}
}

func looksLikeVersion(s string) bool {
	s = strings.TrimPrefix(s, "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return false
		}
	}
	return true
}

func checkGit(e Env, isProject bool) []Check {
	if !isProject {
		return []Check{{Name: "git", Status: Skip, Message: "not a project root"}}
	}
	if _, ok := e.LookPath("git"); !ok {
		return []Check{{Name: "git", Status: Fail, Message: "git is not on PATH", Fix: "install git"}}
	}
	if out, err := e.Run("git", "rev-parse", "--is-inside-work-tree"); err != nil || out != "true" {
		return []Check{{Name: "git", Status: Warn, Message: "not a git repository", Fix: "git init -b main && git config core.hooksPath .githooks"}}
	}
	var out []Check
	hooks, _ := e.Run("git", "config", "core.hooksPath")
	if hooks == ".githooks" {
		out = append(out, Check{Name: "git hooks", Status: Pass, Message: "core.hooksPath = .githooks"})
	} else {
		msg := "core.hooksPath is not set"
		if hooks != "" {
			msg = "core.hooksPath is " + hooks
		}
		out = append(out, Check{Name: "git hooks", Status: Fail, Message: msg, Fix: "git config core.hooksPath .githooks"})
	}
	branch, err := e.Run("git", "symbolic-ref", "--short", "HEAD")
	switch {
	case err != nil:
		out = append(out, Check{Name: "branch", Status: Warn, Message: "HEAD is detached", Fix: "git switch -c <name>"})
	case branch == "main":
		out = append(out, Check{Name: "branch", Status: Warn, Message: "on main; commits there are refused by the hooks", Fix: "git switch -c <name>"})
	default:
		out = append(out, Check{Name: "branch", Status: Pass, Message: "on " + branch})
	}
	status, err := e.Run("git", "status", "--porcelain")
	switch {
	case err != nil:
		out = append(out, Check{Name: "clean tree", Status: Warn, Message: "git status failed: " + firstLine(status)})
	case status != "":
		n := len(strings.Split(status, "\n"))
		out = append(out, Check{Name: "clean tree", Status: Warn, Message: plural(n, "uncommitted or untracked path"), Fix: "commit, stash, or gitignore them (git status)"})
	default:
		out = append(out, Check{Name: "clean tree", Status: Pass, Message: "nothing to commit"})
	}
	return out
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return strconv.Itoa(n) + " " + s + "s"
}

func checkAftman(e Env) Check {
	var found []string
	if e.exists(filepath.Join(e.Dir, "aftman.toml")) {
		found = append(found, "aftman.toml in this folder")
	}
	if e.Home != "" && e.exists(filepath.Join(e.Home, ".aftman")) {
		found = append(found, filepath.Join(e.Home, ".aftman"))
	}
	if len(found) == 0 {
		return Check{Name: "aftman", Status: Pass, Message: "no leftover Aftman files"}
	}
	return Check{Name: "aftman", Status: Warn, Message: "leftover Aftman: " + strings.Join(found, ", "),
		Fix: "Rokit replaces Aftman: move tools to rokit.toml, delete aftman.toml and ~/.aftman, and drop ~/.aftman/bin from PATH"}
}

// StudioMCPPaths lists the standard places of the Roblox Studio MCP server.
// On Windows the Versions folder name changes with every Studio update, so
// it is globbed.
func StudioMCPPaths(e Env) []string {
	switch e.GOOS {
	case "darwin":
		ps := []string{"/Applications/RobloxStudio.app/Contents/MacOS/StudioMCP"}
		if e.Home != "" {
			ps = append(ps, filepath.Join(e.Home, "Applications", "RobloxStudio.app", "Contents", "MacOS", "StudioMCP"))
		}
		return ps
	case "windows":
		la := e.Getenv("LOCALAPPDATA")
		if la == "" {
			return nil
		}
		ps := []string{filepath.Join(la, "Roblox", "mcp.bat")}
		if m, _ := filepath.Glob(filepath.Join(la, "Roblox", "Versions", "*", "StudioMCP.exe")); len(m) > 0 {
			ps = append(ps, m...)
		}
		return ps
	}
	return nil
}

func checkStudioMCP(e Env) Check {
	const name = "studio mcp"
	paths := StudioMCPPaths(e)
	if paths == nil {
		return Check{Name: name, Status: Skip, Message: "Roblox Studio does not run on " + e.GOOS}
	}
	for _, p := range paths {
		if e.exists(p) {
			return Check{Name: name, Status: Pass, Message: "found at " + p}
		}
	}
	return Check{Name: name, Status: Warn, Message: "Roblox Studio MCP server not found at the standard path",
		Fix: "install or update Roblox Studio, then enable Assistant > Manage MCP Servers > Enable Studio as MCP server"}
}

// toolFix covers a Rokit bug: `rokit update` can record a new version without
// installing it, leaving the launcher broken (rojo-rbx/rokit#115).
const toolFix = "rokit install (also needed after rokit update, which can record a new version without installing it: rojo-rbx/rokit#115)"
