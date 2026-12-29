# Start here

Parity compares a project with the template it was built from. It lists what differs, and remembers why a difference should stay.

## 1. Make two folders that differ

```sh
mkdir -p template app/.parity
printf 'lint\ntest\n' > template/check.sh
printf 'lint\n' > app/check.sh
cd app
```

A template is any folder your project follows, such as a starter app or a sibling project.

## 2. Say what to compare

`.parity/_shared.toml` holds what all comparisons share:

```toml
version = 1
secrets = []
```

`.parity/template.toml` is one comparison, named by its file:

```toml
reference = "../template"
include = ["*.sh"]
```

## 3. See what differs

```sh
parity check
```

```
unexplained (1)
  check.sh e74ac9a9f8c0
coverage: 1 of 3 project files have a counterpart (33%)
```

```sh
parity diff check.sh
```

```
check.sh matches the template on 1 lines, 66% of both sides' lines
check.sh e74ac9a9f8c0
-test
```

The project lacks the line `test`. Both commands end with a hint on what to do next, left out here.

## 4. Settle it

Make the files alike, or say why the difference stays:

```sh
parity answer check.sh e74ac9a9f8c0 --verdict project \
  --why "The app has no tests yet" \
  --behavior "The app ships without a test run"
```

`parity check` now prints `every difference is explained`, and exits 0. If either side changes there, it asks again.

## What next

| I want to | Read |
| --- | --- |
| compare a real project | [Set up a project](set-up-a-project.md) |
| choose the right answer | [Answer a difference](answer-a-difference.md) |
| compare a folder my project repeats | [Compare repeated folders](compare-folders.md) |
| look something up | [Reference](reference.md) |
| know how lines are matched | [About comparing](about-comparing.md) |
| time parity | [Run the benchmarks](run-the-benchmarks.md) |
| know what keeps parity fast | [About speed](about-speed.md) |
