# toolbox

A personal multi-tool CLI. A single `toolbox` binary on your `PATH` with
subcommands for repetitive dev chores.

## Install

```sh
make install   # builds to ~/bin/toolbox (override with INSTALL_DIR=...)
```

## `toolbox changeset`

Generates a [Changesets](https://github.com/changesets/changesets)-compatible
markdown file from the **conventional commits on your current branch**, so your
`feat:` / `fix:` prefixes drive the version bump and release notes instead of
being hand-written.

It:

1. Refuses to run unless a `.changeset/` directory exists (only acts where
   Changesets is set up).
2. Reads commits on the current branch that aren't on the base branch
   (`baseBranch` from `.changeset/config.json`, else `main`) — trunk-based, no
   tags required.
3. Computes the highest semver bump across those commits
   (`feat` → minor, `fix`/`chore`/… → patch, `!` or `BREAKING CHANGE` → major).
4. Lets you pick which workspace packages the changeset applies to. Packages
   whose files changed in that range sort to the top, are marked `(changed)`,
   and start pre-selected — so you usually just confirm. On a terminal this is
   an interactive checkbox list (SPACE to toggle, CTRL+A to select all or clear
   the selection, ENTER to confirm); piped or in CI it falls back to a numbered
   prompt where `a` selects everything.
5. Writes `.changeset/<random-name>.md` with the bump in the frontmatter and a
   grouped body in [qui](https://github.com/autobrr/qui)'s changelog style
   (New Features / Bug Fixes / Other Changes).

### Usage

```sh
toolbox changeset                 # interactive: pick packages, confirm, write
toolbox changeset --all           # apply to every discovered package
toolbox changeset --dry-run       # print to stdout, write nothing
toolbox changeset --base develop  # override the base branch
toolbox changeset --dir /path/to/repo
```

Flags:

| Flag        | Description                                                        |
| ----------- | ------------------------------------------------------------------ |
| `--dir`     | Repository root to operate in (default `.`)                        |
| `--base`    | Base branch to diff against (default: config `baseBranch`, else `main`) |
| `--all`     | Include every discovered package without prompting                 |
| `--dry-run` | Print the changeset instead of writing a file                      |
| `--yes`     | Skip the write confirmation                                        |

### Example output

```md
---
'@entertainment/react-components': minor
---

## New Features

- api: add login endpoint

## Bug Fixes

- correct rounding error
```

## `toolbox repos`

Interactively archive, unarchive, or delete repositories owned by your authenticated
GitHub.com account through the `gh` CLI.

```sh
gh auth login
gh auth refresh -s delete_repo  # required for deletions with an OAuth token
toolbox repos
```

Use a current `gh` version supporting
`--accept-cascading-deletion-of-private-forks` for deletions.

1. Select repositories to archive.
2. Select archived repositories to unarchive.
3. Select repositories to delete from the remaining list.
4. Review the selected actions and choose **Submit**. **Cancel** is the default.

SPACE toggles a checkbox, `/` filters, CTRL+A selects or clears all, and ENTER
continues. Nothing starts selected; leave a list empty to skip that action.
Lists are sorted by updated date, newest first. Archived repositories can be
unarchived or deleted. Repositories selected for archiving or unarchiving are
excluded from the delete list. Outside a terminal, enter repository numbers
separated by commas or spaces.

Deletion is permanent. Deleting a private repository also deletes its forks,
including private forks you cannot see; the review warns about this before
submission. Operations stop on the first error, and earlier successes remain.

## Development

```sh
make test    # go test -race
make lint    # go vet
make build   # -> ./bin/toolbox
```
