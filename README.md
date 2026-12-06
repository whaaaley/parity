# parity

parity is built for agents, as the check in a loop that diffs a project against its template, cuts each difference into hunks, and runs until every hunk is explained or aligned.

It compares a project with its template or reference application and lists every difference with the reason recorded for it, or as unexplained.

It runs from the project's root, which holds its settings in the `parity` section of `tools.config.json` and its recorded reasons in `parity.answers.json`.

[PLAN.md](PLAN.md) holds the design and every decision behind it, and [TODO.md](TODO.md) what is left to build.

## Background

parity is one Go binary.
It walks each side's folders itself, reading their `.gitignore` files with its own parser, and diffs files with its own patience diff, so it needs no git and compares the working tree as it stands.

## Install

You need Go 1.21 or later, which fetches the release `go.mod` names on first build.

1. Run `go install github.com/whaaaley/parity@latest` from anywhere, or `go install .` from a clone's root.

## Usage

Run each from the project's root, with any flag before any path.
`parity check` runs every comparison, under its name when there are several, skipping one a given path does not touch, and fails when any does; `diff`, `answer` and `forget` work on one, named with `--against` unless the config holds only one.

- `parity check [--all] [<path>...]` lists every finding but the explained ones, and exits 1 while anything is unexplained, missing, extra or stale, or a pattern has no instance; `--all` adds the explained ones, and paths or globs narrow the check to them, a path touching a pattern keeping all of that pattern's findings.
- `parity diff [--against <comparison>] <path>` prints a literal file's hunks with their ids, answers, behaviors and notes, which `check` never prints, a pattern's template file as the blocks and whole files each instance lacks, each with its answer, an instance's file as the blocks it lacks, a file only an instance holds as that instance's own, or a one-sided file whole with its answer, a binary one as its size, and says when a file does not differ.
- `parity answer <key> [<id>] [--against <comparison>] [--instance <name>...] --verdict project|reference|align --why <reason> [--behavior <text>] [--notes <text>]` records an answer for a literal file's hunk, a pattern's block or whole template file, or a file only one side holds, named by its path or covered by a glob, a `project` verdict refused unless `--behavior` names the product behavior aligning the two would change; answering again replaces the general answer, an answer naming instances takes them out of any other answer naming them, and a key or id matching no current finding, or an `--instance` naming no current instance, is refused.
- `parity forget <key> [<id>] [--against <comparison>] [--instance <name>...]` removes the answers under a key and id, or only the named instances from them, which clears a stale answer, including one left by a pattern since removed from the config; `parity forget --against <comparison>` with no key clears every answer of a comparison the config no longer names, which `check` reports as stale until then, and exits 2 when nothing it names is recorded.
- `parity coverage [--against <comparison>]` lists every project file with no counterpart in any comparison, under why it has none: not included, excluded, project only, or an instance's own file, and `parity check` ends with the share of project files that have one.

Every command but `coverage` ends its output with a guidance block for the agent reading it, after one blank line: a `hint:` line on what to know for the state the output leaves, `skill: read the parity skill before acting on this output`, a `don't:` line for each mistake that state invites, and a `next:` line naming the one step to take, each line present only where the state calls for it.
A refusal prints its block on standard error after its reason, and every other block goes to standard output after the command's own output.
`check` with nothing outstanding prints only `every difference is explained` and its coverage line, and `coverage` prints no block, since its listing is the work.

`check` takes the first state below that any comparison's output holds, and within that state the first comparison in name order, and words a `diff`, `answer` or `forget` it names with `--against <comparison>` when the config names several comparisons:

| state | lines after `skill:` |
| --- | --- |
| a comparison the config no longer names | `next: run parity forget --against <comparison>` |
| unexplained, missing or extra findings | `hint: each finding asks which side holds the better design; a project answer needs the product behavior aligning would change`, then `don't: answer project on a difference no product behavior needs`, then `next: run parity diff <path>, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next` |
| a stale answer | `hint: a stale answer names a difference that changed or is gone, so its reason may no longer hold`, then `next: run parity forget <key> [<id>]` |
| a pattern with no instance | `next: list the pattern's instances in tools.config.json, or fix its to or exclude` |
| to-align work | `next: align <key> [<id>] to the better design` |
| only to-adopt work | `hint: to-adopt work is finished in the template, whose own loop takes the project's version, after which this answer goes stale and is forgotten`, then `next: check the template's to-do list holds <key> [<id>], then stop` |

The `next:` line names the first finding of the first section holding that state, in the report's order; `<path>` is a literal finding's path or a pattern finding's template file under the pattern's `from` folder, followed by ` for <key>` where the key differs from it, and `<key>` is the finding's key as `answer` and `forget` take it.
The `hint:` line sits before `skill:`, so the block reads hint, skill, don't, next.

The other commands print:

| command and state | lines after `skill:` |
| --- | --- |
| `diff` that succeeds | `hint: a difference the code can remove is removed, not answered; where the files cannot show which side is better, ask the maintainer`, then `next: align the two sides, or propose a verdict with its reason, or put the question to the maintainer with both sides` |
| `answer` or `forget` that succeeds | `next: run parity check` |
| `answer` refusing a `project` verdict with no `--behavior` | `don't: edit parity.answers.json by hand to get past a refusal`, then `next: run parity answer again with --behavior naming the product behavior aligning would change, or align the two sides` |
| `check` or `diff` refusing a path no comparison holds | `don't: edit parity.answers.json by hand to get past a refusal`, then `next: run parity coverage` |
| any other refusal | `don't: edit parity.answers.json by hand to get past a refusal` |

A literal file's key is its project path, taking a hunk's id, or with no id covering a file only one side holds, as does a glob; a pattern's is its name and template file joined by a colon, as `domain:notes.router.ts`.
Bad usage, an unreadable or invalid config, a reference folder that does not exist or a path no comparison holds, for `check`, or that neither side of the named comparison holds and no listed instance lies under or holds, for `diff`, exits 2.
A `reference` that is a file rather than a folder exits 2 as well.
A config is invalid when its `parity` section names no comparison, names one with anything but lowercase letters, digits and dashes, or a comparison lacks `reference`, `include` or `secrets`, holds a malformed glob, holds an unknown key, swaps two template files onto one project path, has two patterns whose folders before `{name}` are the same or nested, has two `files` keys naming one template file, has a `to` starting with `{name}`, has a `from` folder holding no template file, leaves a pattern's instances no file after `include` and `exclude`, has a `from` folder or `plurals` value whose name holds no letter or digit, or meets an instance folder whose name holds no letter or digit.

A first run settles the differences in this order:

1. Run `parity check`, then add a swap for each name the project renamed, a pattern for each folder the project repeats, and a glob answer for each folder only one side holds, which clears most of a first run.
2. Run `parity diff <path>` for each remaining finding and decide its verdict.
3. Record each with `parity answer`, or change the file to match, then run `parity check` again until it exits 0.

## What it does

The `parity` section of the project's `tools.config.json` holds one or more comparisons, each keyed by a name of lowercase letters, digits and dashes and comparing the project with one template, for example:

```json
{
  "parity": {
    "blueprint": {
      "reference": "../blueprint",
      "swaps": [{ "from": "blueprint", "to": "starkeep" }, { "from": "Blueprint", "to": "Starkeep" }],
      "include": ["**"],
      "exclude": ["**/node_modules/**", "**/pnpm-lock.yaml", "**/migrations/**/*.sql", "tools.config.json", "parity.answers.json"],
      "secrets": [".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"],
      "patterns": [{
        "name": "domain",
        "from": "services/api/src/domains/notes",
        "to": "services/api/src/domains/{name}",
        "swaps": [{ "from": "notes", "to": "{names}" }, { "from": "Notes", "to": "{Names}" }, { "from": "note", "to": "{name}" }, { "from": "Note", "to": "{Name}" }],
        "paths": [{ "from": "notes", "to": "{name}" }]
      }]
    },
    "crush": { "reference": "../crush", "include": [".github/**", "scripts/**", "LICENSE"], "secrets": [] }
  }
}
```

- Each comparison is checked on its own, with its own answers, so a project can follow a template for its code and a sibling tool for its CI.
- `reference` is the template's root, relative to the project.
- `swaps` lists the names swapped in the template's paths and contents before comparing, in one pass, each where it stands as a word, so `blueprint` and `noteId` swap and `myblueprint` does not; the first listed wins where two overlap, so list a longer spelling first.
- `include` and `exclude` are globs matched against project paths, in which `**` matches any number of folders; nothing is excluded unless listed, so a project names its lockfiles, generated files and its own parity files here.
- `secrets` lists, in `.gitignore` syntax, the files never read or printed whatever the ignore files say, with `!` keeping a file such as an `.example`; it is required, `[]` stating there are none, so a config that forgets it is refused rather than reading a secret.
- `.git` and any folder holding its own `.git`, which is another repository, are always skipped, and a symlink is compared by its target as `link:<target>`, never followed, a `.gitignore` that is one, or that `secrets` names, never read.

Files outside every pattern are literal files, paired by path through the swaps and diffed line by line.
Each run of changed lines is a hunk, whose id is a hash of both sides, so a later change to either side asks it again.

A pattern pairs one example folder in the template with every project folder that repeats it:

- `from` is the example folder and `to` the project's folders, with one `{name}` segment below a folder; each project folder matching `to` is an instance, except one the template also has by name, which pairs by path, and those the pattern's `exclude` globs name, which leave the check entirely.
- `{name}`, `{Name}` and `{NAME}` stand for an instance's folder name in camelCase, PascalCase and upper snake case, its words split at dashes, underscores and a capital after a lowercase letter, an all-caps first word lowering whole for camelCase, and `{names}` and `{Names}` for its plural, the name with an `s` unless the pattern's `plurals` map names it.
- `paths` swaps apply to file paths before the pattern's swaps, for a template whose file names spell a name differently from its contents.
- `instances` names instances outright, so a project that has none yet lists every template file as missing and is built out from it, `files` pairs a template file with one kept under another path, as `{ "edges/{name}.db.ts": "{name}.db.ts" }`, and a file only an instance holds is its own and never extra.

A pattern's template file is cut into fixed blocks at blank lines, and long declarations at the statements inside them, never at a closing bracket.
A block an instance holds as one run of lines anywhere in its file is present; otherwise the patience diff decides which of its lines the instance holds, a blank line or the missing-newline marker never counting as lacking, and the check lists each block once with every instance lacking it, a block repeated in one file keyed by which copy it is, so each copy is its own question.

A project file is covered when a comparison pairs it with a template file, literally or as an instance's counterpart, so coverage counts the share of the project parity checks against a template; it never changes the exit code, and an excluded lockfile keeps it below 100%, which it can approach but rarely reach.

Each difference is one of:

- **Explained:** its answer's verdict is `project`, keeping the project's version.
- **To align:** its answer's verdict is `align`, so the two should be changed to match on the better design, in the project, the template or both.
- **To adopt:** its answer's verdict is `reference`, so the template should take the project's version.
- **Unexplained:** a hunk or lacking block no answer matches.
- **Missing:** only the template holds the file, or an instance lacks a pattern's template file.
- **Extra:** only the project holds the file, outside every instance.
- **Stale:** an answer whose hunk or block is gone, that names an instance that is gone, or a one-sided answer, by exact path or glob, matching nothing.

An answer's `why` is one line of at most 160 characters, and its optional `notes` hold up to 2,048 characters.
A `project` answer also holds `behavior`, one line of at most 160 characters naming the product behavior aligning the two would change, which `parity answer` refuses to leave out, and an answer of any other verdict holds none; a `parity.answers.json` breaking either rule is refused, and `parity diff` prints the behavior under the answer's reason.
An answer to a pattern's block records what each instance lacked, so an instance whose lacking lines change, or a new instance, is asked again, and an answer naming instances with `--instance` wins over one naming none, with no fallback to it once the instance's lacking lines change.
A `parity.answers.json` holding two answers for one block that name no instance, or the same instance, is refused, which `parity answer` never writes.

`parity answer` writes `parity.answers.json` at the project's root, each comparison's answers under its name, literal answers under `files` by project path and pattern answers under `patterns` by pattern and template file, each then by id, the empty id holding a one-sided file's or a whole template file's answer:

```json
{
  "blueprint": {
    "files": {
      "vite.config.ts": {
        "8b1e04c2aa90": [{ "why": "Starkeep runs a search database", "verdict": "project", "behavior": "Starkeep searches saved pages, which the template cannot" }]
      },
      "copier.yml": {
        "": [{ "why": "Starkeep renders no template", "verdict": "project", "behavior": "Starkeep is built by hand, never rendered from a template" }]
      }
    },
    "patterns": {
      "domain": {
        "notes.router.ts": {
          "3f9a2c1e0b7d": [
            { "why": "Each domain defines its own procedures", "verdict": "project", "behavior": "Each domain serves different records to its own screens", "lacking": { "bookmark": "5c01d2e9a4b3", "tag": "5c01d2e9a4b3" }, "notes": "Reviewed blind; both agreed." },
            { "why": "Billing takes the template's list procedure", "verdict": "align", "instances": ["billing"], "lacking": { "billing": "5c01d2e9a4b3" } }
          ]
        }
      }
    }
  }
}
```

## Trust

parity keeps what decided each verdict honest in three parts: it signs the records it keeps, pins each answer and each comparison's config, and asks the user, through requests they settle with `parity decide`, about any change made outside its own commands.
parity needs no other tool for any of it.
An agent runs as the user's own account, so these make a hand edit evident and stopped, never impossible.

### Sign

- parity keeps its state in `$XDG_STATE_HOME/parity/<project>/`, or `$HOME/.local/state/parity/<project>/` when `XDG_STATE_HOME` is unset, where `<project>` is the project's absolute path with its leading `/` dropped, outside the project.
- The folder holds `secret`, 32 random bytes in hex that parity writes once, readable by the user alone, and `state.json`, which holds the pins and is signed with HMAC-SHA256 under that secret.
- With neither variable set, or the folder unwritable, every command exits 2 naming the folder and writes nothing.
- A `state.json` whose signature fails exits 2 with `parity state for <project> was changed outside parity`, and parity rebuilds nothing from it.

### Pin

- The state pins, per comparison, its section of `tools.config.json` and each answer list in `parity.answers.json`, as each was when a parity command last wrote it, every value written as JSON with sorted keys and no spaces.
- An answer list is pinned under its entry, `<key> <id>` with the id dropped for a key answered with no id, and a pattern's entry naming its key as `<pattern>:<template file>`.
- `parity answer` and `parity forget` pin what they write, and `parity forget --against <comparison>` drops that comparison's pins, so recording a verdict never waits on the user.
- Each comparison also pins the files its walk reads on both sides, after `.gitignore` files and `secrets`, under the entry `files <comparison>`; a pinned path the walk no longer reads while the file still exists, with the comparison's config section unchanged, as when a `.gitignore` line hides it, refuses with exit 2 as `<comparison>: <n> files stopped being compared outside parity`, and a file deleted or added, a rename included, raises nothing and is re-pinned silently.
- parity never pins on trust: a project whose state folder holds no `secret`, or a `secret` with no `state.json` beside it, pins nothing, exits 2 with `parity state for <project> is not pinned yet`, writing the `secret` when it is missing, and raises one request of kind `unpinned`, whose Accept pins the config and answers as they stand, so neither a first run nor a deleted state folder pins an edited answer unseen.
- Every other command compares the config and answers with their pins first and refuses with exit 2 on any change made another way, naming the file and entry, as `parity.answers.json: answer a.ts 3f9a2c1e0b7d changed outside parity answer`, `added outside parity answer` or `removed outside parity answer`, and `tools.config.json: comparison blueprint changed outside parity`, a comparison added or removed reading the same way.
- The refusal names the first changed entry, comparisons in name order and each comparison's config before its answers, and ends with `next: wait for the user's decision on request <id>`; putting the entry back as pinned clears it with nothing to press.

### Request

- Each changed entry gets one request in the state folder, `$XDG_STATE_HOME/parity/<project>/requests/<id>.key`, one line of 32 random hex digits, then `<id>.toml` beside it, each written to a temporary name and renamed into place.
- `<id>.toml` holds `tool = "parity"`, `project`, the project's absolute path, `kind`, `answer-changed`, `config-changed`, `files-hidden` or `unpinned`, `title`, the refusal's first line, `detail`, the pinned value and the current one, for a config change the project files the pinned section compares and the current one does not, for `files-hidden` every hidden path, quoted where it does not print, and for `unpinned` every entry it would pin, and `binding`, the SHA-256 of the kind, the entry and its current value, the entry of an `unpinned` request being the whole set of entries.
- The state keeps each request's id, binding and the SHA-256 of its key, so the key file is the key's only copy.
- A request whose entry changes again is replaced under a new id and key, and one whose entry is put back is removed.
- Every command repairs requests first: it reissues under a new id a request whose key is missing or does not hash to its record, removes a key with no request, and removes a request its decided records already hold.
- The user settles a request by running `parity decide <id> accept|reject --key <k>` from the project's root, `<k>` being the line in `<id>.key`.
- A front end may list requests from that folder and run the same command for the user, as any caller would; parity needs none.

### `parity decide`

- `parity decide <id> accept|reject --key <k>` answers request `<id>`, run by the user or a front end acting for them; an agent never runs it.
- It takes parity's lock on the state folder, so two decisions never both act, and exits 2 with `that key is not request <id>'s` for a key that does not hash to the request's record and `request <id> is stale: a newer request replaces it` for a binding that no longer matches, changing nothing either way.
- It reads an optional code from standard input, one line of hex digits of at most 128 bytes that a front end may pass, empty when none is given, and exits 2 with `the code on standard input must be hex digits` for any other, deciding nothing, then writes the decision as a signed record, `$XDG_STATE_HOME/parity/<project>/decided/<id>.toml`, holding `window`, that code, before acting, then acts once, writing the decision's id into `state.json` with its effect, removes both request files, and prints `accepted <entry>` or `rejected <entry>`.
- Accept pins the entry's current value, an accepted config change re-pinning that comparison's files as well, so a `secrets` change never asks twice; Reject pins nothing and records the rejected binding in `state.json`, and the entry keeps refusing, with `next: put <entry> back as pinned`, until it is put back, raising no new request for that same value until the entry is pinned to another, which forgets the rejection.
- A command that finds a decided record whose id `state.json` lacks finishes it: an accepted one pins the entry's current value when its binding still matches, a rejected one records its binding as refused, and either is otherwise marked done without acting, so a crash between the record and its effect never loses or repeats a decision.

### Detection and prevention

- The agent runs as the user, so no key file, keyring or socket keeps a key from it; a front end that passes a code can match each decided record's `window` against the codes it issued and mark any decision it never made, and parity gives the code no other meaning.
- The agent's own harness is what stops it: deny agents reading `$XDG_STATE_HOME/parity/*/requests/*.key`, and `~/.local/state/parity/*/requests/*.key` where `XDG_STATE_HOME` is unset, and running `parity decide`, as in Claude Code's `permissions.deny`, rules the user adds and parity never writes.

## Prior art

- [Copier](https://github.com/copier-org/copier) renders a project from a template and merges the template's later changes into it, but cannot say how a project already differs from its source or why, which is the question parity answers.
- [konsistent](https://github.com/vercel-labs/konsistent) checks that a codebase follows declared structural conventions, such as which files a folder must hold; parity instead compares a project with its template or reference application and records why each difference stands.

## Project structure

- `main.go`: The binary, handing its arguments to `cli.Run`.
- `src/`: One Go package per domain, each importing only those before it: `names`, `files`, `config`, `diff`, `pairs`, `trust`, `answers`, `check`, `report` and `cli`, each with its tests beside it, and `testtree`, the fixtures the tests share.
- `.github/workflows/check.yaml`: The checks below, run on every pull request and before each release.
- `.github/workflows/release.yaml` and `scripts/ci/create-release.sh`: On every push to main, the checks, then a GitHub release tagged `v0.1.<run>`, the semver tag `go install github.com/whaaaley/parity@latest` resolves.
- `tools.config.json` and `parity.answers.json`: parity checking its own CI, scripts and license against crush, with the reasons each difference stands.

## Testing instructions

- `scripts/check lint` runs the format and vet checks below and `scripts/check test` the tests.
- `gofmt -l .` at the root lists any file that needs formatting, and prints nothing when all are formatted.
- `go vet ./...` at the root checks the code.
- `go test ./...` at the root runs the tests, each laying out its own temporary folders.

## Code style

Load the skill for each kind of change:

- `go` for any Go code.
- `tools` for a command, flag or config setting.
- `test` for a test.
- `write-docs` for this README.

## Unsupported

Nothing has been proposed and declined yet.

## Common issues

Nothing has been proposed and declined yet.

## Contributing

1. Clone parity, whose Go toolchain fetches its module on the first build.
2. Run the checks in Testing instructions before each commit.
3. Write the commit message as a Conventional Commits subject.

A pull request runs `.github/workflows/check.yaml`, and each push to `main` runs `.github/workflows/release.yaml`, which tags a release `v0.1.<run>` once those checks pass.

## License

MIT, copyright Dustin Dowell. See [LICENSE](LICENSE).
