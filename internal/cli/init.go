package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/CrescentCalling/cckit/internal/doctor"
	"github.com/CrescentCalling/cckit/internal/scaffold"
	"github.com/CrescentCalling/cckit/internal/version"
)

type initOptions struct {
	Dir       string
	Answers   scaffold.Answers
	Yes       bool
	Force     bool
	NoInstall bool
	nameSet   bool
}

var errHelp = errors.New("help requested")

// parseInitArgs parses init flags. Flags may come before or after the folder.
func parseInitArgs(args []string) (initOptions, error) {
	var o initOptions
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Answers.Name, "name", "", "")
	fs.StringVar(&o.Answers.GroupID, "group", "", "")
	fs.StringVar(&o.Answers.UserID, "user", "", "")
	fs.StringVar(&o.Answers.PlaceID, "place", "", "")
	fs.StringVar(&o.Answers.UniverseID, "universe", "", "")
	fs.BoolVar(&o.Yes, "yes", false, "")
	fs.BoolVar(&o.Force, "force", false, "")
	fs.BoolVar(&o.NoInstall, "no-install", false, "")
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return o, errHelp
			}
			return o, err
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
	if len(positional) > 1 {
		return o, fmt.Errorf("expected at most one folder, got %d: %s", len(positional), strings.Join(positional, " "))
	}
	o.Dir = "."
	if len(positional) == 1 {
		o.Dir = positional[0]
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "name" {
			o.nameSet = true
		}
	})
	o.Answers.Name = strings.TrimSpace(o.Answers.Name)
	if o.Yes && o.Answers.Name == "" {
		return o, errors.New("--name is required with --yes")
	}
	if o.nameSet || o.Answers.Name != "" {
		if err := scaffold.ValidateName(o.Answers.Name); err != nil {
			return o, err
		}
	}
	if o.Answers.GroupID != "" && o.Answers.UserID != "" {
		return o, errors.New("give --group or --user, not both")
	}
	for _, c := range []struct{ label, v string }{
		{"--group", o.Answers.GroupID}, {"--user", o.Answers.UserID}, {"--place", o.Answers.PlaceID}, {"--universe", o.Answers.UniverseID},
	} {
		if err := scaffold.ValidateID(c.label, c.v); err != nil {
			return o, err
		}
	}
	return o, nil
}

// checkDir decides whether init may write into dir. A missing folder is fine
// (it is created); so is an empty one or one holding only .git. Anything else
// needs force.
func checkDir(dir string, force bool) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var other []string
	for _, e := range entries {
		if e.Name() != ".git" {
			other = append(other, e.Name())
		}
	}
	if len(other) > 0 && !force {
		if len(other) > 5 {
			other = append(other[:5], "...")
		}
		return fmt.Errorf("%s is not empty (%s); use an empty folder, or --force to add files without overwriting", dir, strings.Join(other, ", "))
	}
	return nil
}

// prompter asks for missing answers on stdin.
type prompter struct {
	in  *bufio.Reader
	out io.Writer
}

func (p prompter) ask(question string) (string, error) {
	fmt.Fprint(p.out, question)
	line, err := p.in.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		if errors.Is(err, io.EOF) {
			fmt.Fprintln(p.out)
		}
		return strings.TrimSpace(line), err
	}
	return strings.TrimSpace(line), nil
}

// askValid repeats a question until validate accepts the answer.
func (p prompter) askValid(question string, validate func(string) error) (string, error) {
	for tries := 0; tries < 5; tries++ {
		v, err := p.ask(question)
		if err != nil {
			if errors.Is(err, io.EOF) {
				if verr := validate(""); verr == nil {
					return "", nil
				}
				return "", errors.New("no answer (end of input)")
			}
			return "", err
		}
		if verr := validate(v); verr != nil {
			fmt.Fprintf(p.out, "  %s\n", verr)
			continue
		}
		return v, nil
	}
	return "", errors.New("too many invalid answers")
}

func promptAnswers(o *initOptions, stdin io.Reader, stdout io.Writer) error {
	p := prompter{in: bufio.NewReader(stdin), out: stdout}
	a := &o.Answers
	var err error
	if a.Name == "" {
		if a.Name, err = p.askValid("Game name: ", scaffold.ValidateName); err != nil {
			return err
		}
	}
	if a.GroupID == "" && a.UserID == "" {
		if a.GroupID, err = p.askValid("Roblox group ID that owns the game (blank if a user owns it): ", func(s string) error { return scaffold.ValidateID("group ID", s) }); err != nil {
			return err
		}
		if a.GroupID == "" {
			if a.UserID, err = p.askValid("Roblox user ID that owns the game (blank to skip): ", func(s string) error { return scaffold.ValidateID("user ID", s) }); err != nil {
				return err
			}
		}
	}
	if a.PlaceID == "" {
		if a.PlaceID, err = p.askValid("Place ID (blank to skip): ", func(s string) error { return scaffold.ValidateID("place ID", s) }); err != nil {
			return err
		}
	}
	if a.UniverseID == "" {
		if a.UniverseID, err = p.askValid("Universe ID (blank to skip): ", func(s string) error { return scaffold.ValidateID("universe ID", s) }); err != nil {
			return err
		}
	}
	return nil
}

// toolPath is PATH with ~/.rokit/bin in front, so a Rokit installed in this
// same terminal session (before the shell profile reloads) still works.
func toolPath() string {
	path := os.Getenv("PATH")
	if home, err := os.UserHomeDir(); err == nil {
		path = filepath.Join(home, ".rokit", "bin") + string(os.PathListSeparator) + path
	}
	return path
}

// toolEnv is the environment for the tools init runs.
func toolEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+toolPath())
}

func lookTool(name string) (string, bool) {
	e := doctor.DefaultEnv(".")
	e.Path = toolPath()
	return e.LookPath(name)
}

func runIn(dir string, stdout, stderr io.Writer, name string, args ...string) error {
	p, ok := lookTool(name)
	if !ok {
		return fmt.Errorf("%s not found on PATH", name)
	}
	cmd := exec.Command(p, args...)
	cmd.Dir = dir
	cmd.Env = toolEnv()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

func gitOut(dir string, args ...string) (string, error) {
	p, ok := lookTool("git")
	if !ok {
		return "", errors.New("git not found on PATH")
	}
	cmd := exec.Command(p, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func runInit(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, err := parseInitArgs(args)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, usage)
		return ExitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "cckit init: %s\n", err)
		return ExitInvalid
	}
	if err := checkDir(o.Dir, o.Force); err != nil {
		fmt.Fprintf(stderr, "cckit init: %s\n", err)
		return ExitInvalid
	}

	// Tools first, so a missing tool stops init before it writes anything.
	if _, ok := lookTool("git"); !ok {
		fmt.Fprintln(stderr, "cckit init: git is not installed. Install git, then run cckit init again.")
		return ExitTool
	}
	if !o.NoInstall {
		if _, ok := lookTool("rokit"); !ok {
			fmt.Fprintf(stderr, "cckit init: rokit is not installed. Install it with:\n  %s\nthen open a new terminal and run cckit init again (or pass --no-install).\n", doctor.RokitInstall(runtime.GOOS))
			return ExitTool
		}
	}

	if !o.Yes {
		if err := promptAnswers(&o, stdin, stdout); err != nil {
			fmt.Fprintf(stderr, "cckit init: %s\n", err)
			return ExitInvalid
		}
	}
	if err := o.Answers.Validate(); err != nil {
		fmt.Fprintf(stderr, "cckit init: %s\n", err)
		return ExitInvalid
	}

	files, err := scaffold.Render(o.Answers, version.Version)
	if err != nil {
		fmt.Fprintf(stderr, "cckit init: %s\n", err)
		return ExitInvalid
	}
	if clashes := scaffold.Clashes(o.Dir, files); len(clashes) > 0 {
		fmt.Fprintln(stderr, "cckit init: these files already exist and are never overwritten:")
		for _, c := range clashes {
			fmt.Fprintf(stderr, "  %s\n", c)
		}
		return ExitInvalid
	}
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		fmt.Fprintf(stderr, "cckit init: %s\n", err)
		return ExitInvalid
	}
	if err := scaffold.Write(o.Dir, o.Answers, version.Version, files); err != nil {
		fmt.Fprintf(stderr, "cckit init: %s\n", err)
		return ExitInvalid
	}
	fmt.Fprintf(stdout, "Wrote %d files to %s\n", len(files)+1, o.Dir)

	if err := initialCommit(o.Dir, o.Answers.Name, scaffold.Paths(files)); err != nil {
		fmt.Fprintf(stderr, "cckit init: git failed: %s\n", err)
		return ExitTool
	}
	fmt.Fprintln(stdout, "Committed the scaffold on main and enabled the git hooks (core.hooksPath = .githooks).")

	if !o.NoInstall {
		fmt.Fprintln(stdout, "\n==> rokit install")
		if err := runIn(o.Dir, stdout, stderr, "rokit", "install", "--no-trust-check"); err != nil {
			fmt.Fprintf(stderr, "cckit init: rokit install failed (%s). Fix it, then run: rokit install && scripts/check.sh\n", err)
			return ExitTool
		}
		fmt.Fprintln(stdout, "\n==> scripts/check.sh")
		if err := runIn(o.Dir, stdout, stderr, "bash", "scripts/check.sh"); err != nil {
			fmt.Fprintf(stderr, "cckit init: scripts/check.sh failed (%s). Read the output above, fix it, and run scripts/check.sh again.\n", err)
			return ExitTool
		}
	}

	printNextSteps(stdout, o)
	return ExitOK
}

// initialCommit commits the scaffold on main, then enables the hooks. The
// order matters: the pre-commit hook refuses commits on main.
func initialCommit(dir, name string, paths []string) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if out, err := gitOut(dir, "init", "-q"); err != nil {
			return fmt.Errorf("git init: %s", out)
		}
	}
	if _, err := gitOut(dir, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		// No commits yet: make sure the first one lands on main.
		if out, err := gitOut(dir, "symbolic-ref", "HEAD", "refs/heads/main"); err != nil {
			return fmt.Errorf("git symbolic-ref: %s", out)
		}
	}
	if out, err := gitOut(dir, append([]string{"add", "--"}, paths...)...); err != nil {
		return fmt.Errorf("git add: %s", out)
	}
	msg := fmt.Sprintf("Scaffold %s with cckit v%s", name, version.Version)
	if out, err := gitOut(dir, "commit", "-q", "-m", msg); err != nil {
		return fmt.Errorf("git commit: %s\n(If git asks who you are, set user.name and user.email, then commit the files and run: git config core.hooksPath .githooks)", out)
	}
	if out, err := gitOut(dir, "config", "core.hooksPath", ".githooks"); err != nil {
		return fmt.Errorf("git config core.hooksPath: %s", out)
	}
	return nil
}

func printNextSteps(w io.Writer, o initOptions) {
	fmt.Fprintln(w, "\nDone. Next steps only you can do:")
	if o.Dir != "." {
		fmt.Fprintf(w, "\n  0. Go to the project: cd %s\n", o.Dir)
	}
	fmt.Fprint(w, `
  1. Install the Rojo Studio plugin that matches the CLI: rojo plugin install
     and remove any Rojo plugin installed from the Creator Store.
  2. Start syncing: rojo serve
     then in Studio open the Rojo panel and click Connect.
  3. In Studio, enable Assistant > Manage MCP Servers > "Enable Studio as MCP server",
     connect your agent (e.g. Claude Code) and allow the permissions it needs.
  4. Create the GitHub repo and push the first commit:
       gh repo create <owner>/<repo> --private --source . --push
     Then work on branches: git switch -c <name>
`)
	if o.NoInstall {
		fmt.Fprintln(w, "\nTools were not installed (--no-install). Run: rokit install && scripts/check.sh")
	}
	fmt.Fprintln(w, "\nRun `cckit doctor` any time to check this machine and the project.")
}
