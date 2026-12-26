---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# wellhead without a command shows the next step

## Context and Problem Statement

`wellhead` without a command printed the full usage text on standard error and exited 2. That text lists every
flag of every command, and does not say where a new person starts. What should plain `wellhead` do in a
terminal, without breaking the scripts that call it?

## Decision Drivers

- A new person sees what wellhead is for and which command to run now.
- Scripts, pipes and CI keep the behaviour they have.
- It also works where the screen cannot be redrawn, such as the terminal on the website.
- Few moving parts.

## Considered Options

- A printed start screen with one next step.
- An interactive menu.
- Shorter usage text only.

## Decision Outcome

Chosen option: "a printed start screen with one next step", because it answers the question on one screen and
leaves the person with a command they can repeat, change and put in a script.

- The screen names the commands, the vault address, the kubeconfig context and one next step that fits them: set
  the vault, log in, check the chart in this directory, or check the cluster.
- It reads environment variables and local files only. It does not contact the vault or the cluster. It says
  whether a token is present, never what it is, and leaves a username or password out of the vault address.
- It appears when standard input is a terminal and `CI` is not set. Otherwise `wellhead` prints the usage text on
  standard error and exits 2, as before, so a CI job that lost its command still fails.
- `wellhead help COMMAND`, `wellhead COMMAND --help` and `-h` print the examples, usage and flags of one command on
  standard output and exit 0. An unknown command names the closest one and does not run it.
- Colour is bold and dim only. `NO_COLOR`, `TERM=dumb` and output that is not a terminal turn it off.

### Consequences

- Good, because the next step depends on what is set up, so it is not the same text every time.
- Good, because it adds no dependency.
- Bad, because the person still types or copies the command.
- Bad, because `wellhead COMMAND --help` used to exit 2 and write to standard error. A script that relied on that
  changes.

### Confirmation

`go test ./internal/cli/ -run 'Start|Colour|NoCommand|CommandHelp|Mistakes'` checks each next step, that nothing is
contacted, that a credential in the vault address is not shown, and that a script still gets exit status 2.

## Pros and Cons of the Options

### An interactive menu

- Good, because nothing has to be typed.
- Bad, because the commands need a path, a namespace or a mount, so a menu becomes a second interface to maintain.
- Bad, because it hides the command that a person later needs in CI.

### Shorter usage text only

- Good, because it is the smallest change.
- Bad, because it does not say what to do first.

## More Information

- [Command Line Interface Guidelines](https://clig.dev/): concise help without arguments, examples first, suggest
  the next command, prompt only on a terminal.
- 2026-12-26: accepted. Reopen it when people ask for a guided run from the start screen.
