# Set up a project

[Start here](start.md)

## Name the template

In your project's root, write `.parity/_shared.toml`:

```toml
version = 1
include = ["**"]
secrets = [".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"]
```

Parity never reads or prints a file that `secrets` names. A `!` keeps one, such as `.env.example`.

Then write one comparison, here `.parity/blueprint.toml`:

```toml
reference = "../blueprint"
exclude = ["**/node_modules/**", "**/pnpm-lock.yaml", ".parity/**"]
```

Leave out what a program writes, such as lock files. Files that `.gitignore` names are left out already.

## Clear the bulk

The first `parity check` lists a lot. Most of it goes with a few lines:

| The bulk is | Add |
| --- | --- |
| the template's name, where yours has its own | a swap |
| a folder your project repeats, such as one for each feature | [a pattern](compare-folders.md) |
| a folder only one side has | [one answer for the folder](answer-a-difference.md#answer-for-a-whole-folder) |

A swap renames a word before comparing, in paths and in text:

```toml
swaps = [{ from = "blueprint", to = "starkeep" }, { from = "Blueprint", to = "Starkeep" }]
```

## Settle the rest

Look at each file that is left, and [answer it](answer-a-difference.md) or make it alike:

```sh
parity diff scripts/check
```

Run `parity check` again until it exits 0. A coding agent can do this in a loop. Then review the changes to `.parity/`, so that no file was left out only to pass.

## Notice a file that drifts away

An answered difference is never asked about again, so a file can change until little of it is shared. Set how much of each file has to match, in percent:

```toml
least_shared = 50
```

In `.parity/_shared.toml` it holds for every comparison, in a comparison's own file for that one. To choose the number, set it to 0 first: `parity coverage` then lists the share of each file, and none fails. [The least share](reference.md#the-least-share) shows how one file gets a limit of its own.

## Follow several templates

Add a file for each. This one takes only the scripts and workflows of a sibling project:

```toml
reference = "../crush"
include = [".github/**", "scripts/**", "LICENSE"]
```

Save it as `.parity/crush.toml`. Its answers are kept apart, and commands name it with `--against crush`.

## Check after every commit

Add this line to your `post-commit` hook, above any `exec` or `exit`:

```sh
parity check --skip-missing || :
```

It prints the report, and never stops you. `--skip-missing` passes over a template that isn't on this computer.

If you have no hooks folder yet, copy parity's `scripts/hooks/post-commit` into your project, and let Git use it:

```sh
git config core.hooksPath scripts/hooks
```

In CI, leave out `--skip-missing`, so that a template nobody read can't pass.
