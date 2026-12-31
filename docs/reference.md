# Reference

[Start here](start.md)

Look things up here. To learn how to do something, see the pages listed in [Start here](start.md#what-next).

- [Commands](#commands), with [answer](#parity-answer) and [forget](#parity-forget)
- [What parity check lists](#what-parity-check-lists)
- [The .parity folder](#the-parity-folder)
- [A comparison's file](#a-comparisons-file), with [the least share](#the-least-share)
- [Patterns](#patterns)
- [Files never compared](#files-never-compared)
- [Answers](#answers)
- [Exit codes and refusals](#exit-codes-and-refusals)
- [Guidance for agents](#guidance-for-agents)

## Commands

Run them in the project's root, which holds `.parity/`.

| Command | Does |
| --- | --- |
| `parity check [<path>...]` | lists the differences, of all files or of some |
| `parity diff <path>` | shows the changed lines, their ids and their answers |
| `parity answer <key> [<id>] …` | records an answer |
| `parity forget <key> [<id>]` | removes one |
| `parity coverage` | lists the files with no counterpart, and why; also [each file's share](#the-least-share) |
| `parity --version` | prints the version |
| `parity help` | prints how each command is written |

- `check --all` also lists what is answered `project`.
- `check --skip-missing` passes over a template whose folder doesn't exist, and says so.
- `--against <name>` picks one comparison. `diff`, `answer` and `forget` need it when there are several.
- In `check`, `diff` and `coverage`, flags come before paths. In `answer` and `forget`, they come last.
- A path in `check` may hold `*` or `?`. One inside a pattern checks that whole pattern.

`diff` first says how much is alike: `66% of both sides' lines` counts the equal lines on both sides, out of all lines. A file only one side has is shown whole, or as its size when it's binary. A file that only one of a pattern's folders has is never compared, and `diff` says so.

## `parity answer`

```sh
parity answer <key> [<id>] --verdict project|reference|align --why <reason>
```

| Flag | Gives |
| --- | --- |
| `--why` | the reason, on one line of at most 160 characters |
| `--behavior` | what the product would do differently, just as long; needed for `project`, and only there |
| `--notes` | more, up to 2,048 characters |
| `--instance <name>` | a folder of the pattern this holds for; may be repeated |
| `--every-hunk` | the same answer for every open difference in one file, in place of an id |

A key is the name `parity check` prints:

| Key | Names |
| --- | --- |
| `scripts/check` with an id | one difference in a file |
| `scripts/check` alone | a file only one side has |
| `'lib/**'` | all such files there |
| `domain:notes.ts` with an id | one block of a pattern's file |
| `domain:notes.ts` alone | a whole file that some folder lacks |

- Answering again replaces the answer.
- An answer for named folders wins over one for all of them. When what they lack changes, parity asks again.
- Only `*` or `?` makes a key a glob. `app/[id]/page.ts` is that one file; in a glob, write `app/\[id\]/*`.
- `--every-hunk` works on literal files only, and not together with an id or `--instance`.

## `parity forget`

It takes a key and id, as `answer` does.

- `--instance <name>` removes only that folder from the answer.
- `--against <name>` alone removes every answer of a comparison whose file is gone.

## What parity check lists

| Heading | Means | Fails the check |
| --- | --- | --- |
| `shares too little` | a file below its [least share](#the-least-share), whatever its answers | yes |
| `unexplained` | a difference with no answer | yes |
| `missing` | only the template has the file | yes |
| `extra` | only the project has the file | yes |
| `stale` | an answer to something that changed or is gone | yes |
| `to align` | answered `align` | no |
| `to adopt` | answered `reference` | no |
| `explained` | answered `project`; only with `--all` | no |

A pattern that finds no folder fails the check too.

The last line, `coverage`, is the share of your files that have a counterpart in a template. It never fails the check. Lock files and the like keep it below 100%.

## The .parity folder

| File | Holds |
| --- | --- |
| `_shared.toml` | `version = 1`, and the `include`, `secrets` and `least_shared` all comparisons start from |
| `<name>.toml` | one comparison, named in lowercase letters, digits and dashes |
| `<name>.answers.toml` | its answers, which parity writes |

Any file that isn't `.toml` is passed over.

## A comparison's file

```toml
reference = "../blueprint"
include = ["**"]
exclude = ["**/pnpm-lock.yaml", ".parity/**"]
swaps = [{ from = "blueprint", to = "starkeep" }, { from = "Blueprint", to = "Starkeep" }]
secrets = ["deploy.key"]
```

| Key | Holds |
| --- | --- |
| `reference` | the template's folder, seen from the project; may be a symlink |
| `include` | which files to compare; replaces the shared list |
| `exclude` | which to leave out; not in `_shared.toml` |
| `swaps` | names to change before comparing, in paths and text |
| `secrets` | files never to read or print; added to the shared list |
| `least_shared` | how much of each file must match, in percent; replaces the shared number |
| `limits` | files with a number of their own; not in `_shared.toml` |

`include` and `secrets` must each stand in one of the two files. With nothing secret, write `secrets = []`.

### Globs

`include` and `exclude` name paths from the project's root, where `**` matches any number of folders. `*`, `?` and `[a-z]` match within one name, and `[^a]` anything but `a`. `services/**` matches `services` too.

`secrets` is written as in `.gitignore`, so `logs/**` doesn't match `logs` itself. Only `_shared.toml` may hold a `!` there, so a comparison can only hide more.

### Swaps

- A name is swapped only where it stands as a whole word. `blueprint` changes `blueprint` and not `myblueprint`; `note` changes `noteId`.
- All swaps run in one pass from left to right. Where two start at the same place, the first in the list wins, so put the longer one first.

### The least share

A file can drift until little of it is shared, while every difference has an answer. `least_shared` makes `parity check` fail for such a file:

```toml
least_shared = 50
limits = [{ path = "README.md", least_shared = 20, why = "Each product describes itself" }]
```

```
shares too little (1)
  scripts/check: 41% of both sides' lines, and least_shared is 50%
```

The share is the one `parity diff` prints, where `does not differ` stands for 100%. An answer doesn't change it. Bring the file closer to its template, leave it out with `exclude`, or give it a limit of its own.

`least_shared` is a whole number from 0 to 100. With 0, only `limits` can fail a file, and `coverage` still lists the shares. Each entry of `limits` names one file that both sides have, without `*` or `?`, and a reason of at most 160 characters.

These never fail:

- a file with at most one changed line on each side, which would be most of a very short file
- a binary file, since it has no lines
- a pattern's files, which have no share, since a folder may hold more than the example

With `least_shared` or `limits`, `parity coverage` first lists the share of each file, lowest first. Without them, nothing changes.

## Patterns

[Compare repeated folders](compare-folders.md) shows how to write one.

| Key | Holds |
| --- | --- |
| `name` | what `parity check` calls it |
| `from` | the template's example folder |
| `to` | where the project's folders are, with one `{name}` below a folder |
| `swaps` | the example's names, and what they become |
| `paths` | swaps for file paths only, done first |
| `plurals` | plurals that aren't the name and `s` |
| `exclude` | what of this to leave out |
| `instances` | the folders by name, in place of finding them |
| `files` | a template file, and where the project keeps it |

For a folder `read-later`, a swap turns these into:

| Word | Becomes |
| --- | --- |
| `{name}` | `readLater` |
| `{Name}` | `ReadLater` |
| `{NAME}` | `READ_LATER` |
| `{names}`, `{Names}` | `readLaters`, `ReadLaters` |

Words split at dashes, underscores, and a capital after a small letter. In `to`, only the first `{name}` stands for the folder.

## Files never compared

- `.git`, and any folder with a `.git` of its own
- what a `.gitignore` or `secrets` names
- pipes, sockets and devices

A symlink is compared by where it points, and never followed. A `.gitignore` that is itself a symlink, or secret, isn't read.

## Answers

Parity writes `.parity/<name>.answers.toml`, with its keys sorted:

```toml
[files]
[files."check.sh"]

[[files."check.sh".e74ac9a9f8c0]]
why = "The app has no tests yet"
verdict = "project"
behavior = "The app ships without a test run"
```

- A file only one side has, or a whole pattern file, has the id `file`.
- A pattern's answers stand under `patterns`, by the pattern's name and file. `lacking` holds a hash of what each folder lacks, so parity asks again for one that changes.
- Several `answer` and `forget` commands can run at once. On Solaris, illumos and AIX, run them one by one.
- A command writes a copy first, `.<name>.answers.toml.tmp`, and then puts it in place. If that path is a symlink, it refuses.

## Exit codes and refusals

| Exit code | Means |
| --- | --- |
| 0 | done; for `check`, nothing is left to settle |
| 1 | `check` found something to settle |
| 2 | parity refused, and says why |

A refusal about a file in `.parity/` starts with its path. Every command refuses when:

- a flag or argument is wrong
- the template's folder doesn't exist, except with `check --skip-missing`, or is a file
- a file in `.parity/` can't be read, is a pipe or device, or [isn't valid](#what-makes-a-file-in-parity-invalid)
- a `.gitignore` can't be read, since parity would then compare files you hide

These refuse for a name they don't know:

- `check`, for a path that no comparison holds
- `diff`, for a path its comparison leaves out, or that nobody has
- `answer`, for a key, id or folder that names no difference
- `forget`, when there is no such answer

## What makes a file in .parity invalid

- `_shared.toml` is missing, or has no `version = 1`
- a key isn't known; keys are spelled exactly as here
- the folder holds no comparison, or one has a name with other characters
- a path is empty, starts with `./` or `/`, ends with `/`, or has `//`, `.` or `..` in it
- a glob or a line of `secrets` is malformed
- a swap can never apply, since one before it always wins
- two template files get the same path, or one gets a path that can't exist
- a file's path has a control character, or isn't UTF-8
- an answer lacks `behavior`, is too long, or stands twice

For [the least share](#the-least-share):

- `least_shared` isn't a whole number from 0 to 100
- an entry of `limits` lacks a key, or has a reason that is too long
- a file stands twice in `limits`, or isn't compared line by line

For a pattern:

- two patterns have the same folder before `{name}`, or one inside the other
- two entries of `files` name the same template file
- `to` starts with `{name}`
- `from` holds no file, or `include` and `exclude` leave none
- a name in `instances` or `plurals` isn't one folder's name, or has no letter or digit

## Guidance for agents

Most commands end with a few lines for a coding agent, after an empty one:

```
hint: a stale answer names a difference that changed or is gone, so its reason may no longer hold
skill: read the parity skill before acting on this output
next: run parity forget check.sh e74ac9a9f8c0
```

| Line | Says |
| --- | --- |
| `hint:` | what to know about the result |
| `skill:` | to read [the skill](../SKILL.md) first |
| `next:` | the one step to take, for the first thing listed |

- They never name a step to avoid, which could tempt an agent to take it.
- A refusal prints them on stderr, everything else on stdout.
- `coverage`, `--version` and a `check` with nothing left print none.
