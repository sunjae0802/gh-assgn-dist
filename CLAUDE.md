# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

`assgn-dist` is GitHub CLI extension that is a minimal reproduction of GitHub Classroom CLI.

## Key Domain Concepts

### Files

- **Classroom file**: `classroom.yaml` by default (override with `--classroom`) — stores classroom name, GitHub org, roster filename, and the `assignments` list (names `distribute` has handed out, appended on first use; the file is rewritten, so comments are lost); one file per classroom
- **Roster file**: CSV located by header, not by position — a `github` column is required (matched case-insensitively, so `GitHub`/`Github`/`github`), `name` and `email` are optional, and column order is free. Blank rows are skipped silently; a row with a name or email but no username is skipped with a warning citing its line. `LoadRoster` returns those warnings for the caller to print

### Repo naming convention

Student repos follow: `github.com/ORG/CLASSROOM-ASSGN-USERNAME`

The classroom name is the prefix that keeps sections apart inside one flat org, so the same
assignment name can be reused across classes and terms without colliding.

Example: `github.com/witcomp1000/witcomp1000-fall26-a1-alice`

## CLI Subcommands

```bash
# Create a new classroom (verifies org exists and user has admin access)
assgn-dist create --name CLASSROOM --org ORG [--roster CSVFILE]

# Distribute an assignment (verifies template repo exists, creates student repos, adds students as outside collaborators with write role)
assgn-dist distribute --template REPO --classroom CLASSROOM.yaml ASSGN

# Clone or update student repos for an assignment (into ASSGN/CLASSROOM-ASSGN-USERNAME)
assgn-dist clone ASSGN

# Archive the student repos for an assignment (read-only; skips repos that are missing or already archived)
assgn-dist archive ASSGN

# Show commit count and latest commit (message, date) for each student's repo
assgn-dist status ASSGN
```

## GitHub API Usage

All GitHub operations go through `gh api`. Reference: https://cli.github.com/manual/gh_api

Key behaviors:
- `create`: read and validate the roster (must exist, must list a student), verify org exists + user has admin access via `gh api`, then write the classroom file and report the student count
- `distribute`: verify template repo exists, then create per-student repos and add each student as outside collaborator with `write` role; safe to re-run — skips repos that already exist, still (re-)adds the collaborator, except where their invite has expired, which is only reported (no re-invite). Prints one line per student with their name and status, plus a link to the repo's access settings for pending and expired invites
- `clone`: clone repos if missing, pull if they already exist
- `status`: read-only; one GraphQL query per student repo for the default branch's commit count (template commits included) and latest commit headline and date; prints a block per student (`Name (username)`, then an indented `N commits, DATE MESSAGE` line, then an empty line), `no repo` for missing repos
- `archive`: for each student in the roster, `PATCH` the repo with `archived=true`; skips repos that are missing or already archived, and prints one line per student with their name and status

## Notes

- `distribute`, `archive`, `clone`, and `status` label each student as `Name (username)` in their output, or just the username when the roster has no name (`studentLabel`)
- Withdrawn students remain in the roster file
- The `--classroom` flag is optional for `create`, `distribute`, `clone`, `archive`, and `status`; defaults to `classroom.yaml`. `create` writes it, the others read it
- `create` takes no positional argument; the classroom name comes from the required `--name` flag
- The `--roster` flag on `create` is optional and defaults to `roster.csv`; the resolved path is
  stored in the classroom file, which is what `distribute` and `clone` read. `create` reads the
  roster first, before any network call, so a bad path fails immediately
- The `--template` flag defaults to `ORG/ASSGN` (classroom org + assignment short name) if omitted.
  The template's owner must match the classroom org (case-insensitive) or `distribute` fails before
  any GitHub call
- The `--only` flag on `distribute` takes a comma-separated list of GitHub usernames and skips every
  other student; matching is case-insensitive, and omitting it distributes to the whole roster
- The `--dry-run` flag makes no changes: `distribute` prints the `gh api` commands it would run,
  `clone` prints the `gh repo clone` / `git pull` commands, `archive` prints the `PATCH` commands, and `create` verifies the org then
  prints what it would write. Read-only verification still runs in all three, so a dry run needs
  working `gh` auth
