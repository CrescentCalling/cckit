package scaffold

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/golden from the current template")

// goldenDir holds the expected output for the fixed answers.
const goldenDir = "../../testdata/golden"

// goldenVersion keeps golden files stable across cckit releases.
const goldenVersion = "0.0.0-golden"

// largeFile files are stored in golden as <path>.sha256 to keep the repo small
// (roblox.yml is ~800 KB).
const largeFile = 64 * 1024

// goldenTree maps each golden path to its expected content.
func goldenTree(t *testing.T) map[string][]byte {
	t.Helper()
	files, err := Render(fixed, goldenVersion)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range files {
		if len(f.Content) > largeFile {
			sum := sha256.Sum256(f.Content)
			out[f.Path+".sha256"] = []byte(hex.EncodeToString(sum[:]) + "\n")
			continue
		}
		out[f.Path] = f.Content
	}
	out[ManifestName] = BuildManifest(fixed, goldenVersion, files).Encode()
	return out
}

func TestGolden(t *testing.T) {
	want := goldenTree(t)
	if *update {
		if err := os.RemoveAll(goldenDir); err != nil {
			t.Fatal(err)
		}
		for p, b := range want {
			target := filepath.Join(goldenDir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	got := map[string][]byte{}
	err := filepath.WalkDir(goldenDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(goldenDir, p)
		b, err := os.ReadFile(p)
		got[filepath.ToSlash(rel)] = b
		return err
	})
	if err != nil {
		t.Fatalf("read golden (run go test ./internal/scaffold -update to create it): %v", err)
	}
	var paths []string
	for p := range want {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		g, ok := got[p]
		if !ok {
			t.Errorf("golden lacks %s", p)
			continue
		}
		// Git on Windows may check text out with CRLF.
		if strings.ReplaceAll(string(g), "\r\n", "\n") != string(want[p]) {
			t.Errorf("%s differs from golden (run go test ./internal/scaffold -update after checking the change)", p)
		}
		delete(got, p)
	}
	for p := range got {
		t.Errorf("golden has extra file %s", p)
	}
}
