# parity

[![Release](https://github.com/whaaaley/parity/actions/workflows/release.yaml/badge.svg)](https://github.com/whaaaley/parity/actions/workflows/release.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/whaaaley/parity.svg)](https://pkg.go.dev/github.com/whaaaley/parity)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

parity is a command-line tool that compares a project with the template or reference application it was built from.

A template here is any folder of files a project started from or follows, such as a starter app that new products are copied from, or a sibling tool whose CI the project shares.
Over time the project and its template drift apart: one side fixes a bug, renames a folder or changes a script, and the other side never hears about it.
parity lists every difference between the two, and asks for each one whether it should stay.

You choose which files to compare in the project's `parity.toml`.
For example, this config compares a project's CI and scripts with a sibling tool in the folder beside it:

```toml
version = 1

[comparison.crush]
reference = "../crush"
include = [".github/**", "scripts/**", "LICENSE"]
secrets = []
```

`parity check` then reports each file that differs, and `parity diff <path>` shows the changed lines.
You settle each difference in one of two ways:

- change one side or both until the files match, after which the difference no longer appears;
- record why the difference should stay with `parity answer`, which saves the reason in `parity.answers.toml`, next to the config.

parity is meant to be run by an AI agent in a loop: run `parity check`, settle each difference it lists, and run `parity check` again until it exits 0.
Because an agent could also make the check pass by editing `parity.answers.toml` or the config by hand, parity remembers the config and answers as its own commands wrote them, or as the user last accepted them.
When anyone, an agent included, changes them any other way, parity refuses to run and files a request for the change, as [Trust](#trust) explains.
[saga](https://github.com/whaaaley/saga), an optional task runner for agents, shows those requests in its window with Accept and Reject buttons, but parity does not need it.

## Background

A project copied from a template keeps the template's design only until the two start to drift.
A fix made in the template never reaches the project, and a better idea found in the project never reaches the template.
Comparing the two by eye or with `diff -r` shows every difference again on every run, with no record of which ones are deliberate.
parity keeps that record: each difference is either removed or answered with a reason, so the next run shows only what is new.

parity compares the files as they are on disk right now, uncommitted changes included.
parity does not use git: parity reads each side's folders and `.gitignore` files itself, and compares files with its own line diff.

## Install

parity is a single Go program, whose one dependency is a TOML reader Go fetches itself.

1. Install parity with Go 1.21 or later:

   ```sh
   go install github.com/whaaaley/parity@latest
   ```

   If your Go is older than the version `go.mod` names, Go downloads the newer toolchain itself, as long as `GOTOOLCHAIN` is left at its default, `auto`.

2. `go install` puts `parity` in Go's bin folder, usually `~/go/bin`, which needs to be on your `PATH`.
   To check, run `parity check` in a folder with no `parity.toml`.
   parity reports the missing config, which means parity is installed.

To build from a clone instead, run `go install .` from the clone's root.

## Usage

Run every command from the project's root, the folder holding `parity.toml`.
In `check`, `diff` and `coverage`, flags go before paths; `answer` and `forget` take the key and id first, then flags.

A project can compare itself with more than one template; each comparison has a name in the config.
`parity check` runs all of them, and so does `parity coverage` unless `--against` narrows it.
`diff`, `answer` and `forget` work on one comparison, chosen with `--against <comparison>`, which you can leave out when the config has only one.

### A first run

1. Run `parity check`.
   On a project parity has never seen, it first refuses with `not pinned yet` until the user accepts the project's config and answers; see [Trust](#trust).
   After that it lists every difference.
2. Clear the bulk first, using the config keys [Configuration](#configuration) and [Patterns](#patterns) describe: add a swap, which renames a word before comparing, for each name the project renamed; a pattern for each folder the project repeats; and a glob answer, one `parity answer` on a glob, for each folder only one side has.
3. For each remaining finding, run `parity diff <path>` and decide what to do.
4. Change the files so they match, or record a reason with `parity answer`.
5. Run `parity check` again.
   Repeat until it exits 0.

To check on every commit, point git at parity's hook with `git config core.hooksPath scripts/hooks`, after copying `scripts/hooks/post-commit` into the project.
The hook runs `parity check --skip-missing` once after each commit and prints its report, and always exits 0, since a commit cannot be undone by a failing hook.

### Commands

`parity check [--all] [--skip-missing] [<path>...]` lists every difference except those answered `project`, including answered work still to align or adopt.
`parity check` exits 1 while anything is unexplained, missing, extra or stale, or while a pattern has no instance, and 0 otherwise.
`--all` also lists the differences answered `project`.
Paths or globs limit the check to those files; a path inside a pattern keeps that whole pattern in the check.
When there are several comparisons, each is listed under its name, and a comparison none of the paths touch is skipped.
`--skip-missing` skips each comparison whose `reference` folder does not exist, printing `skipped <comparison>: <reference> not found` in its place and counting it as passing, for a machine that has not checked out every template.
It skips only a missing folder: a `reference` that is a file, an invalid config or any other refusal still exits 2.
A skipped comparison's file list is not compared with its pin, so a missing template raises no request, while its config and answers are still checked against theirs.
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

`parity answer <path> --every-hunk [--against <comparison>] --verdict project|reference|align --why <reason> [--behavior <text>] [--notes <text>]` records the same answer on every hunk of one literal file that has no answer yet, for a file that differs in many places for one reason, such as a README compared with a sibling's.
Each hunk keeps its own answer under its own id, so a later change to one hunk asks about that hunk alone, and a hunk already answered keeps its answer.
`parity answer --every-hunk` prints one `answered <path> <id>: <verdict>` line per hunk.
`parity answer --every-hunk` refuses an id, an `--instance`, a pattern's key, and a file with no unanswered hunk.

`parity forget <key> [<id>] [--against <comparison>] [--instance <name>...]` removes answers under a key and id, or only the named instances from them.
Use it to clear a stale answer, including one left by a pattern that was removed from the config.
With `--against <comparison>` and no key, it clears every answer of a comparison the config no longer names; `check` reports those as stale until you do.
`parity forget` exits 2 when nothing it names is recorded.

`parity coverage [--against <comparison>]` lists every project file that has no counterpart in a template, grouped by why: not included, excluded, only in the project, or an instance's own file.
A project-only file is still checked, and reported as extra, but has no counterpart.
`parity check` run with no paths ends with the share of project files that have one.

### Keys

Commands name a difference by its key.
A literal file's key is its project path; add a hunk's id to name one hunk, or leave the id off to answer a file only one side has, which a glob can also do.
A pattern's key is the pattern name and template file joined by a colon, such as `domain:notes.router.ts`.

### Exit codes and refusals

Every command exits 2 on bad usage, an unreadable or invalid config, or a `reference` that does not exist or is a file rather than a folder, except that `check --skip-missing` skips a comparison whose `reference` does not exist.
`check` also exits 2 for a path no comparison includes, and `diff` for a path neither side of its comparison holds and no listed instance covers.

A config is invalid when:

- it lacks `version = 1`, holds a top-level key other than `version` and `comparison`, or names no comparison, or names one that does not start with a lowercase letter or digit, or holds anything but lowercase letters, digits and dashes;
- a comparison lacks `reference`, `include` or `secrets`, holds an unknown key or a malformed glob, or swaps two template files onto one project path;
- two patterns have the same or nested folders before `{name}`, two `files` keys name one template file, or a `to` starts with `{name}`;
- a `from` folder holds no template file, or a pattern's instances keep no file after `include` and `exclude`;
- a `from` folder, a `plurals` value or an instance folder has a name with no letter or digit.

### Guidance for agents

Every command except a successful `coverage` or `unlock`, and a `check` with nothing left, ends its output with a short guidance block for the agent reading it; a refusal from any command, `coverage` included, prints one too.
After one blank line it prints, in this order, only the lines the situation calls for:

- `hint:` what to know about the state the output leaves;
- `skill: read the parity skill before acting on this output`;
- `next:` the one step to take.

The block never names a step to avoid, since naming a forbidden shortcut puts it in the agent's context and can tempt the agent to take it.

A refusal prints its block on standard error after the reason.
Every other block goes to standard output after the command's own output.
When nothing is left, `check` prints only `every difference is explained` and its coverage line.
A successful `coverage` prints no block, since its listing is the work, and a successful `unlock` prints only its result.

`check` picks the first state in this table that any comparison is in, and within it the first comparison by name.
When the config has several comparisons, a `diff`, `answer` or `forget` it suggests carries `--against <comparison>`.

| state | guidance lines |
| --- | --- |
| a comparison the config no longer names | `next: run parity forget --against <comparison>` |
| unexplained, missing or extra findings | `hint: each finding asks which side holds the better design; a project answer needs the product behavior aligning would change`, then `next: run parity diff <path>, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next` |
| a stale answer | `hint: a stale answer names a difference that changed or is gone, so its reason may no longer hold`, then `next: run parity forget <key> [<id>]` |
| a pattern with no instance | `next: list the pattern's instances in parity.toml, or fix its to or exclude` |
| to-align work | `next: align <key> [<id>] to the better design` |
| only to-adopt work | `hint: to-adopt work is finished in the template, whose own loop takes the project's version, after which this answer goes stale and is forgotten`, then `next: check the template's to-do list holds <key> [<id>], then stop` |

The `next:` line names the first finding of that state, in the order the report lists them.
`<path>` is a literal finding's path, or a pattern finding's template file under the pattern's `from` folder followed by ` for <key>` when the key differs.
`<key>` is the key `answer` and `forget` take.

The other commands print:

| command and state | guidance lines |
| --- | --- |
| `diff` that succeeds | `hint: a difference the code can remove is removed, not answered; where the files cannot show which side is better, ask the maintainer`, then `next: align the two sides, or propose a verdict with its reason, or put the question to the maintainer with both sides` |
| `answer` or `forget` that succeeds | `next: run parity check` |
| `answer` refusing a `project` verdict with no `--behavior` | `next: run parity answer again with --behavior naming the product behavior aligning would change, or align the two sides` |
| `check` or `diff` refusing a path no comparison holds | `next: run parity coverage` |
| any other refusal | the skill line alone |

## What it does

### Configuration

Each project sets parity up in its `parity.toml`, which opens with `version = 1`.
The file holds one or more comparisons, each a `[comparison.<name>]` table, each comparing the project with one template.
A comparison is named with lowercase letters, digits and dashes.
For example:

```toml
version = 1

[comparison.blueprint]
reference = "../blueprint"
swaps = [{ from = "blueprint", to = "starkeep" }, { from = "Blueprint", to = "Starkeep" }]
include = ["**"]
exclude = ["**/node_modules/**", "**/pnpm-lock.yaml", "**/migrations/**/*.sql", "parity.toml", "parity.answers.toml"]
secrets = [".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"]

[[comparison.blueprint.patterns]]
name = "domain"
from = "services/api/src/domains/notes"
to = "services/api/src/domains/{name}"
swaps = [{ from = "notes", to = "{names}" }, { from = "Notes", to = "{Names}" }, { from = "note", to = "{name}" }, { from = "Note", to = "{Name}" }]
paths = [{ from = "notes", to = "{name}" }]

[comparison.crush]
reference = "../crush"
include = [".github/**", "scripts/**", "LICENSE"]
secrets = []
```

Each comparison is checked on its own and keeps its own answers, so a project can follow one template for its code and a sibling tool for its CI.

- `reference` is the template's root folder, relative to the project.
- `swaps` renames the template's names to the project's before comparing, in both paths and contents.
  A name is swapped only where it stands as a whole word, so `blueprint` and `noteId` are swapped but `myblueprint` is not.
  Swaps apply in one pass, and where two overlap the first listed wins, so list longer spellings first.
- `include` and `exclude` are globs matched against project paths, where `**` matches any number of folders.
  Nothing is excluded unless listed, so list the project's lockfiles, generated files and its own parity files here.
- `secrets` lists files parity must never read or print, in `.gitignore` syntax, whatever the ignore files say.
  `!` keeps a file, such as an `.example`.
  `secrets` is required; write `[]` if there are none, so a config that forgets it is refused instead of reading a secret.

parity always skips `.git`, and any folder holding its own `.git`, since that is another repository.
A symlink is compared by its target, as `link:<target>`, and never followed.
A `.gitignore` that is a symlink, or that `secrets` names, is never read.

### Literal files

A file outside every pattern is a literal file.
A literal file is paired with the template file at the same path, after swaps, and compared line by line.
Each run of changed lines is a hunk.
A hunk's id is a hash of both sides, so a later change to either side makes parity ask about it again.

### How files are compared

parity compares two files line by line with a patience diff.
The patience diff is used both to cut a literal file into hunks and to tell which lines of a pattern block an instance has.

1. Lines both files share at the start and the end are set aside.
2. Among the lines that appear exactly once in each file, the longest run that appears in the same order on both sides becomes the anchors, and the diff repeats between each pair of anchors.
   A unique line that is out of order on one side is not an anchor.
3. Where no such unique line remains, it falls back to a longest common subsequence, breaking ties toward the earliest line.
4. A region with no unique line that is larger than `lcsLimit` in `src/diff/diff.go` on either side becomes a single hunk.

A plain longest-common-subsequence diff can line up repeated lines such as `}` differently after an unrelated edit elsewhere, which changes where a hunk starts and ends.
A hunk's id is a hash of its changed lines, not their position, so a changed boundary changes the id and asks its answer again.
Anchoring on unique lines makes such shifts less likely, which helps answers survive edits elsewhere in the file.

Lines are compared byte for byte, including carriage returns.
A file without a final newline ends with a marker line, so line endings and a missing final newline show up as differences.

The diff is not configurable.
Unlike git, parity has no choice of algorithm and no option to ignore whitespace or blank lines.

### Patterns

A pattern handles a folder the template has once and the project repeats, such as one example domain in the template and many domains in the project.

- `from` is the template's example folder.
  `to` is the path of the project's folders, with one `{name}` segment.
  Each project folder matching `to` is an instance.
  Two exceptions: a folder the template also has by the same name is paired by path instead, and folders named by the pattern's `exclude` globs leave the check entirely.
- `{name}`, `{Name}` and `{NAME}` stand for an instance's folder name in camelCase, PascalCase and upper snake case.
  Words split at dashes, underscores and a capital after a lowercase letter; an all-caps first word becomes all lowercase in camelCase.
  `{names}` and `{Names}` are the plural: the name plus `s`, unless the pattern's `plurals` map gives another.
- `paths` swaps apply to file paths before the pattern's other swaps, for a template whose file names spell a name differently from its contents.
- `instances` names instances outright.
  A project with none yet then lists every template file as missing, and can be built out from them.
- `files` pairs a template file with an instance file kept under another path, such as `files = { "edges/{name}.db.ts" = "{name}.db.ts" }`.
- A file only an instance has belongs to that instance and is never reported as extra.

A pattern's template file is cut into blocks at blank lines.
A piece with fewer than three lines holding a letter or digit is joined to its neighbor, even across a blank line, since a lone `}` or common import would match almost any file.
A long declaration is cut further at the statements inside it, never at a closing bracket.
A block is present in an instance if the instance has its lines together anywhere in the file.
Otherwise the patience diff decides which of its lines the instance has.
Blank lines and the missing-newline marker never count as lacking.
The check lists a lacking block once for each group of instances that share the same answer, or no answer, naming every instance in the group.
A block repeated in one file is keyed by which copy it is, so each copy is asked about separately.

### Coverage

A project file is covered when a comparison pairs it with a template file, directly or as an instance's counterpart.
Coverage is the share of project files that are covered.
Coverage never changes the exit code.
Excluded files such as lockfiles keep it below 100%, so treat it as something to raise, not a gate.

### Kinds of difference

Each difference is one of:

- **Explained:** its answer's verdict is `project`, so the project keeps its version.
- **To align:** its answer's verdict is `align`, so the two should be changed to match the better design, in the project, the template or both.
- **To adopt:** its answer's verdict is `reference`, so the template should take the project's version.
- **Unexplained:** a hunk or lacking block with no answer.
- **Missing:** only the template has the file, or an instance lacks one of the pattern's template files.
- **Extra:** only the project has the file, outside every instance.
- **Stale:** an answer whose hunk or block is gone, that names an instance that is gone, or a one-sided answer, by exact path or glob, that matches nothing.

### Answers

An answer's `why` is one line of at most 160 characters.
An answer's optional `notes` hold up to 2,048 characters.
A `project` answer also needs `behavior`: one line of at most 160 characters naming the product behavior that matching the two would change.
`parity answer` refuses a `project` answer without it, and answers with other verdicts have none.
A `parity.answers.toml` that breaks either rule is refused.
`parity diff` prints the behavior under the answer's reason.

An answer to a pattern's block records what each instance lacked.
If an instance's lacking lines change, or a new instance appears, parity asks again for that instance.
An answer naming instances with `--instance` wins over one naming none, and does not fall back to it once the instance's lacking lines change.
A `parity.answers.toml` with two answers for one block that both name no instance, or that name the same instance, is refused; `parity answer` never writes one.

`parity answer` writes `parity.answers.toml` at the project's root.
The file opens with `version = 1`, and each comparison's answers sit under `comparison.<name>`: literal answers under `files` by project path, and pattern answers under `patterns` by pattern and template file.
parity writes the file with its keys sorted, so the same answers always write the same bytes, and gives each parent table its own header line, as below.
Each is then keyed by id, with the id `file` holding the answer for a one-sided file or a whole template file, which no hunk or block id can equal, since those are twelve hex digits:

```toml
version = 1

[comparison]
[comparison.blueprint]
[comparison.blueprint.files]
[comparison.blueprint.files."copier.yml"]

[[comparison.blueprint.files."copier.yml".file]]
why = "Starkeep renders no template"
verdict = "project"
behavior = "Starkeep is built by hand, never rendered from a template"
[comparison.blueprint.files."vite.config.ts"]

[[comparison.blueprint.files."vite.config.ts".8b1e04c2aa90]]
why = "Starkeep runs a search database"
verdict = "project"
behavior = "Starkeep searches saved pages, which the template cannot"
[comparison.blueprint.patterns]
[comparison.blueprint.patterns.domain]
[comparison.blueprint.patterns.domain."notes.router.ts"]

[[comparison.blueprint.patterns.domain."notes.router.ts".3f9a2c1e0b7d]]
why = "Each domain defines its own procedures"
verdict = "project"
behavior = "Each domain serves different records to its own screens"
notes = "The reviewer confirmed the behavior."
[comparison.blueprint.patterns.domain."notes.router.ts".3f9a2c1e0b7d.lacking]
bookmark = "5c01d2e9a4b3"
tag = "5c01d2e9a4b3"

[[comparison.blueprint.patterns.domain."notes.router.ts".3f9a2c1e0b7d]]
why = "Billing takes the template's list procedure"
verdict = "align"
instances = ["billing"]
[comparison.blueprint.patterns.domain."notes.router.ts".3f9a2c1e0b7d.lacking]
billing = "5c01d2e9a4b3"
```

## Trust

An agent running parity could make a difference disappear without fixing it, by editing `parity.answers.toml` by hand or by narrowing the config.
parity guards against this.
parity remembers the answers and config its own commands wrote, refuses to run when either was changed some other way, and asks the user to accept or reject the change.

Remembering them makes a hand edit visible and blocks it until the user decides.
parity cannot make a hand edit impossible, because an agent runs under the user's own account.
parity needs no other tool installed or running for any of this.

### Where parity keeps its state

parity keeps its state outside the project, in `$XDG_STATE_HOME/parity/<project>/`, or `$HOME/.local/state/parity/<project>/` when `XDG_STATE_HOME` is unset.
`<project>` is the project's absolute path without its leading `/`.

The folder holds `decided/` for the decision records and three files:

- `lock`: held while a command runs, so two runs never write the state at once.
- `secret`: 32 random bytes in hex, written once and readable only by the user.
- `state.json`: what parity remembers, signed with HMAC-SHA256 using that secret.

If neither variable is set, or the folder cannot be written, every command exits 2 naming the folder and writes nothing.
If `state.json` fails its signature check, every command exits 2 with `parity state for <project> was changed outside parity`, and parity rebuilds nothing from it.

### What parity remembers

For each comparison, `state.json` records three things, called pins:

- the comparison's table in `parity.toml`;
- each answer list in `parity.answers.toml`;
- the list of files the comparison reads on both sides, after `.gitignore` files and `secrets`.

Each pin is stored as JSON with sorted keys and no spaces.
An answer list is pinned as parity writes it, leaving out an empty optional field, so a field set to `""` or `[]` by hand changes nothing parity sees.
A list the user accepted while it held such a field is pinned anew once, through one request, after which parity's own writes never refuse it.
Refusals and requests name an answer list as `<key> <id>`, with the id left off for a key answered without one, a pattern's key reading `<pattern>:<template file>`, and the file list as `files <comparison>`.
Internally, `state.json` keys each pin by a fuller identifier that also holds the comparison.

`parity answer` and `parity forget` update the pins for what they write, so recording an answer never waits on the user.
`parity forget --against <comparison>` drops that comparison's pins.

### When parity refuses

Before doing anything else, every command except `parity unlock` compares the config, answers and file lists with their pins.
A change made any other way refuses with exit 2, naming the file and entry:

- `parity.answers.toml: answer a.ts 3f9a2c1e0b7d changed outside parity answer`, or `added outside parity answer`, or `removed outside parity answer`;
- `parity.toml: comparison blueprint changed outside parity`, which also covers a comparison added or removed;
- `<comparison>: <n> files stopped being compared outside parity`, when a file still on disk drops out of the file list while the config is unchanged, for example because a `.gitignore` line now hides it.

A file deleted or added, including a rename, raises nothing; parity updates the file list without asking, since the check already reports it as missing or extra.

When several entries changed, the refusal names the first: comparisons in name order, and within one, its config before its answers.
The refusal ends with `next: wait for the user's decision on request <id>`.
Putting the entry back the way it was pinned clears the refusal with nothing to press.

On a project parity has not seen before, or whose state folder was deleted, nothing is pinned yet.
parity never pins on trust: it exits 2 with `parity state for <project> is not pinned yet`, writes the `secret` if it is missing, and raises one request of kind `unpinned`.
Accepting it pins the config and answers as they stand.
So neither a first run nor a deleted state folder can pin an edited answer unseen.

### Requests

Each refusal raises a request for the user, one per changed entry, except for a value the user already rejected, which keeps refusing without a new request.
A request is two files, `<id>.key` and `<id>.toml`, in the request folder `$XDG_STATE_HOME/saga/unlock/<project>/parity/`, or `$HOME/.local/state/saga/unlock/<project>/parity/` when that variable is unset, each written to a temporary name and then renamed into place so nothing reads half a request.

The request folder is where [saga](https://github.com/whaaaley/saga)'s window reads any tool's requests, so each shows there as an Accept and Reject row.
parity writes the same files whether or not a window reads them.

- `<id>.key` holds the request's key: one line of 32 random hex digits.
  The `.key` file is the only copy of the key; the state keeps only its SHA-256.
- `<id>.toml` describes the request, with these fields:
  - `tool`: always `"parity"`.
  - `project`: the project's absolute path.
  - `kind`: `answer-changed`, `config-changed`, `files-hidden` or `unpinned`.
  - `title`: the refusal's first line.
  - `detail`: the pinned value and the current one.
    For a config change it also lists the project files the pinned config compares and the current one does not; for `files-hidden`, every hidden path, quoted where it does not print; for `unpinned`, every entry it would pin.
  - `binding`: the SHA-256 of the kind, the entry and its current value.
    For `unpinned`, the entry is the whole set of entries.

If the entry changes again, the request is replaced under a new id and key.
If the entry is put back, the request is removed.

Every command except `parity unlock` repairs requests before anything else.
Each such command reissues, under a new id, a request whose key is missing or does not match.
Each such command also removes a key with no request, and a request the user has already decided.

### Unlocking a request

The user settles a request from the project's root:

```sh
parity unlock <id> accept|reject --key <k>
```

`<k>` is the line in `<id>.key`.
A front end may list the requests in that folder and run the same command for the user, as any caller would, but parity needs none.
An agent never runs `parity unlock`.

`parity unlock` works like this:

1. `parity unlock` takes parity's lock on the state folder, so two decisions never run at once.
2. `parity unlock` checks the key.
   A key that does not match exits 2 with `that key is not request <id>'s`.
   A request whose entry has changed since exits 2 with `request <id> is stale: a newer request replaces it`, after repairing requests as `parity check` does: it withdraws the stale request and raises its replacement where the current value still needs the user, and its `next:` line names what `parity check` would.
   Otherwise nothing changes.
3. `parity unlock` reads an optional code from standard input: one line of lowercase hex digits, at most 128 bytes, that a front end may pass.
   A code that is longer, or holds anything but lowercase hex digits, exits 2 with `the code on standard input must be hex digits, at most 128` and decides nothing.
4. `parity unlock` writes the decision as a signed record, `decided/<id>.toml` in the state folder, holding the code as `window`, before acting on it.
5. `parity unlock` acts once, records the decision's id in `state.json`, removes both request files, and prints `accepted <entry>` or `rejected <entry>`.

Accept pins the entry's current value.
Accepting a config change also re-pins that comparison's file list, so a `secrets` change never asks twice.

Reject pins nothing.
The entry keeps refusing, with `next: put <entry> back as pinned`, until it is put back.
parity remembers the rejected value and raises no new request for it, until the entry is pinned to some other value; then the rejection is forgotten, so the value can be accepted later.

If parity stops between writing the decision record and acting on it, the next command other than `parity unlock`, such as `parity check`, finishes the job.
An accept pins the entry's current value if it still matches the request; a reject records the rejection; otherwise the record is marked done without acting.
A crash never loses or repeats a decision.

### Keeping agents out

An agent runs as the user, so no key file, keyring or socket can keep a key from it.
Two things help:

- A front end that passes a code can compare each decision record's `window` with the codes it issued, and flag any decision it did not make.
  parity gives the code no other meaning.
- The agent's own harness can stop it.
  Deny agents reading `$XDG_STATE_HOME/saga/unlock/*/*/*.key` (or `~/.local/state/saga/unlock/*/*/*.key` when `XDG_STATE_HOME` is unset), which covers every tool's request keys, and running `parity unlock`, for example in Claude Code's `permissions.deny`.
  The user adds these rules; parity never writes them.

## Prior art

Two existing tools cover nearby ground, and parity's line diff follows a known algorithm:

- [Copier](https://github.com/copier-org/copier) creates a project from a template and later merges the template's changes into it.
  Copier does not report how a project already differs from its template, or why.
  parity does.
- [konsistent](https://github.com/vercel-labs/konsistent) checks that a codebase follows declared structural rules, such as which files a folder must contain.
  parity instead compares a project with a template or reference application and records why each difference exists.
- [Patience diff](https://bramcohen.livejournal.com/73318.html), devised by Bram Cohen and available in git as [`git diff --patience`](https://git-scm.com/docs/git-diff#Documentation/git-diff.txt---patience), is the algorithm parity uses to compare lines.
  parity implements it itself rather than calling git.

## Project structure

- `main.go`: the program's entry point.
  `main.go` passes its arguments to `cli.Run`.
- `src/`: the code, one Go package per area.
  Each package imports only the ones listed before it: `names`, `files`, `config`, `diff`, `pairs`, `trust`, `answers`, `check`, `report` and `cli`.
  Each package keeps its tests beside it.
  `testtree` holds test fixtures shared between packages.
- `SKILL.md`: the agent skill that runs parity's loop.
- `decisions.toml`: parity's decision log, checked by [decide](https://github.com/whaaaley/decide).
- `chapters/` and `sagas/`: the saga chapters and sagas parity's own work runs through.
- `AGENTS.md` and `CLAUDE.md`: links to this README, for agents that look for those names.
- `scripts/check`: runs the lint, test, decisions and structure checks described below.
- `scripts/bench`, `bench/measure` and `bench/chart`: times `parity check` on each project given, in fresh processes, and writes `results.json` and `results.svg`.
- `scripts/hooks/post-commit`: the git hook that runs `parity check --skip-missing` once after each commit.
- `konsistent.json`, `package.json` and `pnpm-lock.yaml`: the layout [konsistent](https://github.com/vercel-labs/konsistent) checks, and the pinned konsistent that checks it.
- `scripts/review`: the reviewer saga runs for each review step, copied from saga.
- `scripts/issues`: lists the repository's GitHub issues as JSON lines, for saga's window.
- `.github/workflows/check.yaml`: runs those checks on every pull request and before each release.
- `.github/workflows/release.yaml` and `scripts/ci/create-release.sh`: on every push to `main`, run the checks, then publish a GitHub release tagged `v0.1.<run>`.
  The `v0.1.<run>` tag is what `go install github.com/whaaaley/parity@latest` installs.
- `parity.toml` and `parity.answers.toml`: parity's own config and answers, comparing its CI, scripts, layout, chapters, sagas and trust code with decide, a sibling tool.
- `tools.config.json`: the saga and saga window settings for parity's own work.

## Testing instructions

Run the checks from the repository's root.
`scripts/check` runs four checks.
CI runs the first two:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet`.
- `scripts/check test` runs `go test ./...`.
- `scripts/check decisions` runs `decide check` on `decisions.toml`.
  `scripts/check decisions` runs only on your machine, since CI holds no pins for decide to compare.
- `scripts/check structure` runs konsistent on the layout `konsistent.json` states.
  Run `pnpm install` once first, which installs the pinned konsistent.

To run a check on its own:

- `gofmt -l .` lists every file that needs formatting, and prints nothing when all are formatted.
- `go vet ./...` checks the code for common mistakes.
- `go test ./...` runs the tests.
  Each test creates its own temporary folders, so the tests need no setup.

## Code style

parity is standard Go.
Format code with `gofmt` and keep `go vet` clean; CI fails on either.
Follow the existing package layout in [Project structure](#project-structure), where each package imports only the ones listed before it, and keep each package's tests beside it.

## Unsupported

These features were proposed and decided against:

- **A window or desktop notification of parity's own.** parity is a command-line tool and raises no operating-system notifications.
  A front end may show its requests, but parity does not provide one.
- **Depending on another tool.** parity needs no other tool installed or running for any command, check or decision.
  parity writes its requests where saga's window reads them, and other tools work with it only through its commands and files.

## Common issues

**`parity state for <project> is not pinned yet`.** parity has not seen this project before, or its state folder was deleted.
Settle the `unpinned` request it raised, as described in [Trust](#trust), and run the command again.

**`parity.answers.toml: ... changed outside parity answer` or `parity.toml: comparison ... changed outside parity`.** The answers or config were edited by hand.
Either put the entry back the way it was, or have the user settle the request parity raised.
Use `parity answer` and `parity forget` to change answers, so this does not happen.

**`go install github.com/whaaaley/parity@latest` installs an older version.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/parity@v0.1.8`, or try again later.

## Contributing

1. Clone the repository.
   Go downloads parity's toolchain on the first build if yours is older.
2. Make your change, and run the checks in [Testing instructions](#testing-instructions) before each commit.
3. Write each commit message as a [Conventional Commits](https://www.conventionalcommits.org/) subject, such as `fix: refuse an overlong code`.

A pull request runs `.github/workflows/check.yaml`.
Each push to `main` runs `.github/workflows/release.yaml`, which publishes a release tagged `v0.1.<run>` once the checks pass.

## License

parity is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
