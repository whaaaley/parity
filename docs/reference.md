# Parity reference

[Back to the README](../README.md)

The full config, comparison and answer behavior.

## Keys

Commands name a difference by its key.
A literal file's key is its project path; add a hunk's id to name one hunk, or leave the id off to answer a file only one side has, which a glob can also do.
A pattern's key is the pattern name and template file joined by a colon, such as `domain:notes.router.ts`.

## Exit codes and refusals

Every command exits 2 on bad usage, an unreadable or invalid config, or a `reference` that does not exist or is a file rather than a folder, except that `check --skip-missing` skips a comparison whose `reference` does not exist.
`check` also exits 2 for a path no comparison includes, and `diff` for a path its comparison does not compare: one neither side holds and no instance lacks, or one the config or a pattern's exclude leaves out.
A file of an instance's own is the exception: `diff` says it is never compared, and exits 0.

A config is invalid when:

- `.parity/_shared.toml` is missing, lacks `version = 1`, or holds a key other than `version`, `include` and `secrets`;
- the folder holds no comparison, or a `.toml` file whose name does not start with a lowercase letter or digit, or holds anything but lowercase letters, digits and dashes;
- a comparison lacks `reference`, gets no `include` or `secrets` from its own file or the shared one, holds an unknown key, `version` included, or a malformed glob, swaps two template files onto one project path, or lists a swap that one listed before it always wins over;
- an `include` or `exclude` entry, a pattern's `exclude` entry, its `from`, its `to`, or either side of a `files` entry, with its key filled by the `from` folder's names and its value by each listed instance's, is empty, opens with `./` or `/`, ends with `/`, or holds a `.` or `..` segment or `//`, since no path is written so and it would match nothing;
- a pattern's `instances` entry or `plurals` key is not the name of one folder;
- swaps or a pattern turn a template file's path into one no file can be, such as `a//b.ts`, when the two sides are paired;
- a comparison's own `secrets` hold a `!` entry, which only `_shared.toml` may;
- two patterns have the same or nested folders before `{name}`, two `files` keys name one template file, or a `to` starts with `{name}`;
- a `from` folder holds no template file, or a pattern's instances keep no file after `include` and `exclude`;
- a `from` folder, a `plurals` key or value, an `instances` entry or an instance folder has a name with no ASCII letter or digit;
- a path a comparison holds, on either side, has a control character such as a line break, or is not UTF-8, since it could forge a line of the output or not be kept in an answers file.

Keys are read only as they are spelled here, so `Secrets` is an unknown key, never a second `secrets`.
A refusal about a config or answers file opens with that file's path, such as `.parity/crush.toml`.

## Guidance for agents

Every command except a successful `coverage`, `--version`, and a `check` with nothing left, ends its output with a short guidance block for the agent reading it; a refusal from any command, `coverage` included, prints one too.
After one blank line it prints, in this order, only the lines the situation calls for:

- `hint:` what to know about the state the output leaves;
- `skill: read the parity skill before acting on this output`;
- `next:` the one step to take.

The block never names a step to avoid, since naming a forbidden shortcut puts it in the agent's context and can tempt the agent to take it.

A refusal prints its block on standard error after the reason.
Every other block goes to standard output after the command's own output.
When nothing is left, `check` prints only `every difference is explained` and its coverage line.
A successful `coverage` prints no block, since its listing is the work.

`check` picks the first state in this table that any comparison is in, and within it the first comparison by name.
When the config has several comparisons, a `diff`, `answer` or `forget` it suggests carries `--against <comparison>`.

| state | guidance lines |
| --- | --- |
| a comparison the config no longer names | `next: run parity forget --against <comparison>` |
| unexplained, missing or extra findings | `hint: each finding asks which side holds the better design; a project answer needs the product behavior aligning would change`, then `next: run parity diff <path>, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next` |
| a stale answer | `hint: a stale answer names a difference that changed or is gone, so its reason may no longer hold`, then `next: run parity forget <key> [<id>]` |
| a pattern with no instance | `next: list the pattern's instances in .parity/<comparison>.toml, or fix its to or exclude` |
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

Each project sets parity up in a `.parity/` folder at its root:

- `_shared.toml` opens with `version = 1` and holds the `include` and `secrets` every comparison starts from.
- `<name>.toml` is one comparison of the project with one template, named by the file with lowercase letters, digits and dashes.
- `<name>.answers.toml` holds that comparison's answers, which `parity answer` and `parity forget` write.

Parity reads only this folder, and passes over anything in it that is not a `.toml` file.
For example, `.parity/_shared.toml`:

```toml
version = 1
include = ["**"]
secrets = [".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"]
```

`.parity/blueprint.toml`, which takes the shared `include` and `secrets` as they are:

```toml
reference = "../blueprint"
swaps = [{ from = "blueprint", to = "starkeep" }, { from = "Blueprint", to = "Starkeep" }]
exclude = ["**/node_modules/**", "**/pnpm-lock.yaml", "**/migrations/**/*.sql", ".parity/**"]

[[patterns]]
name = "domain"
from = "services/api/src/domains/notes"
to = "services/api/src/domains/{name}"
swaps = [{ from = "notes", to = "{names}" }, { from = "Notes", to = "{Names}" }, { from = "note", to = "{name}" }, { from = "Note", to = "{Name}" }]
paths = [{ from = "notes", to = "{name}" }]
```

`.parity/crush.toml`, which compares less and hides one file more:

```toml
reference = "../crush"
include = [".github/**", "scripts/**", "LICENSE"]
secrets = ["deploy.key"]
```

Each comparison is checked on its own and keeps its own answers, so a project can follow one template for its code and a sibling tool for its CI.

- `reference` is the template's root folder, relative to the project, and may be a symlink to it.
- `swaps` renames the template's names to the project's before comparing, in both paths and contents.
  A name is swapped only where it stands as a whole word, so `blueprint` and `noteId` are swapped but `myblueprint` is not.
  Swaps apply in one pass from left to right, so where two overlap the one starting first wins, and of two starting at the same place the first listed wins, so list longer spellings first.
- `include` and `exclude` are globs matched against project paths, where `**` matches any number of folders.
  Each segment takes Go's `path.Match` syntax, so `[^a]` negates a class, and `services/**` matches `services` itself too.
  A comparison's own `include` replaces the shared one whole, and `exclude` is set only in a comparison's file.
  Nothing is excluded unless listed, so list the project's lockfiles, generated files and its own `.parity/` folder here.
- `secrets` lists files parity must never read or print, in `.gitignore` syntax, whatever the ignore files say.
  A comparison's own `secrets` are added to the shared ones.
  `!` keeps a file, such as an `.example`, and is allowed only in `_shared.toml`, so a comparison can only hide more.
  Both `secrets` and `.gitignore` files match as git does: `[!a]` or `[^a]` negates a class, `[[:digit:]]` and the other POSIX classes work, and `logs/**` matches everything inside `logs` but not `logs` itself.
  A malformed entry in `secrets`, such as one whose `[` never closes or one holding a line break, is refused.
  `secrets` is required in one of the two files; write `[]` if there are none, so a config that forgets it is refused instead of reading a secret.

Parity always skips `.git`, and any folder holding its own `.git`, since that is another repository.
A symlink is compared by its target, as `link:<target>`, and never followed.
On Windows, the target's backslashes are written as forward slashes.
A `.gitignore` that is a symlink, or that `secrets` names, is never read.
Any other `.gitignore` that cannot be read is refused with exit 2, since without its rules parity would compare files the project hides.
A named pipe, socket or device is passed over, as git does, so no command waits on one.
One standing in for a config or answers file in `.parity/`, or linked to from there, is refused instead, since passing it over would hide a comparison or its answers.

## Literal files

A file outside every pattern is a literal file.
A literal file is paired with the template file at the same path, after swaps, and compared line by line.
Each run of changed lines is a hunk.
A hunk's id is a hash of both sides, so a later change to either side makes parity ask about it again.
A file only one side marks executable has one more hunk saying which side does, even where the text is the same, since git runs no hook that is not executable.
Only the owner's bit counts, as in git, and Windows, symlinks and a pattern's files have none compared.

## How files are compared

Parity compares two files line by line with a patience diff.
The patience diff is used both to cut a literal file into hunks and to tell which lines of a pattern block an instance has.

1. Lines both files share at the start and the end are set aside.
2. Among the lines that appear exactly once in each file, the longest run that appears in the same order on both sides becomes the anchors, and the diff repeats between each pair of anchors.
   A unique line that is out of order on one side is not an anchor.
3. Where no such unique line remains, it falls back to a longest common subsequence, breaking ties toward the earliest line.
4. A region with no unique line that is larger than `lcsLimit` in `src/diff/diff.go` on either side becomes a single hunk.
5. Anchoring in one diff may read at most `anchorBudget` times the two files' lines in all, in `src/diff/diff.go`.
   A region met once that is spent is treated as having no unique line, by step 3 or 4, so a diff that needs more anchoring than that ends with coarser hunks rather than taking seconds.
   Lines repeated so that each step finds one anchor need that much.

A plain longest-common-subsequence diff can line up repeated lines such as `}` differently after an unrelated edit elsewhere, which changes where a hunk starts and ends.
A hunk's id is a hash of its changed lines, not their position, so a changed boundary changes the id and asks its answer again.
Anchoring on unique lines makes such shifts less likely, which helps answers survive edits elsewhere in the file.

Lines are compared byte for byte, including carriage returns.
`parity diff` prints a carriage return that ends a line as `^M`, so two lines that differ only in their line ending look different.
A file without a final newline ends with a marker line, so line endings and a missing final newline show up as differences.

The diff is not configurable.
Unlike git, parity has no choice of algorithm and no option to ignore whitespace or blank lines.

## Patterns

A pattern handles a folder the template has once and the project repeats, such as one example domain in the template and many domains in the project.

- `from` is the template's example folder.
  `to` is the path of the project's folders, with one `{name}` segment below a folder.
  That segment must be the first `{name}` in `to`; a `{name}` inside a later segment, as in `src/{name}/x{name}`, is literal text.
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
A file no comparison holds may still have a name that holds a control character or is not UTF-8, and `parity coverage` prints it in quotes, with Go's escapes.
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
An answers file that breaks either rule is refused.
`parity answer` refuses a path or a text that is not UTF-8, which the file could not be read back with, and leaves the file as it was.
`parity diff` prints the behavior under the answer's reason.

An answer to a pattern's block records what each instance lacked.
If an instance's lacking lines change, or a new instance appears, parity asks again for that instance.
An answer naming instances with `--instance` wins over one naming none, and does not fall back to it once the instance's lacking lines change.
An answers file with two answers for one block that both name no instance, or that name the same instance, is refused; `parity answer` never writes one.

An answer's key, and a path given to `parity check`, is a glob only when it holds `*` or `?`.
Brackets alone are part of the name, so `app/[id]/page.ts` is that one file and never `app/i/page.ts`; in a glob they are a class, so write `app/\[id\]/*` for the files in that folder.

`parity answer` writes the comparison's own `.parity/<name>.answers.toml`.
Several `parity answer` and `parity forget` commands can run at once: each waits its turn on one lock for the whole folder, so every answer reported is kept.
The file is replaced whole, through a copy named `.<name>.answers.toml.tmp` beside it, so a `parity check` running beside them never reads half of it, and the next write clears a copy a killed command left.
Where that path is a symlink, or is itself the file the answers file links to, the write is refused and nothing is changed.
On Solaris, illumos and AIX, where Go has no file lock to wait on, run them one at a time.
An answers file with no comparison of its name is stale, and `parity check` reports it until `parity forget --against <name>` removes it or the comparison returns.

Literal answers sit under `files` by project path, and pattern answers under `patterns` by pattern and template file.
The file holds no version, which `_shared.toml` states for the whole folder.
Parity writes the file with its keys sorted, so the same answers always write the same bytes, and gives each parent table its own header line, as below.
Each is then keyed by id, with the id `file` holding the answer for a one-sided file or a whole template file, which no hunk or block id can equal, since those are twelve hex digits:

```toml
[files]
[files."copier.yml"]

[[files."copier.yml".file]]
why = "Starkeep renders no template"
verdict = "project"
behavior = "Starkeep is built by hand, never rendered from a template"
[files."vite.config.ts"]

[[files."vite.config.ts".8b1e04c2aa90]]
why = "Starkeep runs a search database"
verdict = "project"
behavior = "Starkeep searches saved pages, which the template cannot"

[patterns]
[patterns.domain]
[patterns.domain."notes.router.ts"]

[[patterns.domain."notes.router.ts".3f9a2c1e0b7d]]
why = "Each domain defines its own procedures"
verdict = "project"
behavior = "Each domain serves different records to its own screens"
notes = "The reviewer confirmed the behavior."
[patterns.domain."notes.router.ts".3f9a2c1e0b7d.lacking]
bookmark = "5c01d2e9a4b3"
tag = "5c01d2e9a4b3"

[[patterns.domain."notes.router.ts".3f9a2c1e0b7d]]
why = "Billing takes the template's list procedure"
verdict = "align"
instances = ["billing"]
[patterns.domain."notes.router.ts".3f9a2c1e0b7d.lacking]
billing = "5c01d2e9a4b3"
```
