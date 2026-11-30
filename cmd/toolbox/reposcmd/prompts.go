package reposcmd

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
)

func selectRepos(cfg config, title string, repos []repository) ([]string, error) {
	if len(repos) == 0 {
		return nil, nil
	}
	options := make([]huh.Option[string], len(repos))
	for i, repo := range repos {
		label := repo.Name
		if repo.Private {
			label += " (private)"
		}
		if repo.Archived {
			label += " (archived)"
		}
		options[i] = huh.NewOption(label, repo.Name)
	}
	if cfg.interactive {
		var selected []string
		err := huh.NewForm(huh.NewGroup(huh.NewMultiSelect[string]().
			Title(title).
			Description("SPACE toggle, / filter, CTRL+A all/none, ENTER next; empty skips.").
			Options(options...).
			Height(12).
			Value(&selected))).
			WithInput(os.Stdin).WithOutput(cfg.output).Run()
		return selected, err
	}

	fmt.Fprintln(cfg.output, title+":")
	for i, option := range options {
		fmt.Fprintf(cfg.output, "  [%d] %s\n", i+1, option.Key)
	}
	fmt.Fprint(cfg.output, "Numbers separated by commas/spaces (blank skips): ")
	line, err := cfg.input.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("read selection: %w", err)
	}
	var selected []string
	seen := make(map[int]bool)
	for _, field := range strings.FieldsFunc(line, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}) {
		n, err := strconv.Atoi(field)
		if err != nil || n < 1 || n > len(repos) {
			return nil, fmt.Errorf("invalid selection %q", field)
		}
		if !seen[n] {
			seen[n] = true
			selected = append(selected, repos[n-1].Name)
		}
	}
	return selected, nil
}

func confirm(cfg config, title string) (bool, error) {
	if cfg.interactive {
		var submit bool
		err := huh.NewForm(huh.NewGroup(huh.NewConfirm().
			Title(title).Affirmative("Submit").Negative("Cancel").Value(&submit))).
			WithInput(os.Stdin).WithOutput(cfg.output).Run()
		return submit, err
	}
	fmt.Fprint(cfg.output, title+" [y/N] ")
	line, err := cfg.input.ReadString('\n')
	if err != nil {
		if err == io.EOF {
			return false, nil
		}
		return false, fmt.Errorf("read confirmation: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}
