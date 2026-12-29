# About speed

[Start here](start.md)

Most files of a project are like the template's, so parity does as little as it can for them.

**It copies nothing that stays the same.** A file is copied only when a swap matches in it.

**It passes over what can't match.** A swap is tried only where a name could start.

**It matches globs in place.** Paths aren't split into parts first, and a part with no special character is compared directly.

**It asks `.gitignore` once for each path.** A folder that is left out is never entered, so its files need no look.

**It hashes each line once.** The diff finds the unique lines with one table, not two.

[Run the benchmarks](run-the-benchmarks.md) shows how to time it.
