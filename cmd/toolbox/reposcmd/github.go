package reposcmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

type repository struct {
	Name      string    `json:"full_name"`
	Archived  bool      `json:"archived"`
	Private   bool      `json:"private"`
	UpdatedAt time.Time `json:"updated_at"`
}

var repoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)

func listRepos(ctx context.Context) ([]repository, error) {
	out, err := execGH(ctx, "api", "--hostname", "github.com", "user/repos?affiliation=owner&per_page=100", "--paginate", "--slurp")
	if err != nil {
		return nil, fmt.Errorf("list repositories (install gh and run gh auth login if needed): %w", err)
	}
	var pages [][]repository
	if err := json.Unmarshal(out, &pages); err != nil {
		return nil, fmt.Errorf("decode repositories from gh: %w", err)
	}
	var repos []repository
	seen := make(map[string]bool)
	for _, page := range pages {
		for _, repo := range page {
			if !repoName.MatchString(repo.Name) {
				return nil, fmt.Errorf("invalid repository name from gh: %q", repo.Name)
			}
			if !seen[repo.Name] {
				seen[repo.Name] = true
				repos = append(repos, repo)
			}
		}
	}
	slices.SortFunc(repos, func(a, b repository) int {
		if order := b.UpdatedAt.Compare(a.UpdatedAt); order != 0 {
			return order
		}
		return strings.Compare(a.Name, b.Name)
	})
	return repos, nil
}

func execGH(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	// Keep stdin closed so unexpected gh prompts fail instead of hanging.
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("gh %s: %w", args[0], ctx.Err())
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("gh %s: %w: %s", args[0], err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("gh %s: %w", args[0], err)
	}
	return out, nil
}
