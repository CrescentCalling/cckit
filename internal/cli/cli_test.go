package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CrescentCalling/cckit/internal/scaffold"
)

func TestParseInitArgs(t *testing.T) {
	o, err := parseInitArgs([]string{"proj", "--name", "Moon", "--group=5", "--place", "6", "--universe", "7", "--yes", "--no-install", "--force"})
	if err != nil {
		t.Fatal(err)
	}
	want := scaffold.Answers{Name: "Moon", GroupID: "5", PlaceID: "6", UniverseID: "7"}
	if o.Dir != "proj" || o.Answers != want || !o.Yes || !o.NoInstall || !o.Force {
		t.Errorf("got %+v", o)
	}

	o, err = parseInitArgs(nil)
	if err != nil || o.Dir != "." || o.Yes {
		t.Errorf("defaults: %+v, %v", o, err)
	}

	bad := [][]string{
		{"--yes"},         // name required with --yes
		{"--name", ""},    // empty name given
		{"--name", `a"b`}, // invalid name
		{"--name", "A", "--group", "1", "--user", "2"},
		{"--name", "A", "--place", "abc"},
		{"--name", "A", "--universe", "-1"},
		{"a", "b"}, // two folders
		{"--bogus"},
	}
	for _, args := range bad {
		if _, err := parseInitArgs(args); err == nil {
			t.Errorf("parseInitArgs(%q) = nil error", args)
		}
	}
}

func TestCheckDir(t *testing.T) {
	root := t.TempDir()
	if err := checkDir(filepath.Join(root, "missing"), false); err != nil {
		t.Errorf("missing dir: %v", err)
	}
	empty := filepath.Join(root, "empty")
	mustMkdir(t, empty)
	if err := checkDir(empty, false); err != nil {
		t.Errorf("empty dir: %v", err)
	}
	onlyGit := filepath.Join(root, "git")
	mustMkdir(t, filepath.Join(onlyGit, ".git"))
	if err := checkDir(onlyGit, false); err != nil {
		t.Errorf("lone .git: %v", err)
	}
	full := filepath.Join(root, "full")
	mustMkdir(t, full)
	mustWrite(t, filepath.Join(full, "notes.txt"), "x")
	if err := checkDir(full, false); err == nil {
		t.Error("non-empty dir accepted without --force")
	}
	if err := checkDir(full, true); err != nil {
		t.Errorf("non-empty dir with --force: %v", err)
	}
}

// isolateGit gives git a predictable identity and no user or system config.
func isolateGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	mustWrite(t, cfg, "")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

func run(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}

func TestInitNoInstall(t *testing.T) {
	isolateGit(t)
	dir := filepath.Join(t.TempDir(), "game")
	code, out, errs := run(t, "", "init", dir, "--name", "Moon Garden", "--user", "42", "--yes", "--no-install")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if git(t, dir, "symbolic-ref", "--short", "HEAD") != "main" {
		t.Error("not on main")
	}
	if git(t, dir, "config", "core.hooksPath") != ".githooks" {
		t.Error("hooks not enabled")
	}
	if got := git(t, dir, "log", "--format=%s"); got != "Scaffold Moon Garden with cckit v1.0.0-dev" {
		t.Errorf("log = %q", got)
	}
	if st := git(t, dir, "status", "--porcelain"); st != "" {
		t.Errorf("tree not clean after init:\n%s", st)
	}
	m, err := scaffold.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Answers.UserID != "42" || m.Answers.Name != "Moon Garden" {
		t.Errorf("manifest answers = %+v", m.Answers)
	}
	for _, want := range []string{"rojo plugin install", "rojo serve", "MCP", "gh repo create", "--no-install"} {
		if !strings.Contains(out, want) {
			t.Errorf("next steps lack %q", want)
		}
	}
	// The hook now refuses commits on main.
	if runtime.GOOS != "windows" {
		cmd := exec.Command("git", "commit", "--allow-empty", "-m", "Try main")
		cmd.Dir = dir
		if err := cmd.Run(); err == nil {
			t.Error("pre-commit hook allowed a commit on main")
		}
	}
}

func TestInitPrompts(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	// Invalid name first, then a valid one; blank group; user 9; bad place then
	// a good one; blank universe.
	stdin := "bad\"name\nStar Port\n\n9\nxyz\n55\n\n"
	code, out, errs := run(t, stdin, "init", dir, "--no-install")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	m, err := scaffold.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := scaffold.Answers{Name: "Star Port", UserID: "9", PlaceID: "55"}
	if m.Answers != want {
		t.Errorf("answers = %+v, want %+v", m.Answers, want)
	}
}

func TestInitPromptEOFWithoutName(t *testing.T) {
	isolateGit(t)
	code, _, errs := run(t, "", "init", t.TempDir(), "--no-install")
	if code != ExitInvalid || !strings.Contains(errs, "no answer") {
		t.Errorf("exit %d, stderr %q", code, errs)
	}
}

func TestInitRefusesNonEmpty(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "notes.txt"), "x")
	code, _, errs := run(t, "", "init", dir, "--name", "G", "--yes", "--no-install")
	if code != ExitInvalid || !strings.Contains(errs, "not empty") {
		t.Errorf("exit %d, stderr %q", code, errs)
	}
}

func TestInitForceListsClashes(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "rokit.toml"), "mine")
	mustMkdir(t, filepath.Join(dir, "docs"))
	mustWrite(t, filepath.Join(dir, "docs", "DEVELOPMENT.md"), "mine")
	code, _, errs := run(t, "", "init", dir, "--name", "G", "--yes", "--no-install", "--force")
	if code != ExitInvalid {
		t.Fatalf("exit %d, want 1", code)
	}
	for _, want := range []string{"rokit.toml", "docs/DEVELOPMENT.md"} {
		if !strings.Contains(errs, want) {
			t.Errorf("clash list lacks %s: %q", want, errs)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "rokit.toml")); string(b) != "mine" {
		t.Error("rokit.toml overwritten")
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
		t.Error("files written despite clashes")
	}
}

func TestInitForceAddsBesideOtherFiles(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "notes.txt"), "x")
	code, out, errs := run(t, "", "init", dir, "--name", "G", "--yes", "--no-install", "--force")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	// The scaffold commit holds only kit files; notes.txt stays untracked.
	if got := git(t, dir, "status", "--porcelain"); got != "?? notes.txt" {
		t.Errorf("status = %q", got)
	}
}

func TestInitMissingRokit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PATH faking uses symlinks")
	}
	isolateGit(t)
	gitPath, _ := exec.LookPath("git")
	bin := t.TempDir()
	if err := os.Symlink(gitPath, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir()) // no ~/.rokit/bin either
	dir := filepath.Join(t.TempDir(), "g")
	code, _, errs := run(t, "", "init", dir, "--name", "G", "--yes")
	if code != ExitTool || !strings.Contains(errs, "rokit is not installed") || !strings.Contains(errs, "install.sh") {
		t.Errorf("exit %d, stderr %q", code, errs)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("init wrote files before finding rokit missing")
	}
}

func TestInitInvalidFlagsExit1(t *testing.T) {
	code, _, _ := run(t, "", "init", "--yes")
	if code != ExitInvalid {
		t.Errorf("exit %d, want 1", code)
	}
}

func TestVersionAndHelp(t *testing.T) {
	code, out, _ := run(t, "", "version")
	if code != 0 || !strings.HasPrefix(out, "cckit ") {
		t.Errorf("version: %d %q", code, out)
	}
	for _, args := range [][]string{{"--help"}, {"help"}, {}, {"init", "--help"}} {
		code, out, _ = run(t, "", args...)
		if code != 0 || !strings.Contains(out, "cckit init") {
			t.Errorf("%v: %d %q", args, code, out)
		}
	}
	if code, _, _ = run(t, "", "nope"); code != ExitInvalid {
		t.Errorf("unknown command exit %d", code)
	}
}

func TestDoctorJSON(t *testing.T) {
	code, out, _ := run(t, "", "doctor", t.TempDir(), "--json")
	var rep doctorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if len(rep.Checks) == 0 || len(rep.Pitfalls) == 0 {
		t.Errorf("report = %+v", rep)
	}
	if (code == 0) != rep.OK {
		t.Errorf("exit %d but ok=%v", code, rep.OK)
	}
	if code, _, _ := run(t, "", "doctor", "--bogus"); code != ExitInvalid {
		t.Errorf("bad flag exit %d", code)
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
