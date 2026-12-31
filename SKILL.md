---
name: parity
description: "Compares a project with its template or reference application through the parity CLI, and runs the loop that settles every difference: check, propose a verdict, review it, record or apply it, and check again. Use when aligning a project with its template, running or reading parity check, answering parity's findings, or setting up a parity config."
---

Run every parity command from the project's root, as `parity check`, `parity diff <path>`, `parity answer <key> ...` and `parity forget <key> ...`
parity reads the `.parity/` folder from the working directory, so another directory reads another project or none

Pass `--against <comparison>` to `diff`, `answer` and `forget` when the config names several comparisons
Each comparison keeps its own answers, so an answer recorded under the wrong one explains nothing in the other

Align each difference to the better design, whichever side holds it or a better one than both, changing both sides until they match and stopping only where matching would change what a product does
A difference kept because one side wrote it first carries the worse design into every product copied from the template

Change the code until the two sides match before proposing any answer, answering only what remains because removing it would change product behavior
An answer recorded for a difference the code could remove hides drift that a change would have ended

Follow the `next:` line parity prints after a command, reading its `hint:` line first
The block names the one step the output's state calls for, so an agent that improvises past it settles findings by its own judgment

Read exit 1 from `check` as findings still to settle, and exit 2 from any command as a refusal whose reason is the first line, such as a config error naming its file
Follow a refusal's `next:` line when it prints one, and otherwise fix what that first line names and run the command again

Run `parity check` without `--skip-missing` when verifying a comparison, keeping the flag for the post-commit hook
The flag counts a missing template as passing, so a check that uses it can pass without reading the template

Treat `parity check` exiting 0 with to-align work still listed as unfinished, aligning that list before calling the comparison settled
Exit 0 means only that every difference has a verdict, so an align verdict still names a change nobody made

Put the question to the maintainer with both sides when the files cannot show which side holds the better design, setting that finding aside and taking the next
Stopping leaves every later finding unworked, and a guessed `project` answer is the justification the loop exists to refuse

Never open or print a file the config's `secrets` list names, even to explain a finding
parity leaves those files out so their values stay off the terminal and the transcript

Read [docs/reference.md](docs/reference.md) before writing or changing a file in `.parity/`
They state every key, which config is refused, and the exit codes

Write the `.parity/` folder of a repository another one mounts as a submodule in a parent's checkout of it, with `reference` pointing at the parent's root
A standalone clone's changes never reach the parent that pins it, and the parent's checkout sits beside the template it compares with

Open a new `.parity/_shared.toml` with `version = 1` and put each comparison in its own `.parity/<name>.toml`, with no table around its keys
parity refuses a shared file with no version or another one, and a key either file does not define

List the project's secret files in `_shared.toml`'s `secrets`, as `".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"`, or `[]` when it has none
parity refuses a config without the list, never reads or prints a file it names, and refuses a `!` entry in a comparison's own `secrets`, which only add to it

Settle a first run's bulk before the loop: add a swap for each name the project renamed, a pattern for each folder it repeats, and a glob answer for each folder only one side holds
These clear most findings at once, where answering each file of a renamed folder repeats one decision

Raise coverage by adding a comparison, an `include` or a pattern for each file `parity coverage` lists as not included, choosing its from and to
A file outside every comparison is never checked, so it can drift with nothing to report it

Run the loop until `parity check` exits 0 and lists no to-align work, with every to-adopt entry carried by a to-do in the template's list:

1. Run `parity check` and take its unexplained, missing, extra and stale findings, then its to-align work and any to-adopt entry the template's list lacks, as the work.
   Take configs and CI first, then one pattern or folder at a time.
2. Have a worker agent run `parity diff <path>` for each finding and propose a verdict, `project`, `align` or `reference`, with a one-line reason under 160 characters and the evidence behind it.
3. Have a reviewer agent read each proposal against the `parity diff` output and the files around it.
   The reviewer rejects every verdict that does not name the better design and every `project` behavior it cannot confirm, until the batch comes back clean.
4. Record each `project` or `reference` verdict with `parity answer <key> [<id>] [--against <comparison>] [--instance <name>...] --verdict <verdict> --why "<reason>"`, putting longer evidence in `--notes`.
   A `project` verdict also names its behavior with `--behavior "<the product behavior aligning would change>"`.
5. For `align`, make both sides match the better design, in the project, the template, or both, instead of recording it, since a matched difference leaves the check and an answer for it would go stale.
   Then run both repositories' checks and answer any difference the change leaves.
   For `reference`, add a to-do to the template's list, where the same loop runs.
6. Run `parity check` again, with one worker and one reviewer per batch, until it exits 0 with no to-align work listed.
   A to-adopt entry is finished in the template, whose loop takes the project's version; its answer then goes stale and is cleared with `parity forget`.

Write the reason as why the difference stands, such as `Starkeep stores bookmarks in R2`, never as what differs
`parity diff` already shows what differs, so the reason is the only record of why

Answer a pattern block with `--instance` only when the instances differ in their reasons
An answer naming no instance covers every recorded instance while its lacking lines stay the same, where named ones must be repeated per instance

Answer every unanswered hunk of one literal file with `parity answer <path> --every-hunk` only when they all stand for one reason, such as a README compared with a sibling's
Each hunk still keeps its own answer, so a later change to one hunk asks about that hunk alone

Weigh a `project` answer against the match share `parity diff` prints first for a literal file
A file that mostly matches its template rarely needs a product behavior to explain the rest

Bring a file that `parity check` lists under `shares too little` closer to its template, and where it can't come closer, ask the maintainer whether to exclude it or give it a limit of its own
No answer clears that finding, and a limit lowered only to pass ends the check it was set for

Change answers only through `parity answer` and `parity forget`
`parity answer` refuses a key or id that matches no current difference, and `parity forget` one that matches no recorded answer, so `forget` still clears an answer whose difference is gone
Both write the file in its one sorted form, where a hand edit can record an answer that explains nothing

Copy [chapters/parity.toml](chapters/parity.toml) into a project's `.saga/chapters/` folder and start the loop with a saga step holding `saga = ".saga/chapters/parity.toml"`, after writing the project's `.parity/` folder
The chapter works one batch at a time, the worker's proposals, saga's review of them, then the applied batch, and its gates read `parity check`, which refuses a missing or invalid config

Keep the chapter's batch files under `.saga/parity/`, out of git
They are working state for one batch, rewritten by the next

Record a `project` or `reference` answer under saga only after the chapter's review passes
The review stands in for the user's approval of each verdict

Make every change the loop makes under saga within the running saga's current step, never outside it
A change made outside a step passes no check and no review

Run each repository's own checks after an align that touches the template, committing the template first
The project's next `parity check` reads the template's files, so an unchecked template change surfaces as a finding in every project that copies it

Read a stale answer as a decision to revisit, answering its new finding or clearing it with `parity forget <key> [<id>]`
A stale answer names a difference that changed or an instance that is gone, so its reason may no longer hold

Add a konsistent or lint rule against a pattern the template retired only once a run shows the old form survives and the rule holds generally
parity flags a replaced block every instance lacks, but misses a pure deletion or an old form kept beside the new, and a rule written before measuring guards a form nobody kept

Run `parity --version` to see which release is installed, and `go install github.com/whaaaley/parity@latest` when it is behind the newest tag
A build outside a release prints `(devel)` or a pseudo-version, never a release tag
