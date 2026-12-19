---
name: stile-protocol
description: Use when the user wants to create or initialize Stile in a repo, or to use Stile (names it or asks to work through it) in a repo whose root has a stile.toml. Do not use when Stile is not being invoked.
---

# Stile protocol

Stile is a local review gate between you and the human's real branch. You drive it with the `stile` command in your shell. Work out which situation you are in.

## How every stile command behaves

- Data goes to stdout. Pass `--json` when a command offers it and read stdout as JSON.
- A failure prints a message to stderr and exits non-zero (1 for a failure, 2 for wrong usage).
- If a command exits non-zero, tell the human exactly what stderr said and stop. Do not guess, work around it, or run other `stile` commands to fix it.
- Pipes and combined commands are fine, for example `stile status --json | jq -r .project.name`. A pipeline reports only its last command's exit status, so a failing `stile` inside it looks like success. Its `stile <command>: ...` message still prints on stderr: treat that as a failure. Your shell tool already shows a non-zero exit, so you do not need `echo $?`.
- `stile --help` lists the commands. Never invent flags or commands that are not listed there.
- `stile open` launches a browser on the human's machine. Only the human runs it.

## Setting up Stile

The user wants to create or initialize Stile for this repo.

1. Run `stile init` from the repo root (the directory that contains `.git`). It checks git, starts the Stile daemon, and writes `stile.toml` and this skill.
2. Show the human what it printed.
3. If it printed a `commit:` notice, the setup files are not committed yet. Stile sessions start from the last commit, so you cannot see those files inside a session until they are committed. Tell the human that, and offer to run the git command from the notice. Run that command only after the human says yes. Never commit without their yes. Run the command exactly as printed, and do not amend the commit or change its message afterwards.
4. Tell the human to run `stile open` to see the project.
5. If `stile` is not found or `stile init` fails, tell the human exactly what it said and stop. Do not install Stile or write its files by hand.

## Using Stile

The user has invoked Stile (named it or asked you to work through it) and the repo root has a `stile.toml`.

1. At the start of each turn, run `stile status --json`. It prints the Stile project you are in as `{"project":{"id","name","path"}}`.
2. If it exits non-zero, follow the rule above: relay stderr and stop.
3. Otherwise, carry on with the request.

If the repo root has no `stile.toml`, Stile is not set up here. Say so and offer to set it up. Run `stile init` only once the human agrees.

## Any other time

If the user is not invoking Stile, ignore this skill. Work normally, and do not run `stile` commands or bring up Stile.
