# Compare repeated folders

[Start here](start.md)

A template often has one example folder, such as `src/notes`, and your project many like it. A pattern compares each of them with the example.

## Write the pattern

In the comparison's file, such as `.parity/template.toml`:

```toml
[[patterns]]
name = "domain"
from = "src/notes"
to = "src/{name}"
swaps = [
  { from = "notes", to = "{names}" },
  { from = "Notes", to = "{Names}" },
  { from = "note", to = "{name}" },
  { from = "Note", to = "{Name}" },
]
```

- `from` is the template's example.
- `to` finds your folders, here `src/bookmark` and `src/tag`. Each is an instance.
- `swaps` turns the example's words into the folder's. List the longer word first.

## See what a folder lacks

```sh
parity check
```

```
unexplained (1)
  domain:notes.ts 3a38b653fc1b (tag)
```

```sh
parity diff src/notes/notes.ts
```

```
domain:notes.ts 3a38b653fc1b, lines 8 to 11
  export function removeNote(id) {
    check()
    note.remove(id)
  }
  tag: lacks line 9
```

So `src/tag` lacks the call to `check()`. What a folder has beyond the example is never reported.

## Answer for one folder

```sh
parity answer domain:notes.ts 3a38b653fc1b --instance tag \
  --verdict align --why "Removing a tag must check too"
```

Without `--instance`, the answer holds for every folder. A new folder is asked about either way.

## Match other names

| Your project | Add to the pattern |
| --- | --- |
| has a plural that isn't the name and `s` | `plurals = { category = "categories" }` |
| names its files another way than the text in them | `paths = [{ from = "notes", to = "{name}" }]` |
| keeps one file in another place | `files = { "edges/{name}.db.ts" = "{name}.db.ts" }` |
| has a folder that matches `to` and isn't one of them | `exclude = ["src/shared/**"]` |
| has no such folder yet | `instances = ["tag"]`, which lists every file to build |

A folder that the template has under the same name is compared with that one, not with the example.
