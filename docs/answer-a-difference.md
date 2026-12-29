# Answer a difference

[Start here](start.md)

Look at it first with `parity diff <path>`. If the two sides can be alike, change the files. Otherwise record an answer.

## Choose the verdict

| Verdict | Says | Then `parity check` |
| --- | --- | --- |
| `project` | the difference stays | lists it no more |
| `reference` | the template should take the project's version | lists it to adopt |
| `align` | both should become alike | lists it to align |

```sh
parity answer check.sh e74ac9a9f8c0 --verdict align --why "The app needs its tests too"
```

`project` also needs `--behavior`: what your product would do differently if the files were alike. If you can't name anything, make them alike.

A difference to adopt or align doesn't fail the check. It stays listed until it's gone.

## Answer a whole file at once

A README differs in many places for one reason:

```sh
parity answer README.md --every-hunk --verdict project \
  --why "Each project has its own README" \
  --behavior "Readers learn this product, not the template"
```

Each place still gets an answer of its own. So a later change to one asks about that one alone. Places answered before keep their answers.

## Answer for a whole folder

For files that only one side has, name them with `*`:

```sh
parity answer 'lib/**' --verdict project \
  --why "The app has its own library" \
  --behavior "The app saves bookmarks, the template cannot"
```

## Clear an old answer

When the lines change, their answer is stale, and `parity check` fails:

```
stale (1)
  check.sh e74ac9a9f8c0: The app has no tests yet
```

Forget it, and answer what is there now:

```sh
parity forget check.sh e74ac9a9f8c0
```

After you delete a comparison's file, `parity forget --against <name>` clears all its answers.
