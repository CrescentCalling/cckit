// Package scaffold renders the embedded Roblox project template.
package scaffold

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"
)

//go:embed all:template
var templateFS embed.FS

// ManifestName is the file that records what the kit wrote.
const ManifestName = ".cckit.json"

// Answers are the values a person gives to cckit init.
type Answers struct {
	Name       string `json:"name"`
	GroupID    string `json:"group_id,omitempty"`
	UserID     string `json:"user_id,omitempty"`
	PlaceID    string `json:"place_id,omitempty"`
	UniverseID string `json:"universe_id,omitempty"`
}

var (
	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.'&!:-]*$`)
	idRe   = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
)

// MaxNameLength is the longest game name accepted.
const MaxNameLength = 50

// ValidateName checks a game name. The allowed characters need no escaping in
// Luau strings, JSON or Markdown, so templates can insert the name as is.
func ValidateName(name string) error {
	if name == "" {
		return errors.New("game name is required")
	}
	if len(name) > MaxNameLength {
		return fmt.Errorf("game name is longer than %d characters", MaxNameLength)
	}
	if strings.TrimSpace(name) != name || strings.Contains(name, "  ") {
		return errors.New("game name has leading, trailing or repeated spaces")
	}
	if !nameRe.MatchString(name) {
		return errors.New("game name may use letters, digits, spaces and _ . ' & ! : - and must start with a letter or digit")
	}
	return nil
}

// ValidateID checks an optional numeric Roblox ID. Empty is allowed.
func ValidateID(label, id string) error {
	if id == "" {
		return nil
	}
	if !idRe.MatchString(id) {
		return fmt.Errorf("%s must be a positive whole number, got %q", label, id)
	}
	return nil
}

// Validate checks every answer.
func (a Answers) Validate() error {
	if err := ValidateName(a.Name); err != nil {
		return err
	}
	if a.GroupID != "" && a.UserID != "" {
		return errors.New("give a group ID or a user ID, not both")
	}
	for _, c := range []struct{ label, v string }{
		{"group ID", a.GroupID}, {"user ID", a.UserID}, {"place ID", a.PlaceID}, {"universe ID", a.UniverseID},
	} {
		if err := ValidateID(c.label, c.v); err != nil {
			return err
		}
	}
	return nil
}

// File is one rendered project file.
type File struct {
	Path    string // slash-separated, relative to the project root
	Content []byte
	Mode    os.FileMode
	Managed bool // true: owned by the kit; false: starter code the project owns
}

// starterFiles are written once and then belong to the project.
var starterFiles = map[string]bool{
	"README.md":                   true,
	"default.project.json":        true,
	"src/shared/GameInfo.luau":    true,
	"src/server/Main.server.luau": true,
	"src/client/Main.client.luau": true,
	"tests/GameInfo.spec.luau":    true,
}

// executables get mode 0755.
var executables = map[string]bool{
	"scripts/check.sh":     true,
	".githooks/pre-commit": true,
	".githooks/pre-push":   true,
}

// ManagedHeader returns the one-line marker for a managed file, in that
// file's comment syntax, or "" for files that cannot carry a comment (JSON).
func ManagedHeader(p, version string) string {
	text := "managed by cckit v" + version
	base := path.Base(p)
	switch {
	case strings.HasSuffix(base, ".json") || base == ".luaurc":
		return ""
	case strings.HasSuffix(base, ".luau") || strings.HasSuffix(base, ".lua"):
		return "-- " + text
	case strings.HasSuffix(base, ".md"):
		return "<!-- " + text + " -->"
	default: // .toml, .yml, .sh, hooks, .gitignore
		return "# " + text
	}
}

// addHeader puts the header on the first line, or on the second when the
// first line is a shebang or a Luau directive (--!strict) that must lead.
func addHeader(content []byte, header string) []byte {
	if header == "" {
		return content
	}
	if bytes.HasPrefix(content, []byte("#!")) || bytes.HasPrefix(content, []byte("--!")) {
		i := bytes.IndexByte(content, '\n')
		if i < 0 {
			return append(append(append([]byte{}, content...), '\n'), []byte(header+"\n")...)
		}
		out := append([]byte{}, content[:i+1]...)
		out = append(out, header+"\n"...)
		return append(out, content[i+1:]...)
	}
	return append([]byte(header+"\n"), content...)
}

// Render produces every project file for the answers, sorted by path.
func Render(a Answers, version string) ([]File, error) {
	if err := a.Validate(); err != nil {
		return nil, err
	}
	var files []File
	err := fs.WalkDir(templateFS, "template", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := templateFS.ReadFile(p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, "template/")
		if strings.HasSuffix(rel, ".tmpl") {
			rel = strings.TrimSuffix(rel, ".tmpl")
			t, err := template.New(rel).Option("missingkey=error").Parse(string(raw))
			if err != nil {
				return fmt.Errorf("parse %s: %w", rel, err)
			}
			var buf bytes.Buffer
			if err := t.Execute(&buf, a); err != nil {
				return fmt.Errorf("render %s: %w", rel, err)
			}
			raw = buf.Bytes()
		}
		f := File{Path: rel, Content: raw, Mode: 0o644, Managed: !starterFiles[rel]}
		if executables[rel] {
			f.Mode = 0o755
		}
		if f.Managed {
			f.Content = addHeader(f.Content, ManagedHeader(rel, version))
		}
		files = append(files, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// ManagedFile is one entry in the manifest.
type ManagedFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Manifest is the content of .cckit.json.
type Manifest struct {
	KitVersion   string        `json:"kit_version"`
	Answers      Answers       `json:"answers"`
	ManagedFiles []ManagedFile `json:"managed_files"`
	StarterFiles []string      `json:"starter_files"`
}

// BuildManifest describes rendered files.
func BuildManifest(a Answers, version string, files []File) Manifest {
	m := Manifest{KitVersion: version, Answers: a, ManagedFiles: []ManagedFile{}, StarterFiles: []string{}}
	for _, f := range files {
		if f.Managed {
			sum := sha256.Sum256(f.Content)
			m.ManagedFiles = append(m.ManagedFiles, ManagedFile{Path: f.Path, SHA256: hex.EncodeToString(sum[:])})
		} else {
			m.StarterFiles = append(m.StarterFiles, f.Path)
		}
	}
	return m
}

// Encode returns the manifest as indented JSON with a trailing newline.
func (m Manifest) Encode() []byte {
	b, _ := json.MarshalIndent(m, "", "  ") // cannot fail: plain strings only
	return append(b, '\n')
}

// ReadManifest loads .cckit.json from a project directory.
func ReadManifest(dir string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(b, &m)
	return m, err
}

// Paths lists every path Generate writes, manifest included.
func Paths(files []File) []string {
	out := make([]string, 0, len(files)+1)
	for _, f := range files {
		out = append(out, f.Path)
	}
	return append(out, ManifestName)
}

// Clashes returns the paths that already exist in dir.
func Clashes(dir string, files []File) []string {
	var out []string
	for _, p := range Paths(files) {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// Write writes the files and the manifest into dir. It never overwrites: if
// any target exists it returns an error before writing anything.
func Write(dir string, a Answers, version string, files []File) error {
	if c := Clashes(dir, files); len(c) > 0 {
		return fmt.Errorf("refusing to overwrite existing files: %s", strings.Join(c, ", "))
	}
	for _, f := range files {
		target := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := writeNew(target, f.Content, f.Mode); err != nil {
			return err
		}
	}
	return writeNew(filepath.Join(dir, ManifestName), BuildManifest(a, version, files).Encode(), 0o644)
}

// writeNew creates a file that must not exist yet.
func writeNew(target string, content []byte, mode os.FileMode) error {
	fh, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := fh.Write(content); err != nil {
		fh.Close()
		return err
	}
	if err := fh.Close(); err != nil {
		return err
	}
	return os.Chmod(target, mode) // umask may have cleared bits
}
