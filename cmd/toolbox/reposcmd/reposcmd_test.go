package reposcmd

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const repoPages = `[
	[{"full_name":"alice/keep"},{"full_name":"alice/archive","private":true}],
	[{"full_name":"alice/old","archived":true},{"full_name":"alice/delete"}]
]`

// This executable stands in for the external gh protocol, so tests exercise
// process execution, JSON decoding, prompts, and the submission boundary.
const fakeGH = `#!/bin/sh
case "$*" in
  "api --hostname github.com user/repos?affiliation=owner&per_page=100 --paginate --slurp")
    if [ "$TEST_GH_FAIL" = list ]; then
      printf '%s\n' 'authentication required' >&2
      exit 1
    fi
    printf '%s\n' "$TEST_GH_REPOS"
    ;;
  "repo archive https://github.com/"*|"repo unarchive https://github.com/"*|"repo delete https://github.com/"*)
    if [ "$4" != --yes ] ||
       { [ "$2" != delete ] && [ "$#" != 4 ]; } ||
       { [ "$2" = delete ] && { [ "$#" != 5 ] || [ "$5" != --accept-cascading-deletion-of-private-forks ]; }; }; then
      printf '%s\n' 'invalid gh arguments' >&2
      exit 2
    fi
    printf '%s %s\n' "$2" "$3" >> "$TEST_GH_LOG"
    if [ "$3" = "$TEST_GH_FAIL" ]; then
      printf '%s\n' 'permission denied: delete_repo scope required' >&2
      exit 1
    fi
    ;;
  *)
    printf 'unexpected gh command: %s\n' "$*" >&2
    exit 2
    ;;
esac
`

func installFakeGH(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(fakeGH), 0o700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "actions")
	if err := os.WriteFile(log, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_GH_REPOS", repoPages)
	t.Setenv("TEST_GH_LOG", log)
	t.Setenv("TEST_GH_FAIL", "")
	return log
}

func TestRunSubmitsOnlyConfirmedSelections(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		actions string
		wantErr string
	}{
		{
			name:    "mixed actions across pages with duplicate selection",
			input:   "1,1\n\n1 3\nY\n",
			actions: "archive https://github.com/alice/archive\ndelete https://github.com/alice/delete\ndelete https://github.com/alice/old\n",
		},
		{
			name:    "delete only including already archived repo",
			input:   "\n\n4\nyes\n",
			actions: "delete https://github.com/alice/old\n",
		},
		{
			name:    "private repository deletion acknowledges fork cascade",
			input:   "\n\n1\ny\n",
			actions: "delete https://github.com/alice/archive\n",
		},
		{
			name:    "archive only",
			input:   "2\n\n\ny\n",
			actions: "archive https://github.com/alice/delete\n",
		},
		{
			name:    "unarchive only",
			input:   "\n1\n\ny\n",
			actions: "unarchive https://github.com/alice/old\n",
		},
		{
			name:    "all three actions exclude earlier selections",
			input:   "1\n1\n1\ny\n",
			actions: "archive https://github.com/alice/archive\nunarchive https://github.com/alice/old\ndelete https://github.com/alice/delete\n",
		},
		{name: "cancel at review", input: "1\n1\n1\nn\n"},
		{name: "default is cancel", input: "1\n1\n1\n\n"},
		{name: "EOF at review cancels", input: "1\n1\n1\n"},
		{name: "unterminated yes cancels", input: "1\n1\n1\nyes"},
		{name: "no selections", input: "\n\n\n"},
		{name: "invalid archive number", input: "4\n", wantErr: "invalid selection"},
		{name: "invalid unarchive number", input: "1\n2\n", wantErr: "invalid selection"},
		{name: "invalid delete number prevents earlier actions", input: "1\n1\n3\n", wantErr: "invalid selection"},
		{name: "invalid text", input: "all\n", wantErr: "invalid selection"},
		{name: "EOF at archive", wantErr: "read selection"},
		{name: "EOF at unarchive prevents archive", input: "1\n", wantErr: "read selection"},
		{name: "EOF at delete prevents earlier actions", input: "1\n1\n", wantErr: "read selection"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := installFakeGH(t)
			var out bytes.Buffer
			err := run(context.Background(), config{input: bufio.NewReader(strings.NewReader(tt.input)), output: &out})
			if tt.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			got, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.actions {
				t.Fatalf("gh mutations = %q, want %q; output:\n%s", got, tt.actions, &out)
			}
			if tt.actions != "" && !strings.Contains(out.String(), "Review before submitting:") {
				t.Fatal("mutations ran without showing a review")
			}
			if strings.Contains(tt.actions, "unarchive ") && !strings.Contains(out.String(), "UNARCHIVE alice/old") {
				t.Fatal("unarchive ran without showing it in the review")
			}
			if strings.Contains(tt.actions, "delete ") && !strings.Contains(out.String(), "including private forks you cannot see") {
				t.Fatal("deletion ran without disclosing private fork deletion")
			}
		})
	}
}

func TestRunHandlesRepositoryListBeforeMutations(t *testing.T) {
	tests := []struct {
		name    string
		repos   string
		input   string
		wantErr string
		actions string
	}{
		{name: "empty", repos: "[]"},
		{name: "malformed JSON", repos: "{", wantErr: "decode repositories"},
		{name: "missing full name", repos: `[[{}]]`, wantErr: "invalid repository name"},
		{name: "flag as name", repos: `[[{"full_name":"--help"}]]`, wantErr: "invalid repository name"},
		{
			name:  "only archived repositories skips archive picker",
			repos: `[[{"full_name":"alice/old","archived":true}]]`, input: "\n1\ny\n",
			actions: "delete https://github.com/alice/old\n",
		},
		{
			name:  "all selected for unarchive skips delete picker",
			repos: `[[{"full_name":"alice/old","archived":true}]]`, input: "1\ny\n",
			actions: "unarchive https://github.com/alice/old\n",
		},
		{
			name:  "all selected for archive skips delete picker",
			repos: `[[{"full_name":"alice/one"}],[{"full_name":"alice/one"}]]`, input: "1\ny\n",
			actions: "archive https://github.com/alice/one\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := installFakeGH(t)
			t.Setenv("TEST_GH_REPOS", tt.repos)
			var out bytes.Buffer
			err := run(context.Background(), config{input: bufio.NewReader(strings.NewReader(tt.input)), output: &out})
			if tt.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			got, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.actions {
				t.Fatalf("gh mutations = %q, want %q", got, tt.actions)
			}
		})
	}
}

func TestRunStopsOnGHFailureAndPreservesProgress(t *testing.T) {
	log := installFakeGH(t)
	t.Setenv("TEST_GH_FAIL", "https://github.com/alice/delete")
	var out bytes.Buffer
	err := run(context.Background(), config{
		input: bufio.NewReader(strings.NewReader("1\n\n1 3\ny\n")), output: &out,
	})
	if err == nil || !strings.Contains(err.Error(), "delete_repo") {
		t.Fatalf("expected gh permission error, got %v", err)
	}
	got, readErr := os.ReadFile(log)
	if readErr != nil {
		t.Fatal(readErr)
	}
	want := "archive https://github.com/alice/archive\ndelete https://github.com/alice/delete\n"
	if string(got) != want {
		t.Fatalf("gh mutations = %q, want %q", got, want)
	}
	if !strings.Contains(out.String(), "Completed: archive alice/archive") ||
		strings.Contains(out.String(), "Completed: delete") {
		t.Fatalf("incorrect progress:\n%s", &out)
	}
}

func TestRunReportsAuthenticationFailureWithoutPrompting(t *testing.T) {
	installFakeGH(t)
	t.Setenv("TEST_GH_FAIL", "list")
	var out bytes.Buffer
	err := run(context.Background(), config{input: bufio.NewReader(strings.NewReader("")), output: &out})
	if err == nil || !strings.Contains(err.Error(), "authentication required") {
		t.Fatalf("expected authentication error, got %v", err)
	}
	if strings.Contains(out.String(), "Select repositories") {
		t.Fatalf("prompted after listing failed:\n%s", &out)
	}
}

func TestRunOrdersAllPickersByUpdatedDate(t *testing.T) {
	installFakeGH(t)
	t.Setenv("TEST_GH_REPOS", `[
		[{"full_name":"alice/a-old","updated_at":"2026-01-01T00:00:00Z"},
		 {"full_name":"alice/tie-b","updated_at":"2026-06-01T00:00:00Z","archived":true},
		 {"full_name":"alice/archived-old","updated_at":"2025-01-01T00:00:00Z","archived":true}],
		[{"full_name":"alice/z-new","updated_at":"2026-11-01T00:00:00Z"},
		 {"full_name":"alice/tie-a","updated_at":"2026-06-01T00:00:00Z"}]
	]`)
	var out bytes.Buffer
	err := run(context.Background(), config{
		input: bufio.NewReader(strings.NewReader("\n\n\n")), output: &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"  [1] alice/z-new\n  [2] alice/tie-a\n  [3] alice/a-old\n",
		"  [1] alice/tie-b (archived)\n  [2] alice/archived-old (archived)\n",
		"  [1] alice/z-new\n  [2] alice/tie-a\n  [3] alice/tie-b (archived)\n  [4] alice/a-old\n  [5] alice/archived-old (archived)\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing newest-first picker order %q in:\n%s", want, &out)
		}
	}
}
