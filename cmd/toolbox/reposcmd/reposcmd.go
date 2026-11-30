// Package reposcmd implements interactive GitHub repository cleanup using gh.
package reposcmd

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"golang.org/x/term"
)

// Run selects repositories owned by the authenticated GitHub user and submits
// archive, unarchive, and delete operations only after confirmation.
func Run(args []string) error {
	flags := flag.NewFlagSet("repos", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: toolbox repos\n\nSelect your GitHub repositories to archive, unarchive, or delete using gh.\nNothing changes until you review the selection and submit.")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, config{
		input:       bufio.NewReader(os.Stdin),
		output:      os.Stdout,
		interactive: term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())),
	})
}

type config struct {
	input       *bufio.Reader
	output      io.Writer
	interactive bool
}

func run(ctx context.Context, cfg config) error {
	fmt.Fprintln(cfg.output, "Loading your GitHub repositories...")
	repos, err := listRepos(ctx)
	if err != nil {
		return err
	}
	if len(repos) == 0 {
		fmt.Fprintln(cfg.output, "No owned repositories found.")
		return nil
	}

	var active, archived []repository
	for _, repo := range repos {
		if repo.Archived {
			archived = append(archived, repo)
		} else {
			active = append(active, repo)
		}
	}
	archive, err := selectRepos(cfg, "Select repositories to archive", active)
	if err != nil {
		return err
	}
	unarchive, err := selectRepos(cfg, "Select repositories to unarchive", archived)
	if err != nil {
		return err
	}
	var remaining []repository
	for _, repo := range repos {
		if !slices.Contains(archive, repo.Name) && !slices.Contains(unarchive, repo.Name) {
			remaining = append(remaining, repo)
		}
	}
	remove, err := selectRepos(cfg, "Select repositories to DELETE permanently", remaining)
	if err != nil {
		return err
	}
	if len(archive)+len(unarchive)+len(remove) == 0 {
		fmt.Fprintln(cfg.output, "Nothing selected; no repositories changed.")
		return nil
	}

	fmt.Fprintln(cfg.output, "\nReview before submitting:")
	for _, name := range archive {
		fmt.Fprintln(cfg.output, "  ARCHIVE", name)
	}
	for _, name := range unarchive {
		fmt.Fprintln(cfg.output, "  UNARCHIVE", name)
	}
	for _, name := range remove {
		fmt.Fprintln(cfg.output, "  DELETE ", name)
	}
	if len(remove) > 0 {
		fmt.Fprintln(cfg.output, "Deletion is permanent. Deleting a private repository also deletes its forks, including private forks you cannot see.")
	}
	ok, err := confirm(cfg, fmt.Sprintf("Submit %d archive(s), %d unarchive(s), and %d deletion(s)?", len(archive), len(unarchive), len(remove)))
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintln(cfg.output, "Cancelled; no repositories changed.")
		return nil
	}

	for _, action := range []struct {
		verb  string
		names []string
	}{{"archive", archive}, {"unarchive", unarchive}, {"delete", remove}} {
		for _, name := range action.names {
			fmt.Fprintf(cfg.output, "%s %s...\n", action.verb, name)
			args := []string{"repo", action.verb, "https://github.com/" + name, "--yes"}
			if action.verb == "delete" {
				args = append(args, "--accept-cascading-deletion-of-private-forks")
			}
			if _, err := execGH(ctx, args...); err != nil {
				return fmt.Errorf("%s %s failed; stopped without attempting remaining actions (earlier successes are kept): %w", action.verb, name, err)
			}
			fmt.Fprintf(cfg.output, "Completed: %s %s\n", action.verb, name)
		}
	}
	return nil
}
