# About comparing

[Start here](start.md)

## How lines are matched

Parity compares two files line by line with a patience diff. That one looks for lines that stand once in each file, and lines up the rest around them.

An ordinary diff can match a common line, such as `}`, in another way after a change far off. The ids of the differences would change, and parity would ask you again. Unique lines make that rare.

First, two steps:

1. Set aside what is alike at the start and the end.
2. Among the lines that stand once in each file, take the longest run in the same order. Repeat between them.

Where no such line is left, find the longest common subsequence. On a tie, the earliest line wins.

A large part with no unique line becomes one difference. The limit is `lcsLimit` in `src/diff/diff.go`.

A file built to need very many steps gets larger differences instead of taking seconds. `anchorBudget`, in the same file, sets when.

## What counts as different

- Every byte counts, white space and line endings too. There is no option to ignore them.
- A line that ends in a carriage return is shown with `^M`.
- A missing line break at the end of a file is a difference.
- If only one side is executable, that is one too, since Git runs no hook that isn't. Only the owner's permission counts. Windows, symlinks and patterns have no such check.

## Why an answer is asked again

A hunk is a run of changed lines. A hunk's id is a hash of both sides, and not of its place in the file. So an answer survives changes elsewhere, and ends when its own lines change.

## How a pattern looks for the example

The example file is cut into blocks at blank lines. A long block is cut again at the statements inside it.

- A block with fewer than three lines of text joins its neighbor. A lone `}` would match almost any file.
- A folder has a block when its lines stand together anywhere in the file.
- Otherwise the patience diff tells which lines are there, and parity names the ones that aren't.
- Blank lines never count.

Folders with the same answer, or with none, share one entry. A block that stands twice in the example is asked about twice.
