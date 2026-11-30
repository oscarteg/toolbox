// Package changesetcmd implements the `toolbox changeset` subcommand: it reads
// the conventional commits on the current branch (versus the base branch),
// derives the semver bump and a qui-style grouped body, and writes a
// Changesets-compatible markdown file for the packages you select.
package changesetcmd

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"golang.org/x/term"

	"github.com/oscarteg/toolbox/internal/changeset"
	"github.com/oscarteg/toolbox/internal/conventional"
	"github.com/oscarteg/toolbox/internal/gitlog"
)

// Run executes the subcommand with args (everything after "changeset").
func Run(args []string) error {
	fs := flag.NewFlagSet("changeset", flag.ContinueOnError)
	repoDir := fs.String("dir", ".", "repository root to operate in")
	base := fs.String("base", "", "base branch to diff against (default: baseBranch from .changeset/config.json, else main)")
	all := fs.Bool("all", false, "include every discovered package without prompting")
	dryRun := fs.Bool("dry-run", false, "print the changeset to stdout instead of writing a file")
	yes := fs.Bool("yes", false, "skip the confirmation prompt when writing")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}

	return run(config{
		repoDir:     *repoDir,
		base:        *base,
		all:         *all,
		dryRun:      *dryRun,
		yes:         *yes,
		interactive: term.IsTerminal(int(os.Stdin.Fd())),
		stdin:       bufio.NewReader(os.Stdin),
		stdout:      os.Stdout,
		stderr:      os.Stderr,
	})
}

type config struct {
	repoDir string
	base    string
	all     bool
	dryRun  bool
	yes     bool
	// interactive is true when stdin is a real terminal, enabling the huh
	// multi-select instead of the numbered-prompt fallback.
	interactive bool
	// stdin must be one shared reader across prompts; a fresh bufio.Reader per
	// prompt would drop bytes the previous read buffered.
	stdin  *bufio.Reader
	stdout io.Writer
	stderr io.Writer
}

func run(cfg config) error {
	// Guard: only operate in a repo that actually uses Changesets.
	csDir, ok := changeset.Dir(cfg.repoDir)
	if !ok {
		return fmt.Errorf("no %s directory found in %s; this command only runs in a Changesets repo", changeset.DirName, cfg.repoDir)
	}

	base := cfg.base
	if base == "" {
		base = changeset.LoadConfig(cfg.repoDir).BaseBranch
	}

	repo := gitlog.Open(cfg.repoDir)
	branch, err := repo.CurrentBranch()
	if err != nil {
		return err
	}
	if branch == base {
		fmt.Fprintf(cfg.stderr, "warning: currently on base branch %q; using full history\n", base)
	}

	raw, err := repo.CommitsSince(base)
	if err != nil {
		return err
	}
	commits := parseAll(raw)
	if conventional.HighestBump(commits) == conventional.BumpNone {
		return fmt.Errorf("found %d commit(s) since %s but none are release-worthy (need feat/fix/etc.)", len(raw), base)
	}

	packages, err := changeset.DiscoverPackages(cfg.repoDir)
	if err != nil {
		return err
	}
	if len(packages) == 0 {
		return fmt.Errorf("no packages with a name in package.json found under %s", cfg.repoDir)
	}

	if changed, err := repo.ChangedFiles(base); err == nil {
		packages = changeset.RankByChangedFiles(packages, changed)
	}

	selected, err := selectPackages(cfg, packages)
	if err != nil {
		return err
	}
	if len(selected) == 0 {
		return fmt.Errorf("no packages selected")
	}

	content, err := changeset.Render(selected, commits)
	if err != nil {
		return err
	}

	if cfg.dryRun {
		fmt.Fprint(cfg.stdout, content)
		return nil
	}

	path := changeset.FileName(csDir)
	if !cfg.yes {
		fmt.Fprintln(cfg.stderr, "\n"+content)
		if !confirm(cfg, fmt.Sprintf("Write this changeset to %s?", relOrAbs(cfg.repoDir, path))) {
			fmt.Fprintln(cfg.stderr, "aborted")
			return nil
		}
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("write changeset: %w", err)
	}
	fmt.Fprintf(cfg.stdout, "created %s\n", relOrAbs(cfg.repoDir, path))
	return nil
}

func parseAll(raw []gitlog.RawCommit) []conventional.Commit {
	commits := make([]conventional.Commit, 0, len(raw))
	for _, r := range raw {
		commits = append(commits, conventional.Parse(r.Message))
	}
	return commits
}

// selectPackages returns the packages to include. With --all (or a single
// package) it returns everything. On an interactive terminal it shows a huh
// multi-select (SPACE to toggle, ENTER to confirm) with touched packages
// pre-checked; otherwise it falls back to a numbered prompt for pipes and CI.
func selectPackages(cfg config, packages []changeset.Package) ([]string, error) {
	if cfg.all || len(packages) == 1 {
		return names(packages), nil
	}
	if cfg.interactive {
		return selectPackagesTUI(packages)
	}
	return selectPackagesNumbered(cfg, packages)
}

func selectPackagesTUI(packages []changeset.Package) ([]string, error) {
	options := make([]huh.Option[string], len(packages))
	for i, p := range packages {
		label := p.Name
		if p.Touched {
			label += "  (changed)"
		}
		options[i] = huh.NewOption(label, p.Name).Selected(p.Touched)
	}

	var selected []string
	field := huh.NewMultiSelect[string]().
		Title("Select packages for this changeset").
		Description("SPACE to toggle, CTRL+A to select all/none, ENTER to confirm").
		Options(options...).
		Value(&selected)

	// Not field.Run(): that hides the keymap help, which advertises ctrl+a.
	err := huh.NewForm(huh.NewGroup(field)).Run()
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return nil, fmt.Errorf("aborted")
		}
		return nil, err
	}
	return selected, nil
}

func selectPackagesNumbered(cfg config, packages []changeset.Package) ([]string, error) {
	fmt.Fprintln(cfg.stderr, "Select packages for this changeset:")
	for i, p := range packages {
		marker := " "
		if p.Touched {
			marker = "*"
		}
		fmt.Fprintf(cfg.stderr, " %s [%d] %s  (%s)\n", marker, i+1, p.Name, p.RelPath)
	}
	fmt.Fprint(cfg.stderr, "Enter numbers (comma/space separated), or 'a' for all: ")

	line, err := readLine(cfg.stdin)
	if err != nil {
		return nil, err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, fmt.Errorf("no selection entered")
	}
	if line == "a" || line == "all" {
		return names(packages), nil
	}
	return parseSelection(line, packages)
}

func parseSelection(line string, packages []changeset.Package) ([]string, error) {
	fields := strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' })
	seen := make(map[int]bool)
	var selected []string
	for _, f := range fields {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil || n < 1 || n > len(packages) {
			return nil, fmt.Errorf("invalid selection %q", f)
		}
		if !seen[n] {
			seen[n] = true
			selected = append(selected, packages[n-1].Name)
		}
	}
	return selected, nil
}

func confirm(cfg config, prompt string) bool {
	if cfg.interactive {
		var ok bool
		if err := huh.NewConfirm().Title(prompt).Value(&ok).Run(); err != nil {
			return false
		}
		return ok
	}

	fmt.Fprintf(cfg.stderr, "%s [y/N] ", prompt)
	line, err := readLine(cfg.stdin)
	if err != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	default:
		return false
	}
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return line, nil
}

func names(packages []changeset.Package) []string {
	out := make([]string, len(packages))
	for i, p := range packages {
		out[i] = p.Name
	}
	return out
}

func relOrAbs(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}
