<h1 align="center">parity</h1>

<p align="center">
  <a href="https://github.com/whaaaley/parity/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/parity/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/parity"><img src="https://pkg.go.dev/badge/github.com/whaaaley/parity.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

parity is a command-line tool that compares a project with the template or reference application it was built from.

A template here is any folder of files a project started from or follows, such as a starter app that new products are copied from, or a sibling tool whose CI the project shares.
Over time the project and its template drift apart: one side fixes a bug, renames a folder or changes a script, and the other side never hears about it.
parity lists every difference between the two, and asks for each one whether it should stay.

You choose which files to compare in the project's `.parity/` folder.
Its `_shared.toml` holds what every comparison starts from:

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

parity is meant to be run by an AI agent in a loop: run `parity check`, settle each difference it lists, and run `parity check` again until it exits 0.
parity reads the `.parity/` folder as it stands on disk, so review changes to it as you review code, to see that no one narrowed the config or wrote a reason only to pass the check.

## Quick start

### Install

parity is a single Go program, whose one dependency is a TOML reader Go fetches itself.

1. Install parity with Go 1.21 or later:

   ```sh
   go install github.com/whaaaley/parity@latest
   ```

   If your Go is older than the version `go.mod` names, Go downloads the newer toolchain itself, as long as `GOTOOLCHAIN` is left at its default, `auto`.

2. `go install` puts `parity` in Go's bin folder, usually `~/go/bin`, which needs to be on your `PATH`.
   To check, run `parity check` in a folder with no `.parity/` folder.
   parity then reports the missing config.

To build from a clone instead, run `go install .` from the clone's root.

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

[A real project](#a-real-project) says how to start on one, where some differences should stay.

## Background

A project copied from a template keeps the template's design only until the two drift apart.
A fix made in the template never reaches the project, and a better idea found in the project never reaches the template.
Comparing the two by eye or with `diff -r` shows every difference again on every run, with no record of which ones are deliberate.
parity keeps that record: each difference is removed or answered with a reason, and the next run shows only what is new.

parity compares the files as they are on disk right now, uncommitted changes included.
parity does not use git: parity reads each side's folders and `.gitignore` files itself, and compares files with its own line diff.

## Usage

Run every command from the project's root, the folder holding `.parity/`.
In `check`, `diff` and `coverage`, flags go before paths; `answer` and `forget` take the key and id first, then flags.

A project can compare itself with more than one template; each comparison has a name in the config.
`parity check` runs all of them, and so does `parity coverage` unless `--against` narrows it.
`diff`, `answer` and `forget` work on one comparison, chosen with `--against <comparison>`, which you can leave out when the config has only one.

### A real project

1. In the project's root, write `.parity/_shared.toml` and one comparison file such as `.parity/crush.toml`, as the top of this page shows, with `reference` naming the template's folder.
2. Run `parity check`.
   parity lists every difference.
3. Clear the bulk first, with the config keys [Configuration](docs/reference.md#configuration) and [Patterns](docs/reference.md#patterns) describe.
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

`parity check [--all] [--skip-missing] [<path>...]` lists every difference except those answered `project`, including answered work still to align or adopt.
`parity check` exits 1 while anything is unexplained, missing, extra or stale, or while a pattern has no instance, and 0 otherwise.
`--all` also lists the differences answered `project`.
Paths or globs limit the check to those files; a path inside a pattern keeps that whole pattern in the check.
When there are several comparisons, each is listed under its name, and a comparison none of the paths touch is skipped.
`--skip-missing` is for a machine that has not checked out every template.
It skips each comparison whose `reference` folder does not exist, prints `skipped <comparison>: <reference> not found` in its place and counts it as passing.
It skips only a missing folder: a `reference` that is a file, an invalid config or any other refusal still exits 2.
When every comparison is skipped, `check` prints only its skipped lines and exits 0.
Only `check` takes the flag, and without it a missing reference still exits 2, so the final check and CI never pass on a template they could not read.

`parity diff [--against <comparison>] <path>` shows how one file differs: the changed lines themselves, each difference's id, and any recorded answer with its behavior and notes.
`check` lists ids and reasons but never the changed lines, behaviors or notes.
For a literal file it first prints `<path> matches the template on <n> lines, <p>% of both sides' lines`, then the changed hunks.
`<n>` counts the lines the diff holds unchanged, and `<p>` is `200 * <n>` divided by both files' line counts together, rounded down.
The share helps a reviewer weigh an answer and never changes an exit code.
For a pattern's template file it prints the blocks and whole files each instance lacks, and for an instance's file the blocks that instance lacks.
A file only an instance has is reported as that instance's own.
A file only one side has is printed whole, or as its size if it is binary.
If the file does not differ, it says so.

`parity answer <key> [<id>] [--against <comparison>] [--instance <name>...] --verdict project|reference|align --why <reason> [--behavior <text>] [--notes <text>]` records a reason for a difference.
`parity answer` can answer a hunk of a literal file, a block or whole template file of a pattern, or a file only one side has, named by path or covered by a glob.
A `project` verdict needs `--behavior`, naming the product behavior that matching the two would change.
Answering again replaces the earlier general answer.
An answer that names instances takes them out of any other answer naming them.
A key or id that matches no current difference, or an `--instance` that names no current instance, is refused.

`parity answer <path> --every-hunk [--against <comparison>] --verdict project|reference|align --why <reason> [--behavior <text>] [--notes <text>]` records the same answer on every hunk of one literal file that has no answer yet.
Use it for a file that differs in many places for one reason, such as a README compared with a sibling's.
Each hunk keeps its own answer under its own id, so a later change to one hunk asks about that hunk alone, and a hunk already answered keeps its answer.
`parity answer --every-hunk` prints one `answered <path> <id>: <verdict>` line per hunk.
`parity answer --every-hunk` refuses an id, an `--instance`, a pattern's key, and a file with no unanswered hunk.

`parity forget <key> [<id>] [--against <comparison>] [--instance <name>...]` removes answers under a key and id, or only the named instances from them.
Use it to clear a stale answer, including one left by a pattern that was removed from the config.
With `--against <comparison>` and no key, it clears every answer of a comparison the config no longer names; `check` reports those as stale until you do.
`parity forget` exits 2 if it finds nothing.

`parity coverage [--against <comparison>]` lists every project file that has no counterpart in a template, grouped by why: not included, excluded, only in the project, or an instance's own file.
A project-only file is still checked, and reported as extra, but has no counterpart.
`parity check` with no paths ends with the share that do.

`parity --version`, or `parity -v`, prints the version parity was built at, such as `parity v0.2.30`, or `(devel)` for a build outside a release, and exits 0.

## What it does

parity compares each file of a project with its template, reports every difference, and keeps the user's answer for each one it should keep.
[docs/reference.md](docs/reference.md) holds the full detail:

- [Keys](docs/reference.md#keys)
- [Exit codes and refusals](docs/reference.md#exit-codes-and-refusals)
- [Guidance for agents](docs/reference.md#guidance-for-agents)
- [Configuration](docs/reference.md#configuration)
- [Literal files](docs/reference.md#literal-files)
- [How files are compared](docs/reference.md#how-files-are-compared)
- [Patterns](docs/reference.md#patterns)
- [Coverage](docs/reference.md#coverage)
- [Kinds of difference](docs/reference.md#kinds-of-difference)
- [Answers](docs/reference.md#answers)

## Performance

[docs/benchmarks.md](docs/benchmarks.md) explains how to run parity's benchmarks, and [docs/performance.md](docs/performance.md) explains each technique that keeps parity fast.

### Time

<img src="results-time.svg" width="100%" alt="Time of parity, GNU diff and Copier to compare 1,000 files">

Each tool lists the files that differ between a project and its template: 10 of 1,000 files, 60 lines each.
Time is the wall time of one whole run, and the median is 32 ms for parity, 15 ms for GNU diff and 2.3 s for Copier, measured on a busy machine at a load of 28.
GNU diff is the quickest: it only says that two files differ, while parity also finds each changed block and looks up its answer.

### Memory

<img src="results-memory.svg" width="100%" alt="Peak memory of parity, GNU diff and Copier comparing 1,000 files">

Memory is the peak of the largest process in one run, not the sum of a tool and its children.

### Size

<img src="results-size.svg" width="100%" alt="Lines of code of parity, GNU diffutils and Copier">

`scripts/loc.sh` counts parity's lines of Go, GNU diffutils' C and Copier's Python, tests included, leaving out blanks, comments and generated code, and writes the chart.

## Compared with other tools

[GNU diff](https://www.gnu.org/software/diffutils/) compares any two folders, and [Copier](https://copier.readthedocs.io/) creates projects from templates and updates them.
The table compares `parity check`, `diff --recursive --brief` and `copier recopy --pretend`, and `scripts/compared` tries its rows on all three tools:

| | parity | GNU diff | Copier |
|---|---|---|---|
| Works on a project it did not create | yes | yes | no |
| A file only the project has | reported | reported | not reported |
| Template changes not yet committed | compared | compared | not compared, once the template has a version tag |
| Shows the changed lines | `parity diff` | `diff` without `--brief` | names the files only |
| Records why a difference stays | yes, and reports it no more | no | no |
| Brings a new template version in | no | no | `copier update` |
| Exit status when files differ | 1 | 1 | 0 |

Choose GNU diff for a single look at two folders, and Copier to create projects and merge template updates into them.

## Prior art

Two existing tools cover nearby ground, and parity's line diff follows a known algorithm:

- [Copier](https://github.com/copier-org/copier) creates a project from a template and later merges the template's changes into it.
  Copier can list the files a project changed, though not why; [Compared with other tools](#compared-with-other-tools) shows where the two differ.
- [konsistent](https://github.com/vercel-labs/konsistent) checks that a codebase follows declared structural rules, such as which files a folder must contain.
  parity instead compares a project with a template or reference application and records why each difference exists.
- [Patience diff](https://bramcohen.livejournal.com/73318.html), devised by Bram Cohen and available in git as [`git diff --patience`](https://git-scm.com/docs/git-diff#Documentation/git-diff.txt---patience), is the algorithm parity uses to compare lines.
  parity implements it itself rather than calling git.

## Project structure

```
main.go                       entry point: passes its arguments to cli.Run
src/
  names/                      swaps names before comparing
  files/                      walks each side's folders and reads its .gitignore files
  config/                     reads and validates the .parity/ folder
  diff/                       the line diff, its hunks and the blocks a pattern compares
  pairs/                      pairs each project file with its template's, literally or as a pattern's instance
  answers/                    reads and writes each comparison's answers file
  check/                      compares a project with its templates and judges each difference
  report/                     prints check, diff and coverage
  cli/                        the commands, their flags and their exit codes
  testtree/                   test fixtures shared between packages
lib/                          packages that know nothing of the tool that uses them
  filelock/                   turns between commands that change one file, the same in parity and countersign
docs/
  reference.md                the full config, comparison, answer and exit code detail
  benchmarks.md               running the Go benchmark, scripts/bench and the comparison
  performance.md              what keeps parity fast
SKILL.md                      the agent skill that runs parity's loop
AGENTS.md, CLAUDE.md          links to this README, for coding agents
.canon/                       parity's rules, checked by canon
.hooks/                       the maintainer's Git hooks
.parity/                      which files parity keeps in step with its sibling projects
.gitattributes                checks every text file out with LF line endings, on every platform
chapters/                     parity.toml, the saga chapter that runs parity's settle loop in a project
konsistent.json               the layout konsistent checks
package.json, pnpm-lock.yaml  the pinned konsistent that checks it
results-size.svg              the lines-of-code chart, written by scripts/loc.sh
results-time.svg              the time chart, written by scripts/bench-compare
results-memory.svg            the memory chart, written by scripts/bench-compare
results.json                  the figures behind the time and memory charts
bench/                        measure and chart, which scripts/bench runs, and compare, for scripts/bench-compare
scripts/
  check                       runs the lint, test, decisions, github and structure checks
  bench                       times parity check on each project given, in fresh processes
  bench-compare               times parity against GNU diff and Copier
  compared                    tries each row of the comparison table
  loc.sh                      draws results-size.svg
  hooks/                      the post-commit hook that runs parity check --skip-missing
  issues                      lists the repository's GitHub issues as JSON lines, for saga
.github/
  actions/go/                 sets up Go in a workflow, and keeps its build and test results between runs
  workflows/                  check.yaml runs the checks; release.yaml releases main once they pass
```

Each package in `src/` imports only the ones listed before it, and keeps its tests beside it.

## Testing instructions

Run the checks from the repository's root.
`scripts/check` runs five checks.
CI runs `lint`, `test`, `github` and `structure`, and only `decisions` runs on your machine alone:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet`.
  It also fails when `results-size.svg` shows a different line count from the tracked files; run `scripts/loc.sh` to draw it again.
- `scripts/check test` runs `go test ./...`.
- `scripts/check decisions` runs `canon check` on the rules in `.canon/`.
  CI, which has no canon, skips it.
- `scripts/check github` checks the GitHub page with `gh`: a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.
- `scripts/check structure` runs konsistent on the layout `konsistent.json` states.
  Run `pnpm install` once first, which installs the pinned konsistent.

To run a check on its own:

- `gofmt -l .` lists every file that needs formatting, and prints nothing when all are formatted.
- `go vet ./...` checks the code for common mistakes.
- `go test ./...` runs the tests.
  Each test creates its own temporary folders, so the tests need no setup.

## Releases

On every push to `main`, `release.yaml` runs the checks, then [cadence](https://github.com/whaaaley/cadence) at the version it pins, which numbers the release from the Conventional Commits since the newest one and publishes it.
Before 1.0.0 a `feat:` or a breaking change raises the minor version, and anything else the patch.
`go install github.com/whaaaley/parity@latest` installs the newest tag once the Go module proxy has learned of it, which [Common issues](#common-issues) covers.

## Code style

parity is standard Go.
Format code with `gofmt` and keep `go vet` clean; CI fails on either.
Follow the existing package layout in [Project structure](#project-structure), where each package imports only the ones listed before it, and keep each package's tests beside it.

## Unsupported

These features were proposed and decided against:

- **A window or desktop notification of parity's own.** parity is a command-line tool and raises no operating-system notifications.
- **Depending on another tool.** parity needs no other tool installed or running for any command, check or decision.
  Other tools work with it only through its commands and files.
- **Sealing the config and answers.** parity does not sign its files, remember them between runs or ask for approval of an edit.
  A tool that guards files can guard these like any others.

## Common issues

**`go install github.com/whaaaley/parity@latest` installs an older version.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/parity@v0.1.8`, or try again later.

## Contributing

1. Clone the repository.
   Go downloads parity's toolchain on the first build if yours is older.
2. Make your change, and run the checks in [Testing instructions](#testing-instructions) before each commit.
3. Write each commit message as a [Conventional Commits](https://www.conventionalcommits.org/) subject, such as `fix: refuse an overlong code`.

A pull request, or a push to a branch other than `main`, runs the checks in `.github/workflows/check.yaml`.
Each push to `main` runs `.github/workflows/release.yaml`, which publishes a release once the checks pass, numbered as [Releases](#releases) describes.

## License

parity is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
