package scaffold

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var fixed = Answers{Name: "Moon Garden", GroupID: "1001", PlaceID: "2002", UniverseID: "3003"}

func TestValidateName(t *testing.T) {
	good := []string{"Moon Garden", "A", "Tower 2", "Bob's Obby", "Ships & Stars!", "x-y_z.v:2"}
	for _, n := range good {
		if err := ValidateName(n); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", n, err)
		}
	}
	bad := []string{"", " Lead", "Trail ", "two  spaces", `quote"d`, `back\slash`, "-dash", "new\nline", "{{.Name}}", strings.Repeat("a", 51), "émoji"}
	for _, n := range bad {
		if err := ValidateName(n); err == nil {
			t.Errorf("ValidateName(%q) = nil, want error", n)
		}
	}
}

func TestValidateID(t *testing.T) {
	for _, id := range []string{"", "1", "123456789012"} {
		if err := ValidateID("x", id); err != nil {
			t.Errorf("ValidateID(%q) = %v", id, err)
		}
	}
	for _, id := range []string{"0", "012", "-5", "1.5", "abc", " 1", "123456789012345678901"} {
		if err := ValidateID("x", id); err == nil {
			t.Errorf("ValidateID(%q) = nil, want error", id)
		}
	}
}

func TestAnswersValidateGroupAndUser(t *testing.T) {
	a := Answers{Name: "G", GroupID: "1", UserID: "2"}
	if err := a.Validate(); err == nil {
		t.Fatal("group and user together should fail")
	}
}

func TestManagedHeader(t *testing.T) {
	cases := map[string]string{
		"scripts/check.sh":         "# managed by cckit v9.9.9",
		".githooks/pre-push":       "# managed by cckit v9.9.9",
		"rokit.toml":               "# managed by cckit v9.9.9",
		".github/workflows/ci.yml": "# managed by cckit v9.9.9",
		".gitignore":               "# managed by cckit v9.9.9",
		"tests/run.luau":           "-- managed by cckit v9.9.9",
		"docs/DEVELOPMENT.md":      "<!-- managed by cckit v9.9.9 -->",
		"default.project.json":     "",
		".luaurc":                  "",
	}
	for p, want := range cases {
		if got := ManagedHeader(p, "9.9.9"); got != want {
			t.Errorf("ManagedHeader(%q) = %q, want %q", p, got, want)
		}
	}
}

func TestAddHeader(t *testing.T) {
	cases := []struct{ in, header, want string }{
		{"a\nb\n", "# h", "# h\na\nb\n"},
		{"#!/bin/sh\necho\n", "# h", "#!/bin/sh\n# h\necho\n"},
		{"--!strict\nlocal x = 1\n", "-- h", "--!strict\n-- h\nlocal x = 1\n"},
		{"#!/bin/sh", "# h", "#!/bin/sh\n# h\n"},
		{"{}\n", "", "{}\n"},
	}
	for _, c := range cases {
		if got := string(addHeader([]byte(c.in), c.header)); got != c.want {
			t.Errorf("addHeader(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRenderFiles(t *testing.T) {
	files, err := Render(fixed, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]File{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	required := []string{
		"rokit.toml", "default.project.json", ".luaurc", "stylua.toml", "selene.toml", "roblox.yml",
		"src/shared/GameInfo.luau", "src/server/Main.server.luau", "src/client/Main.client.luau",
		"tests/run.luau", "tests/GameInfo.spec.luau", "scripts/check.sh",
		".github/workflows/ci.yml", ".github/workflows/main-guard.yml",
		".githooks/pre-commit", ".githooks/pre-push", ".gitignore",
		"AGENTS.md", "CLAUDE.md", "docs/DEVELOPMENT.md", "README.md",
	}
	for _, p := range required {
		if _, ok := byPath[p]; !ok {
			t.Errorf("missing %s", p)
		}
	}
	if len(files) != len(required) {
		t.Errorf("rendered %d files, want %d", len(files), len(required))
	}
	for _, f := range files {
		if strings.HasSuffix(f.Path, ".tmpl") {
			t.Errorf("%s kept its .tmpl suffix", f.Path)
		}
		h := ManagedHeader(f.Path, "9.9.9")
		if f.Managed && h != "" && !strings.Contains(firstLines(f.Content, 2), h) {
			t.Errorf("%s lacks the managed header in its first two lines", f.Path)
		}
		if !f.Managed && strings.Contains(string(f.Content), "managed by cckit") {
			t.Errorf("starter file %s carries the managed header", f.Path)
		}
		if strings.Contains(string(f.Content), "{{.") {
			t.Errorf("%s has an unrendered placeholder", f.Path)
		}
	}
	for _, p := range []string{"scripts/check.sh", ".githooks/pre-commit", ".githooks/pre-push"} {
		if byPath[p].Mode != 0o755 {
			t.Errorf("%s mode = %o, want 755", p, byPath[p].Mode)
		}
	}
	if !strings.Contains(string(byPath["src/shared/GameInfo.luau"].Content), `GameInfo.NAME = "Moon Garden"`) {
		t.Error("GameInfo does not carry the name")
	}
	if !strings.Contains(string(byPath["default.project.json"].Content), `"name": "Moon Garden"`) {
		t.Error("project file does not carry the name")
	}
	agents := string(byPath["AGENTS.md"].Content)
	for _, want := range []string{"| Owner | Group 1001 |", "| Place | 2002 |", "| Universe | 3003 |"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
	gi := string(byPath[".gitignore"].Content)
	for _, want := range []string{".claude/", "build/"} {
		if !strings.Contains(gi, want) {
			t.Errorf(".gitignore lacks %s", want)
		}
	}
	dev := string(byPath["docs/DEVELOPMENT.md"].Content)
	for _, want := range []string{"## Known pitfalls", "rojo serve", "claude --continue", "codex exec", "CollisionFidelity", "player-device"} {
		if !strings.Contains(dev, want) {
			t.Errorf("DEVELOPMENT.md lacks %q", want)
		}
	}
}

func TestRenderOwnerVariants(t *testing.T) {
	cases := []struct {
		a    Answers
		want string
	}{
		{Answers{Name: "G", UserID: "77"}, "| Owner | User 77 |"},
		{Answers{Name: "G"}, "| Owner | not set |"},
	}
	for _, c := range cases {
		files, err := Render(c.a, "1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f.Path == "AGENTS.md" && !strings.Contains(string(f.Content), c.want) {
				t.Errorf("AGENTS.md for %+v lacks %q", c.a, c.want)
			}
		}
	}
}

func TestRenderRejectsInvalid(t *testing.T) {
	if _, err := Render(Answers{Name: `bad"name`}, "1.0.0"); err == nil {
		t.Fatal("want error for invalid name")
	}
}

func TestManifestRoundTrip(t *testing.T) {
	files, err := Render(fixed, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := Write(dir, fixed, "9.9.9", files); err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.KitVersion != "9.9.9" || !reflect.DeepEqual(m.Answers, fixed) {
		t.Errorf("manifest = %+v", m)
	}
	managed := map[string]bool{}
	for _, mf := range m.ManagedFiles {
		managed[mf.Path] = true
		if len(mf.SHA256) != 64 {
			t.Errorf("%s sha256 = %q", mf.Path, mf.SHA256)
		}
	}
	if !managed[".luaurc"] || !managed["scripts/check.sh"] {
		t.Error("managed files missing from manifest")
	}
	if managed["default.project.json"] || managed["src/shared/GameInfo.luau"] {
		t.Error("starter files listed as managed")
	}
	if len(m.ManagedFiles)+len(m.StarterFiles) != len(files) {
		t.Errorf("manifest lists %d files, want %d", len(m.ManagedFiles)+len(m.StarterFiles), len(files))
	}
	st, err := os.Stat(filepath.Join(dir, "scripts", "check.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o100 == 0 && os.PathSeparator == '/' {
		t.Error("check.sh is not executable")
	}
}

func TestWriteNeverOverwrites(t *testing.T) {
	files, err := Render(fixed, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rokit.toml"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Clashes(dir, files); !reflect.DeepEqual(got, []string{"rokit.toml"}) {
		t.Errorf("Clashes = %v", got)
	}
	if err := Write(dir, fixed, "1.0.0", files); err == nil {
		t.Fatal("Write should refuse")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "rokit.toml"))
	if string(b) != "mine" {
		t.Error("rokit.toml was overwritten")
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
		t.Error("Write wrote files despite a clash")
	}
}

func firstLines(b []byte, n int) string {
	lines := strings.SplitN(string(b), "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
