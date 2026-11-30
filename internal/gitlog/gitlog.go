// Package gitlog reads commit messages from the local git repository by
// shelling out to the git binary. It resolves the commit range for a
// trunk-based workflow: everything on the current branch that is not yet on the
// base branch.
package gitlog

import (
	"fmt"
	"os/exec"
	"strings"
)

// recordSep and fieldSep are ASCII control characters unlikely to appear in a
// commit message, used to split git log output unambiguously.
const (
	recordSep = "\x1e"
	fieldSep  = "\x1f"
)

// Runner executes a git command in dir and returns trimmed stdout. It is a
// field so tests can substitute a fake without touching a real repository.
type Runner func(dir string, args ...string) (string, error)

// Repo reads commits from a git working directory.
type Repo struct {
	dir string
	run Runner
}

// Open returns a Repo rooted at dir using the real git binary.
func Open(dir string) *Repo {
	return &Repo{dir: dir, run: execGit}
}

// WithRunner returns a copy of the Repo using a custom [Runner]. Intended for
// tests.
func (r *Repo) WithRunner(run Runner) *Repo {
	return &Repo{dir: r.dir, run: run}
}

// RawCommit is an unparsed commit: its full message plus short hash.
type RawCommit struct {
	Hash    string
	Message string
}

// CurrentBranch returns the checked-out branch name.
func (r *Repo) CurrentBranch() (string, error) {
	out, err := r.run(r.dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("resolve current branch: %w", err)
	}
	return out, nil
}

// BranchExists reports whether ref resolves to a commit.
func (r *Repo) BranchExists(ref string) bool {
	_, err := r.run(r.dir, "rev-parse", "--verify", "--quiet", ref)
	return err == nil
}

// CommitsSince returns the commits reachable from HEAD but not from base, oldest
// first. When base is empty or does not exist, it returns the entire history of
// the current branch (oldest first), which is the correct fallback for a fresh
// trunk with no separate base ref.
func (r *Repo) CommitsSince(base string) ([]RawCommit, error) {
	format := "%h" + fieldSep + "%B" + recordSep

	var rangeArg string
	switch {
	case base == "":
		rangeArg = "HEAD"
	case r.BranchExists(base):
		rangeArg = base + "..HEAD"
	default:
		// Base ref not found locally; fall back to full history rather than
		// erroring, so the tool still works before a base branch exists.
		rangeArg = "HEAD"
	}

	out, err := r.run(r.dir, "log", "--reverse", "--no-merges", "--pretty=format:"+format, rangeArg)
	if err != nil {
		return nil, fmt.Errorf("read git log for %q: %w", rangeArg, err)
	}
	return parseLog(out), nil
}

// ChangedFiles returns the repo-relative paths changed between base and HEAD,
// used to rank packages by likelihood of being affected. When base is empty or
// missing it diffs the working tree against HEAD instead.
func (r *Repo) ChangedFiles(base string) ([]string, error) {
	rangeArg := "HEAD"
	if base != "" && r.BranchExists(base) {
		rangeArg = base + "..HEAD"
	}
	out, err := r.run(r.dir, "diff", "--name-only", rangeArg)
	if err != nil {
		return nil, fmt.Errorf("read changed files for %q: %w", rangeArg, err)
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\n"), nil
}

// LatestTag returns the most recent tag reachable from HEAD, or ("", false)
// when the repository has no tags.
func (r *Repo) LatestTag() (string, bool) {
	out, err := r.run(r.dir, "describe", "--tags", "--abbrev=0")
	if err != nil || out == "" {
		return "", false
	}
	return out, true
}

func parseLog(out string) []RawCommit {
	var commits []RawCommit
	for _, record := range strings.Split(out, recordSep) {
		record = strings.Trim(record, "\n")
		if record == "" {
			continue
		}
		hash, message, found := strings.Cut(record, fieldSep)
		if !found {
			continue
		}
		commits = append(commits, RawCommit{
			Hash:    strings.TrimSpace(hash),
			Message: strings.Trim(message, "\n"),
		})
	}
	return commits
}

func execGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\n"), nil
}
