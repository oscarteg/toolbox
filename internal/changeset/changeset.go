// Package changeset renders Changesets-compatible markdown files from a set of
// conventional commits, using qui's grouped changelog layout for the body.
package changeset

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/oscarteg/toolbox/internal/conventional"
)

// DirName is the directory Changesets stores its markdown files in.
const DirName = ".changeset"

// Config is the subset of .changeset/config.json this tool reads.
type Config struct {
	// BaseBranch is the trunk that releases cut from. Defaults to "main" when
	// absent.
	BaseBranch string `json:"baseBranch"`
}

// Dir returns the absolute .changeset directory for repoRoot and whether it
// exists. The tool only writes a changeset when this returns true.
func Dir(repoRoot string) (string, bool) {
	dir := filepath.Join(repoRoot, DirName)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return dir, false
	}
	return dir, true
}

// LoadConfig reads .changeset/config.json from repoRoot. A missing or malformed
// config yields a Config with BaseBranch defaulted to "main".
func LoadConfig(repoRoot string) Config {
	cfg := Config{BaseBranch: "main"}
	data, err := os.ReadFile(filepath.Join(repoRoot, DirName, "config.json"))
	if err != nil {
		return cfg
	}
	var parsed Config
	if err := json.Unmarshal(data, &parsed); err == nil && parsed.BaseBranch != "" {
		cfg.BaseBranch = parsed.BaseBranch
	}
	return cfg
}

// Package is a workspace package that can receive a changeset.
type Package struct {
	// Name is the "name" field from package.json.
	Name string
	// RelPath is the package directory relative to the repo root, for display.
	RelPath string
	// Touched is true when a changed file falls inside RelPath, marking the
	// package as a likely target for the changeset.
	Touched bool
}

// packageJSON is the minimal shape read from each package.json.
type packageJSON struct {
	Name    string `json:"name"`
	Private bool   `json:"private"`
}

// DiscoverPackages walks repoRoot for package.json files and returns the named
// packages, sorted by name. node_modules and hidden directories are skipped.
// The repo-root package.json is included when it has a name.
func DiscoverPackages(repoRoot string) ([]Package, error) {
	var pkgs []Package
	err := filepath.WalkDir(repoRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if shouldSkipDir(path, repoRoot, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "package.json" {
			return nil
		}
		pkg, ok := readPackage(path, repoRoot)
		if ok {
			pkgs = append(pkgs, pkg)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover packages: %w", err)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Name < pkgs[j].Name })
	return pkgs, nil
}

// RankByChangedFiles marks packages whose directory contains any changed file
// as Touched, then returns them ordered touched-first (each subgroup keeps its
// alphabetical order). The repo-root package (RelPath ".") is never marked
// touched, since almost every change lives under it.
func RankByChangedFiles(pkgs []Package, changed []string) []Package {
	for i := range pkgs {
		pkgs[i].Touched = pkgs[i].RelPath != "." && containsUnder(changed, pkgs[i].RelPath)
	}
	ranked := make([]Package, len(pkgs))
	copy(ranked, pkgs)
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].Touched && !ranked[j].Touched
	})
	return ranked
}

func containsUnder(changed []string, dir string) bool {
	prefix := filepath.ToSlash(dir) + "/"
	for _, f := range changed {
		if strings.HasPrefix(filepath.ToSlash(f), prefix) {
			return true
		}
	}
	return false
}

func shouldSkipDir(path, repoRoot, name string) bool {
	if path == repoRoot {
		return false
	}
	if name == "node_modules" {
		return true
	}
	// Skip dotdirs (.git, .changeset, .turbo, ...) but never the root itself.
	return strings.HasPrefix(name, ".")
}

func readPackage(path, repoRoot string) (Package, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Package{}, false
	}
	var pj packageJSON
	if err := json.Unmarshal(data, &pj); err != nil || pj.Name == "" {
		return Package{}, false
	}
	rel, err := filepath.Rel(repoRoot, filepath.Dir(path))
	if err != nil {
		rel = filepath.Dir(path)
	}
	return Package{Name: pj.Name, RelPath: rel}, true
}

// Render builds the changeset markdown for the selected packages: a YAML
// frontmatter block mapping each package to bump, followed by the qui-grouped
// body. It returns an error when no commit warrants a release.
func Render(packages []string, commits []conventional.Commit) (string, error) {
	bump := conventional.HighestBump(commits)
	if bump == conventional.BumpNone {
		return "", fmt.Errorf("no release-worthy commits found (need at least one feat/fix/chore-style commit)")
	}

	var b strings.Builder
	b.WriteString("---\n")
	for _, name := range packages {
		fmt.Fprintf(&b, "'%s': %s\n", name, bump)
	}
	b.WriteString("---\n\n")
	b.WriteString(renderBody(commits))
	return b.String(), nil
}

// renderBody produces qui's grouped changelog: New Features, then Bug Fixes,
// then Other Changes. Empty groups are omitted. Non-conventional or unknown
// commits are skipped, mirroring qui's regex-group filtering.
func renderBody(commits []conventional.Commit) string {
	groups := []conventional.Group{
		conventional.GroupFeatures,
		conventional.GroupFixes,
		conventional.GroupOther,
	}

	var b strings.Builder
	for _, group := range groups {
		lines := linesFor(group, commits)
		if len(lines) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "## %s\n\n", group.Title())
		for _, line := range lines {
			fmt.Fprintf(&b, "- %s\n", line)
		}
	}
	return b.String()
}

func linesFor(group conventional.Group, commits []conventional.Commit) []string {
	var lines []string
	for _, c := range commits {
		g, ok := c.Group()
		if ok && g == group {
			lines = append(lines, c.Line())
		}
	}
	return lines
}
