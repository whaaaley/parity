---
name: parity
description: "Compares a project with its template or reference application through the parity CLI, and runs the loop that settles every difference: check, propose a verdict, review it blind, have the maintainer decide, record or apply it, and check again. Use when aligning a project with its template, running or reading parity check, answering parity's findings, or setting up a parity config."
---

Run every parity command from the project's root, as `parity check`, `parity diff <path>`, `parity answer <key> ...` and `parity forget <key> ...`
parity reads `tools.config.json` and `parity.answers.json` from the working directory, so another directory reads another project or none

Pass `--against <comparison>` to `diff`, `answer` and `forget` when the config names several comparisons
Each comparison keeps its own answers, so an answer recorded under the wrong one explains nothing in the other

Run `parity answer` only after the maintainer approves that verdict in chat
An answer settles a difference for every later check, so a recorded guess hides a real gap

Never open or print a file the config's `secrets` list names, even to explain a finding
parity leaves those files out so their values stay off the terminal and the transcript

Read the config section and the commands in [README.md](README.md) before writing or changing a `parity` section
The README states every key, which config is refused, and the exit codes

Write the `parity` section of a repository another one mounts as a submodule in a parent's checkout of it, with `reference` pointing at the parent's root
A standalone clone's changes never reach the parent that pins it, and the parent's checkout sits beside the template it compares with

List the project's secret files in `secrets`, as `".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"`, or `[]` when it has none
parity refuses a config without the list, and a file it names is never read or printed

Settle a first run's bulk before the loop: add a swap for each name the project renamed, a pattern for each folder it repeats, and a glob answer for each folder only one side holds
These clear most findings at once, where answering each file of a renamed folder repeats one decision

Raise coverage by adding a comparison, an `include` or a pattern for each file `parity coverage` lists as not included, choosing its from and to
A file with no counterpart is never checked, so an uncovered file can drift with nothing to report it

Run the loop until `parity check` exits 0:

1. Run `parity check` and take its unexplained, missing and extra findings as the work, configs and CI first, then one pattern or folder at a time.
2. Have a worker agent run `parity diff <path>` for each finding and propose a verdict, `project`, `align` or `reference`, with a one-line reason under 160 characters and the evidence behind it.
3. Have a second agent review each finding blind, shown the `parity diff` output and the files around it but never the proposal, giving its own verdict and reason.
4. Show the maintainer the batch, agreed verdicts together and split ones with both verdicts side by side, and wait for a yes on each.
5. Record each approved `project` or `reference` verdict with `parity answer <key> [<id>] [--against <comparison>] [--instance <name>...] --verdict <verdict> --why "<reason>"`, putting longer evidence in `--notes`.
6. For `align`, make the template's change in each instance or file that lacks it instead of recording it, since a matched difference leaves the check and an answer for it would go stale, then run the project's checks and answer any difference the change leaves; for `reference`, add a to-do to the template's list, where the same loop runs.
7. Run `parity check` again, with one worker and one blind reviewer per batch.

Keep the reviewer blind to the worker's verdict
An agent shown another's conclusion tends to confirm it, so the second verdict proves nothing

Write the reason as why the difference stands, such as `Starkeep stores bookmarks in R2`, never as what differs
`parity diff` already shows what differs, so the reason is the only record of why

Answer a pattern block with `--instance` only when the instances differ in their reasons
An answer naming no instance covers every instance and every one added later, where named ones must be repeated per instance

Read a stale answer as a decision to revisit, answering its new finding or clearing it with `parity forget <key> [<id>]`
A stale answer names a difference that changed or an instance that is gone, so its reason may no longer hold
