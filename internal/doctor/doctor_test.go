package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const rokitToml = `# Toolchain pinned for this repo.
[tools]
rojo = "rojo-rbx/rojo@7.7.1"
selene = "Kampfkarren/selene@0.33.0" # trailing comment
"luau-lsp" = "JohnnyMorganz/luau-lsp@v1.70.1"

[other]
ignored = "a/b@1.0.0"
`

func TestParseRokitToml(t *testing.T) {
	got := ParseRokitToml([]byte(rokitToml))
	want := []Tool{
		{"rojo", "rojo-rbx/rojo", "7.7.1"},
		{"selene", "Kampfkarren/selene", "0.33.0"},
		{"luau-lsp", "JohnnyMorganz/luau-lsp", "1.70.1"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("tool %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestContainsVersion(t *testing.T) {
	cases := []struct {
		out, v string
		want   bool
	}{
		{"Rojo 7.7.1", "7.7.1", true},
		{"selene 0.33.0\n", "0.33.0", true},
		{"lune v0.11.2", "0.11.2", true},
		{"Rojo 7.7.10", "7.7.1", false},
		{"Rojo 17.7.1", "7.7.1", false},
		{"", "1.0.0", false},
	}
	for _, c := range cases {
		if got := containsVersion(c.out, c.v); got != c.want {
			t.Errorf("containsVersion(%q, %q) = %v", c.out, c.v, got)
		}
	}
}

// fakeBin writes shell scripts that print fixed output, standing in for tools.
func fakeBin(t *testing.T, tools map[string]string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake tools are shell scripts")
	}
	dir := t.TempDir()
	for name, out := range tools {
		script := "#!/bin/sh\necho '" + out + "'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func find(checks []Check, name string) Check {
	for _, c := range checks {
		if c.Name == name {
			return c
		}
	}
	return Check{Status: "missing"}
}

func baseEnv(t *testing.T, path string) Env {
	return Env{Dir: t.TempDir(), Home: t.TempDir(), GOOS: "linux", Getenv: func(string) string { return "" }, Path: path}
}

func TestRokitMissingFails(t *testing.T) {
	e := baseEnv(t, fakeBin(t, nil))
	checks := Run(e)
	c := find(checks, "rokit")
	if c.Status != Fail || !strings.Contains(c.Fix, "install.sh") {
		t.Errorf("rokit check = %+v", c)
	}
	if !Failed(checks) {
		t.Error("Failed = false")
	}
	if find(checks, "tools").Status != Skip {
		t.Error("tools should be skipped outside a project")
	}
}

func TestToolVersions(t *testing.T) {
	bin := fakeBin(t, map[string]string{
		"rokit":    "rokit 1.2.0",
		"rojo":     "Rojo 7.7.1",
		"selene":   "selene 0.30.0",
		"luau-lsp": "1.70.1",
	})
	e := baseEnv(t, bin)
	if err := os.WriteFile(filepath.Join(e.Dir, "rokit.toml"), []byte(rokitToml), 0o644); err != nil {
		t.Fatal(err)
	}
	checks := Run(e)
	if c := find(checks, "rokit"); c.Status != Pass {
		t.Errorf("rokit = %+v", c)
	}
	if c := find(checks, "tool rojo"); c.Status != Pass {
		t.Errorf("rojo = %+v", c)
	}
	if c := find(checks, "tool selene"); c.Status != Fail || !strings.Contains(c.Message, "expected 0.33.0") {
		t.Errorf("selene = %+v", c)
	}
	if c := find(checks, "tool luau-lsp"); c.Status != Pass {
		t.Errorf("luau-lsp = %+v", c)
	}
}

func TestToolNotOnPath(t *testing.T) {
	e := baseEnv(t, fakeBin(t, map[string]string{"rokit": "rokit 1.2.0"}))
	os.WriteFile(filepath.Join(e.Dir, "rokit.toml"), []byte(rokitToml), 0o644)
	if c := find(Run(e), "tool rojo"); c.Status != Fail || !strings.Contains(c.Message, "not on PATH") {
		t.Errorf("rojo = %+v", c)
	}
}

func TestAftman(t *testing.T) {
	e := baseEnv(t, "")
	if c := checkAftman(e); c.Status != Pass {
		t.Errorf("clean: %+v", c)
	}
	os.WriteFile(filepath.Join(e.Dir, "aftman.toml"), nil, 0o644)
	os.Mkdir(filepath.Join(e.Home, ".aftman"), 0o755)
	c := checkAftman(e)
	if c.Status != Warn || !strings.Contains(c.Message, "aftman.toml") || !strings.Contains(c.Message, ".aftman") {
		t.Errorf("leftover: %+v", c)
	}
}

func TestRojoPluginDarwin(t *testing.T) {
	e := baseEnv(t, "")
	e.GOOS = "darwin"
	tools := []Tool{{Name: "rojo", Version: "7.7.1"}}
	if c := checkRojoPlugin(e, tools); c.Status != Warn || !strings.Contains(c.Fix, "rojo plugin install") {
		t.Errorf("missing plugin: %+v", c)
	}
	dir := filepath.Join(e.Home, "Documents", "Roblox", "Plugins")
	os.MkdirAll(dir, 0o755)
	plugin := filepath.Join(dir, "RojoManagedPlugin.rbxm")
	os.WriteFile(plugin, []byte("<roblox!\x00...7.7.1PRNT"), 0o644)
	if c := checkRojoPlugin(e, tools); c.Status != Pass {
		t.Errorf("matching plugin: %+v", c)
	}
	os.WriteFile(plugin, []byte("<roblox!\x00...7.6.0PRNT"), 0o644)
	if c := checkRojoPlugin(e, tools); c.Status != Warn {
		t.Errorf("old plugin: %+v", c)
	}
	e.GOOS = "linux"
	if c := checkRojoPlugin(e, tools); c.Status != Skip {
		t.Errorf("linux: %+v", c)
	}
}

func TestStudioMCPWindows(t *testing.T) {
	e := baseEnv(t, "")
	e.GOOS = "windows"
	la := t.TempDir()
	e.Getenv = func(k string) string {
		if k == "LOCALAPPDATA" {
			return la
		}
		return ""
	}
	if c := checkStudioMCP(e); c.Status != Warn {
		t.Errorf("missing: %+v", c)
	}
	v := filepath.Join(la, "Roblox", "Versions", "version-abc")
	os.MkdirAll(v, 0o755)
	os.WriteFile(filepath.Join(v, "StudioMCP.exe"), nil, 0o644)
	if c := checkStudioMCP(e); c.Status != Pass {
		t.Errorf("present: %+v", c)
	}
}

func TestStudioMCPDarwinHome(t *testing.T) {
	e := baseEnv(t, "")
	e.GOOS = "darwin"
	p := filepath.Join(e.Home, "Applications", "RobloxStudio.app", "Contents", "MacOS")
	os.MkdirAll(p, 0o755)
	os.WriteFile(filepath.Join(p, "StudioMCP"), nil, 0o755)
	if c := checkStudioMCP(e); c.Status != Pass {
		t.Errorf("home app: %+v", c)
	}
}

func TestGitChecks(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	os.WriteFile(cfg, nil, 0o644)
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	e := baseEnv(t, filepath.Dir(gitPath))
	os.WriteFile(filepath.Join(e.Dir, "rokit.toml"), []byte("[tools]\n"), 0o644)

	if c := find(checkGit(e, true), "git"); c.Status != Warn {
		t.Errorf("no repo: %+v", c)
	}
	mustGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = e.Dir
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, b)
		}
	}
	mustGit("init", "-q")
	mustGit("symbolic-ref", "HEAD", "refs/heads/main")
	checks := checkGit(e, true)
	if c := find(checks, "git hooks"); c.Status != Fail {
		t.Errorf("hooks unset: %+v", c)
	}
	if c := find(checks, "branch"); c.Status != Warn {
		t.Errorf("main: %+v", c)
	}
	if c := find(checks, "clean tree"); c.Status != Warn {
		t.Errorf("untracked rokit.toml: %+v", c)
	}

	mustGit("config", "core.hooksPath", ".githooks")
	mustGit("switch", "-q", "-c", "work")
	mustGit("add", "rokit.toml")
	mustGit("-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", "Add rokit.toml")
	checks = checkGit(e, true)
	for _, name := range []string{"git hooks", "branch", "clean tree"} {
		if c := find(checks, name); c.Status != Pass {
			t.Errorf("%s: %+v", name, c)
		}
	}
	if find(checkGit(e, false), "git").Status != Skip {
		t.Error("non-project should skip git checks")
	}
}
