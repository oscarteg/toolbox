// Command toolbox is a personal multi-tool CLI. Subcommands live under it, e.g.
// `toolbox changeset` to generate a Changesets file from conventional commits.
package main

import (
	"fmt"
	"os"

	"github.com/oscarteg/toolbox/cmd/toolbox/changesetcmd"
	"github.com/oscarteg/toolbox/cmd/toolbox/reposcmd"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "changeset":
		if err := changesetcmd.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "toolbox changeset:", err)
			os.Exit(1)
		}
	case "repos":
		if err := reposcmd.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "toolbox repos:", err)
			os.Exit(1)
		}
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "toolbox: unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `toolbox - personal multi-tool

Usage:
  toolbox <command> [flags]

Commands:
  changeset   Generate a Changesets file from conventional commits on this branch
  repos       Select GitHub repositories to archive, unarchive, or delete

Run "toolbox <command> --help" for command flags.
`)
}
