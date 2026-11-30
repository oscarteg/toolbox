package gitlog

import (
	"strings"
	"testing"
)

func TestCommitsSinceParsesRecords(t *testing.T) {
	fake := func(dir string, args ...string) (string, error) {
		if args[0] == "rev-parse" {
			return "abc", nil // BranchExists -> true
		}
		// Two commits, oldest first, with the field/record separators.
		return strings.Join([]string{
			"h1" + fieldSep + "feat: first\n\nbody",
			"h2" + fieldSep + "fix: second",
		}, recordSep) + recordSep, nil
	}
	repo := Open(".").WithRunner(fake)

	commits, err := repo.CommitsSince("main")
	if err != nil {
		t.Fatalf("CommitsSince error: %v", err)
	}
	if len(commits) != 2 {
		t.Fatalf("got %d commits, want 2", len(commits))
	}
	if commits[0].Hash != "h1" || !strings.HasPrefix(commits[0].Message, "feat: first") {
		t.Errorf("commit[0] = %+v", commits[0])
	}
	if commits[1].Hash != "h2" || commits[1].Message != "fix: second" {
		t.Errorf("commit[1] = %+v", commits[1])
	}
}

func TestCommitsSinceFallsBackWhenBaseMissing(t *testing.T) {
	var loggedRange string
	fake := func(dir string, args ...string) (string, error) {
		if args[0] == "rev-parse" {
			return "", errNotFound{} // BranchExists -> false
		}
		if args[0] == "log" {
			loggedRange = args[len(args)-1]
		}
		return "", nil
	}
	repo := Open(".").WithRunner(fake)

	if _, err := repo.CommitsSince("nonexistent"); err != nil {
		t.Fatalf("CommitsSince error: %v", err)
	}
	if loggedRange != "HEAD" {
		t.Errorf("range = %q, want HEAD (fallback)", loggedRange)
	}
}

type errNotFound struct{}

func (errNotFound) Error() string { return "not found" }
