# parity reference

The full config, comparison, answer and trust behavior. [README.md](README.md) covers what parity is, how to install it, and a first run.

## Keys

Commands name a difference by its key.
A literal file's key is its project path; add a hunk's id to name one hunk, or leave the id off to answer a file only one side has, which a glob can also do.
A pattern's key is the pattern name and template file joined by a colon, such as `domain:notes.router.ts`.

## Exit codes and refusals

Every command exits 2 on bad usage, an unreadable or invalid config, or a `reference` that does not exist or is a file rather than a folder, except that `check --skip-missing` skips a comparison whose `reference` does not exist.
`check` also exits 2 for a path no comparison includes, and `diff` for a path neither side of its comparison holds and no listed instance covers.

A config is invalid when:

- it lacks `version = 1`, holds a top-level key other than `version` and `comparison`, or names no comparison, or names one that does not start with a lowercase letter or digit, or holds anything but lowercase letters, digits and dashes;
- a comparison lacks `reference`, `include` or `secrets`, holds an unknown key or a malformed glob, or swaps two template files onto one project path;
- two patterns have the same or nested folders before `{name}`, two `files` keys name one template file, or a `to` starts with `{name}`;
- a `from` folder holds no template file, or a pattern's instances keep no file after `include` and `exclude`;
- a `from` folder, a `plurals` value or an instance folder has a name with no letter or digit.

## Guidance for agents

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

## Configuration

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

## Literal files

A file outside every pattern is a literal file.
A literal file is paired with the template file at the same path, after swaps, and compared line by line.
Each run of changed lines is a hunk.
A hunk's id is a hash of both sides, so a later change to either side makes parity ask about it again.

## How files are compared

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

## Patterns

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

## Coverage

A project file is covered when a comparison pairs it with a template file, directly or as an instance's counterpart.
Coverage is the share of project files that are covered.
Coverage never changes the exit code.
Excluded files such as lockfiles keep it below 100%, so treat it as something to raise, not a gate.

## Kinds of difference

Each difference is one of:

- **Explained:** its answer's verdict is `project`, so the project keeps its version.
- **To align:** its answer's verdict is `align`, so the two should be changed to match the better design, in the project, the template or both.
- **To adopt:** its answer's verdict is `reference`, so the template should take the project's version.
- **Unexplained:** a hunk or lacking block with no answer.
- **Missing:** only the template has the file, or an instance lacks one of the pattern's template files.
- **Extra:** only the project has the file, outside every instance.
- **Stale:** an answer whose hunk or block is gone, that names an instance that is gone, or a one-sided answer, by exact path or glob, that matches nothing.

## Answers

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

## Where parity keeps its state

parity keeps its state outside the project, in `$XDG_STATE_HOME/parity/<project>/`, or `$HOME/.local/state/parity/<project>/` when `XDG_STATE_HOME` is unset.
`<project>` is the project's absolute path without its leading `/`.

The folder holds `decided/` for the decision records and three files:

- `lock`: held while a command runs, so two runs never write the state at once.
- `secret`: 32 random bytes in hex, written once and readable only by the user.
- `state.json`: what parity remembers, signed with HMAC-SHA256 using that secret.

If neither variable is set, or the folder cannot be written, every command exits 2 naming the folder and writes nothing.
If `state.json` fails its signature check, every command exits 2 with `parity state for <project> was changed outside parity`, and parity rebuilds nothing from it.

## What parity remembers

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

## When parity refuses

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

## Requests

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

## Unlocking a request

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

## Keeping agents out

An agent runs as the user, so no key file, keyring or socket can keep a key from it.
Two things help:

- A front end that passes a code can compare each decision record's `window` with the codes it issued, and flag any decision it did not make.
  parity gives the code no other meaning.
- The agent's own harness can stop it.
  Deny agents reading `$XDG_STATE_HOME/saga/unlock/*/*/*.key` (or `~/.local/state/saga/unlock/*/*/*.key` when `XDG_STATE_HOME` is unset), which covers every tool's request keys, and running `parity unlock`, for example in Claude Code's `permissions.deny`.
  The user adds these rules; parity never writes them.
