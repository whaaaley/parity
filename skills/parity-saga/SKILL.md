---
name: parity-saga
description: "Runs parity's settle loop as saga chapters, one batch of findings at a time with blind verdicts and a review, and routes parity's trust requests to saga's window for the user to decide. Use when a project that uses saga sets up parity, runs a parity loop through saga, or meets a parity refusal while a saga runs."
---

Never run `parity decide` or `saga decide`, and never read a `*.key` file under parity's or saga's state folder
Each decision is the user's, made with a press in saga's window, and an agent holding a key could accept its own hand edit

Install the deny rules in the project's agent settings before the first run: `Bash(parity decide:*)`, `Bash(saga decide:*)`, and `Read` of `$XDG_STATE_HOME/saga/unlock/**/*.key`, or `~/.local/state/saga/unlock/**/*.key` where `XDG_STATE_HOME` is unset, which holds every tool's request keys
Neither tool writes agent settings, so without these the only guard is the agent choosing to obey

Tell the user to press Accept in saga's window when parity refuses with `not pinned yet`, then wait and run `parity check` again
parity writes its requests to `saga/unlock/<project>/parity/` under the state home, `$XDG_STATE_HOME` or `~/.local/state`, which saga's window lists in its strip, so the first run's `unpinned` request is settled there and nowhere else

Ask the user to run `saga window <project>` for a project with no saga open before telling them to press Accept
The window lists parity's requests only for projects it watches, so a repo it was never given shows no request

Put an entry back as pinned, or wait for the user's press, when parity refuses with `changed outside parity`, never editing around the refusal
A refused value stays refused until it is put back or accepted, and a further hand edit raises another request

Change answers only through `parity answer` and `parity forget`
They pin what they write, so the loop never waits on the user, where a hand edit to `parity.answers.json` stops every command

Write the project's `parity` section before starting the saga, following the parity skill's config rules
The chapter's gates read `parity check`, which refuses a missing or invalid config

Copy [parity.toml](parity.toml) into the project's `chapters/` folder and start the loop with a saga holding `{ saga = "parity" }`
The chapter works one batch: a blind verdict from a fresh read-only session, the worker's proposals, the splits, a review, then the applied batch, and its last step appends the next batch until `parity check` exits 0

Keep the batch files under `.saga/parity/`, out of git
They are working state for one batch, rewritten by the next

Get every blind verdict from a fresh read-only session, never the saga's own reviewer or the worker
A reader that saw a proposal confirms it, so the blind verdict proves nothing

Record a `project` or `reference` answer only after the chapter's review passes, and align every `align` verdict in code
The review stands in for the user's approval of each verdict, and an align left as an answer hides a change nobody made

Add every change the loop makes through the running saga's current step, never outside it
saga refuses a project whose files changed outside its steps, and that stops every chapter until the user accepts

Run each repository's own checks after an align that touches the template, committing the template first
The project's next `parity check` reads the template's files, so an unchecked template change surfaces as a finding in every project that copies it
