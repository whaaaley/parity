<h1 align="center">parity</h1>

<p align="center">
  <a href="https://github.com/whaaaley/parity/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/parity/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/parity"><img src="https://pkg.go.dev/badge/github.com/whaaaley/parity.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/MIT-blue" alt="License: MIT"></a>
</p>

**See where a project has drifted from the one it was built from.**

Parity is a command-line tool that compares a project with the template or application it was built from.

A template here is any folder of files a project started from or follows, such as a starter app that new products are copied from, or a sibling tool whose CI the project shares.

Over time the project and its template drift apart: one side fixes a bug, renames a folder or changes a script, and the other side never hears about it.
Parity lists every difference between the two, and asks for each one whether it should stay.

You choose which files to compare in the project's `.parity/` folder.
Its `_shared.toml` holds the part that every comparison has in common:

```toml
version = 1
secrets = []
```

Each `<name>.toml` beside it is one comparison, named by the file.
For example, `.parity/crush.toml` compares a project's CI and scripts with a sibling tool in the folder beside it:

```toml
reference = "../crush"
include = [".github/**", "scripts/**", "LICENSE"]
```

`parity check` then reports each file that differs, and `parity diff <path>` shows the changed lines.
You settle each difference in one of two ways:

- change one side or both until the files match, after which the difference no longer appears;
- record why the difference should stay with `parity answer`, which saves the reason in `.parity/<name>.answers.toml`, next to the comparison it belongs to.

Parity is meant to be run by an AI agent in a loop: run `parity check`, settle each difference it lists, and run `parity check` again until it exits 0.

Parity reads the `.parity/` folder as it stands on disk, so review changes to it as you review code, to see that no one narrowed the config or wrote a reason only to pass the check.

## Quick start

### Install

With [Go](https://go.dev/dl/) 1.21 or later, run:

```sh
go install github.com/whaaaley/parity@latest
parity --version
```

If the second line says `command not found`, add Go's bin folder, usually `~/go/bin`, to your `PATH`.

### First run

1. Make a template and a project that drifted from it:

   ```sh
   mkdir -p template app/.parity
   printf 'lint\ntest\n' > template/check.sh
   printf 'lint\n' > app/check.sh
   cd app
   printf 'version = 1\nsecrets = []\n' > .parity/_shared.toml
   printf 'reference = "../template"\ninclude = ["*.sh"]\n' > .parity/template.toml
   ```

2. Run `parity check`.
   It lists `check.sh` as unexplained and exits 1.
3. Run `parity diff check.sh`, which shows that the project lacks the line `test`.
4. Copy the template's file with `cp ../template/check.sh .`, and run `parity check` again.
   It prints `every difference is explained` and exits 0.

[Start here](docs/start.md) goes on from there, and [A real project](#a-real-project) says how to begin on one, where some should stay.

## Background

A project copied from a template keeps the template's design only until the two drift apart.
A fix made in the template never reaches the project, and a better idea found in the project never reaches the template.

Comparing the two by eye or with `diff -r` shows every difference again on every run, with no record of which ones are deliberate.
Parity keeps that record: each difference is removed or answered with a reason, and the next run shows only what is new.

Parity compares the files as they are on disk right now, uncommitted changes included.
Parity does not use git: parity reads each side's folders and `.gitignore` files itself, and compares files with its own line diff.

## Usage

Run every command from the project's root, the folder holding `.parity/`.
In `check`, `diff` and `coverage`, flags go before paths; `answer` and `forget` take the key and id first, then flags.

A project can compare itself with more than one template; each comparison has a name in the config.
`parity check` runs all of them, and so does `parity coverage` unless `--against` narrows it.
`diff`, `answer` and `forget` work on one comparison, chosen with `--against <comparison>`, which you can leave out when the config has only one.

### A real project

1. In the project's root, write `.parity/_shared.toml` and one comparison file such as `.parity/crush.toml`, as the top of this page shows, with `reference` naming the template's folder.
2. Run `parity check`.
   Parity lists every difference.
3. Clear the bulk first, with the config keys [A comparison's file](docs/reference.md#a-comparisons-file) and [Patterns](docs/reference.md#patterns) describe.
   Add a swap, which renames a word before comparing, for each name the project renamed.
   Add a pattern for each folder the project repeats.
   Add a glob answer, one `parity answer` on a glob, for each folder only one side has.
4. For each remaining finding, run `parity diff <path>` and decide what to do.
5. Change the files so they match, or record a reason with `parity answer`.
6. Run `parity check` again.
   Repeat until it exits 0.

To check on every commit, point git at parity's hook with `git config core.hooksPath scripts/hooks`, after copying `scripts/hooks/post-commit` into the project.
If the project already sets `core.hooksPath` to its own hooks folder, leave it, since pointing git elsewhere would stop those hooks from running.

Add the line `parity check --skip-missing || :` to that folder's `post-commit` instead, above any `exec` or `exit` it ends with.
The hook runs `parity check --skip-missing` once after each commit and prints its report, and always exits 0, since a commit cannot be undone by a failing hook.

### Commands

- `parity check` lists every difference that isn't answered `project`, and exits 1 while any is left to settle.
- `parity diff <path>` shows the changed lines of one file, each difference's id and any answer.
  Its first line says how much of the file matches, such as `66% of both sides' lines`.
- `parity answer <key> [<id>] --verdict project|reference|align --why <reason>` records why a difference stays or what should become of it.
  A `project` answer also needs `--behavior`, and `--every-hunk` answers all open places in a file.
- `parity forget <key> [<id>]` removes an answer, such as a stale one.
- `parity coverage` lists each file with no counterpart in a template, and why.
  With `least_shared` set, it also lists how much of each compared file is shared, and `parity check` fails for a file below that share.
- `parity --version` prints the version, and `parity help` how each command is written.

[Answer a difference](docs/answer-a-difference.md) shows them at work, and [the reference](docs/reference.md#commands) holds every flag.

## What it does

Parity compares each file of a project with its template, reports every difference, and keeps your answers.

- [Set up a project](docs/set-up-a-project.md): what to compare, what to leave out, and a check after every commit.
- [Answer a difference](docs/answer-a-difference.md): the verdicts, one answer for many places, and old answers.
- [Compare repeated folders](docs/compare-folders.md): patterns, for a folder the project has many of.
- [About comparing](docs/about-comparing.md): how lines are matched, and when an answer is asked again.
- [Reference](docs/reference.md): every command, setting and refusal, and the guidance for agents.

## Performance

[Run the benchmarks](docs/run-the-benchmarks.md) explains how to time parity, and [About speed](docs/about-speed.md) each technique that keeps parity fast.

### Time

<img src="assets/results-time.svg" width="100%" alt="Time of parity, GNU diff and Copier to compare 1,000 files">

Each tool lists the files that differ between a project and its template: 10 of 1,000 files, 60 lines each.
Time is the wall time of one whole run, and the median is 25 ms for parity, 11 ms for GNU diff and 1.8 s for Copier.

GNU diff is the quickest: it only says that two files differ, while parity also finds each changed block and looks up its answer.
Time and memory were measured on December 30, 2026, with parity v0.3.50.

### Memory

<img src="assets/results-memory.svg" width="100%" alt="Peak memory of parity, GNU diff and Copier comparing 1,000 files">

Memory is the peak of the largest process in one run, not the sum of a tool and its children.
The median is 6.8 MiB for parity, 1.8 MiB for GNU diff and 49.7 MiB for Copier.

On Linux, it is read with 2 MiB huge pages turned off, since one more or less would move a peak by 2 MiB.

### Size

<img src="assets/results-size.svg" width="100%" alt="Lines of code of parity, GNU diffutils and Copier">

The chart counts parity's lines of Go, GNU diffutils' C and Copier's Python, without tests, blanks, comments or generated code.
[Stave](https://github.com/whaaaley/stave) draws the charts from `charts.json`, and `stave count` counts the lines again.

## Compared with others

[GNU diff](https://www.gnu.org/software/diffutils/) compares any two folders, and [Copier](https://copier.readthedocs.io/) creates projects from templates and updates them.
The table compares `parity check`, `diff --recursive --brief` and `copier recopy --pretend`, and `scripts/compared` tries its rows on all three tools:

```
                                   Parity                 GNU diff              Copier
Works on a project made elsewhere  yes                    yes                   no
A file only the project has        reported               reported              not reported
Uncommitted template changes       compared               compared              see below
Shows the changed lines            parity diff            diff without --brief  names the files
Records why a difference stays     yes, reported no more  no                    no
Brings a new template version in   no                     no                    copier update
Exit status when files differ      1                      1                     0
```

Copier compares uncommitted changes only until the template has a version tag. Choose GNU diff for a single look at two folders, and Copier to create projects and bring template updates into them.

## Prior art

Two existing tools cover nearby ground, and parity's line diff follows a known algorithm:

- [Copier](https://github.com/copier-org/copier) creates a project from a template and later merges the template's changes into it.
  Copier can list the files a project changed, though not why; [Compared with others](#compared-with-others) shows where the two differ.
- [Konsistent](https://github.com/vercel-labs/konsistent) checks that a codebase follows declared structural rules, such as which files a folder must contain.
  Parity instead compares a project with a template or reference application and records why each of the differences between them is there.
- [Patience diff](https://bramcohen.livejournal.com/73318.html), devised by Bram Cohen and available in git as [`git diff --patience`](https://git-scm.com/docs/git-diff#Documentation/git-diff.txt---patience), is the algorithm parity uses to compare lines.
  Parity implements it itself rather than calling git.

## Project structure

```
main.go                   entry point: passes its arguments to cli.Run
src/
  names/                  swaps names before comparing
  files/                  walks each side's folders and reads its .gitignore files
  config/                 reads and validates the .parity/ folder
  diff/                   the line diff, its hunks and the blocks a pattern compares
  pairs/                  pairs each file with its template's, literally or by a pattern
  answers/                reads and writes each comparison's answers file
  check/                  compares a project with its templates and judges each difference
  report/                 prints check, diff and coverage
  cli/                    the commands, their flags and their exit codes
  testtree/               test fixtures shared between packages
lib/                      packages that know nothing of the tool that uses them
  filelock/               turns between commands that change one file
docs/
  start.md                a first difference
  set-up-a-project.md     choosing what to compare
  answer-a-difference.md  the verdicts, and old answers
  compare-folders.md      patterns
  reference.md            commands, the .parity folder and every refusal
  about-comparing.md      how lines are matched
  run-the-benchmarks.md   the benchmarks and the comparison
  about-speed.md          what keeps parity fast
SKILL.md                  the agent skill that runs parity's loop
AGENTS.md                 links to this README, for coding agents
CLAUDE.md                 links to this README, for Claude Code
.canon/                   parity's rules, checked by canon
.canon-shared/            the canon rules shared word for word with the sibling projects
.hooks/                   the maintainer's Git hooks
.parity/                  which files parity keeps in step with its sibling projects
countersign.toml          the checks and hooks only the maintainer may approve changes to
.gitattributes            checks every text file out with LF line endings, on every platform
chapters/                 the saga chapter that runs parity's settle loop
konsistent.json           the layout konsistent checks
package.json              the konsistent that checks it
pnpm-lock.yaml            pins its version, and those of what it needs
assets/
  results-size.svg        the lines-of-code chart
  results-time.svg        the time chart
  results-memory.svg      the memory chart
charts.json               the numbers behind each chart, from which stave draws it
bench/                    the programs of scripts/bench-compare and scripts/bench
scripts/
  check                   runs the lint, test, decisions, github and structure checks
  bench                   times parity check on each project given, in fresh processes
  bench-compare           times parity against GNU diff and Copier
  compared                tries each row of the comparison table
  hooks/                  the post-commit hook that runs parity check --skip-missing
  issues                  lists the repository's GitHub issues as JSON lines, for saga
.github/workflows/        the checks, and the release of main after them
```

Each package in `src/` imports only the ones listed before it, and keeps its tests beside it.

## Testing instructions

Run each check from the repository's root:

```sh
scripts/check lint       # gofmt, go vet, exhaustive, dogtag, and the charts
scripts/check test       # go test ./...
scripts/check cov        # go test -cover ./..., each package's share
scripts/check decisions  # canon's rules in .canon/
scripts/check github     # the page on GitHub, with gh
scripts/check structure  # konsistent, on the layout konsistent.json states
gofmt -l .               # names every file that needs formatting
go vet ./...             # common mistakes in the code
go test ./...            # the tests alone
```

When `lint` names a chart, it no longer shows what `charts.json` says or how many lines the files have: `go run github.com/whaaaley/stave@v0.1.2 count` draws it again.
[Dogtag](https://whaaaley.github.io/dogtag/) holds each name to Conventional Files, and `scripts/check lint` runs it: `go run github.com/whaaaley/dogtag@v0.5.0`.

`structure` needs `pnpm install` once, which installs the pinned konsistent. Each test makes its own temporary folders, so the tests need no setup.
CI runs all but `cov`, on each push and pull request.
A GitHub page passes with a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.

## Releases

On every push to `main`, `release.yaml` runs the checks, then [cadence](https://github.com/whaaaley/cadence) at the version it pins, which numbers the release from the Conventional Commits since the newest one and publishes it.

Before 1.0.0 a `feat:` or a breaking change raises the minor version, and anything else the patch.
`go install github.com/whaaaley/parity@latest` installs the newest tag once the Go module proxy has learned of it, which [Common issues](#common-issues) covers.

## Code style

Parity is standard Go.
Format code with `gofmt` and keep `go vet` clean; CI fails on either.
Follow the existing package layout in [Project structure](#project-structure), where each package imports only the ones listed before it, and keep each package's tests beside it.

Write each commit message as a [Conventional Commits](https://www.conventionalcommits.org/) line, such as `fix: refuse a code that is too long`.

## Unsupported

These features were proposed and decided against:

- **A window or desktop notification of parity's own.** Parity is a command-line tool and raises no operating-system notifications.
- **Depending on another tool.** Parity needs no other tool installed or running for any command, check or decision.
  Other tools work with it only through its commands and files.
- **Sealing the config and answers.** Parity does not sign its files, remember them between runs or ask for approval of an edit.
  A tool that guards files can guard these like any others.

## Common issues

### An older version installs

**Why:** Go's module proxy, a server that keeps copies of published versions, learns of a release a little later.

**Fix:** Name the version you want:

```sh
go install github.com/whaaaley/parity@v0.3.48
```

## License

Parity is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
