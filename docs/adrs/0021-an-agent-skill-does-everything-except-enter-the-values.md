---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# An agent skill does everything except enter the values

## Context and Problem Statement

Starting with wellhead takes an install, the mount of a store, a rendered chart and, before `seed`, annotations
on each ExternalSecret. Many people let a coding agent do such work. An agent without instructions can also ask
for the password in the conversation or read it from the vault, and then the value is in a transcript. How does
an agent get someone started without ever holding a secret value?

## Decision Drivers

- A secret value never reaches the agent, its transcript or the company that runs the model.
- It works with the latest stable release and with more than one agent.
- Few moving parts: nothing extra to build, host or release.

## Considered Options

- One `SKILL.md` in this repository, in the [Agent Skills](https://agentskills.io/specification) format.
- A plugin for one agent, with its own marketplace file.
- An MCP server in the CLI.

## Decision Outcome

Chosen option: "one `SKILL.md` in this repository", because it is a text file that several agents read and that
is reviewed with the commands it names.

- It lives in `skills/wellhead/SKILL.md`. `npx skills add wellhead-dev/wellhead` installs it, and copying the
  directory works too.
- The agent runs `missing`, `lint` and `inventory`. They read, and print field names only.
- The agent never runs `seed`. It gives the person the command, and the person enters the values in their own
  terminal.
- The skill is installed from `development`, so it can be newer than the CLI. It looks in `wellhead help` for a
  flag that the latest stable release may not have, and says what to do without it.

### Consequences

- Good, because the person types a value in one place, where `seed` hides and tests it.
- Bad, because the rule is an instruction, not a barrier. An agent with a shell and a vault token can still read a
  value. A token with `read` on only the paths of the chart limits what it can reach.
- Bad, because `npx skills` is a third-party tool that needs Node.js and sends anonymous usage data unless
  `DISABLE_TELEMETRY=1` is set.

### Confirmation

`go test ./internal/cli/ -run Skill` checks the front matter against the limits of the specification, that every
flag the skill passes to wellhead exists, and that the instruction to leave `seed` to the person is still there.

## Pros and Cons of the Options

### A plugin for one agent

- Good, because it can also bring hooks, which could refuse `wellhead seed`.
- Bad, because it serves one agent and adds a manifest to maintain.

### An MCP server in the CLI

- Good, because it could offer only the reading commands.
- Bad, because it is code to keep, and an agent that can run a shell gains little from it.

## More Information

- 2026-12-26: accepted. The install, `missing`, `lint` and `seed -f --missing` steps were run on the chart of
  [try-it](../try-it.md) against a throwaway OpenBao 2.7.4, with v0.4.1 for the first three and v0.5.0-rc.4 for
  all but the install. Reopen it when the format changes or an agent is seen handling a value.
