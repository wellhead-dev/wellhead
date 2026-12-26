---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# wellhead missing can fail on an expiry, and print JSON

## Context and Problem Statement

[ADR-0008](0008-missing-warns-about-an-expiry-stored-in-the-vault.md) shows a value that is about to expire
and leaves the exit status alone. It lists as a downside that a job cannot fail on the date, and says to
reopen the choice when a user wants that. That user is here: a nightly job is the alarm, and it stays green
while a key runs out. Its fixed limit of 14 days is also short for a key that another team has to issue. And
a tool that wants to act on the result has only a table to read. How does `missing` serve a scheduled job?

## Decision Drivers

- An upgrade turns no job red that is green today.
- No component to run, and no vault access, beyond the job people already have.
- A value never reaches the output.

## Considered Options

- Flags that widen what fails, and a JSON output.
- Exit status 1 on an expiry by default, with a flag to switch it off.
- Metrics from an exporter or a CronJob in the chart.

## Decision Outcome

Chosen option: "flags that widen what fails, and a JSON output", because a job that goes red is an alarm most
teams already have, and JSON lets the others build theirs.

- `--fail-on STATE`, repeatable, takes `unknown`, `expiring` and `expired`. `expiring` includes `expired`.
  `missing` and `rejected` always fail, so they are not choices.
- `--expiring-within` takes hours, days or weeks, written as in `wellhead.dev/lifetime`. The default stays 14
  days.
- `-o json` prints `specVersion`, `counts`, `items` and `notChecked`. An item is a row of the table with the
  namespace and name apart, and `expires` as a date and time or `null`. `items` follows `--all` as the table
  does, and `counts` always covers everything.
- The summary still goes to standard error, and the exit status is the same for both outputs. Exit 2, for
  what could not be checked, goes before 1.

ADR-0008 stands for a run without these flags.

### Consequences

- Good, because a scheduled job reports an expiry with one flag.
- Good, because an exporter can be a few lines around the JSON, outside this project.
- Bad, because a value without a stored expiry is still not covered. Only `seed`, an annotation or a check
  that reports a date gives one.
- Bad, because the shape of the JSON is now something others depend on. New keys may be added; a renamed or
  removed key needs a new record.

### Confirmation

`go test ./internal/cli/ -run 'FailOn|MissingJSON'` covers each state with and without its flag, the limit,
the refused values, the whole JSON document, and that no value is in it.

## Pros and Cons of the Options

### Fail by default

- Good, because nobody has to know the flag.
- Bad, because an upgrade would turn jobs red over a value that still works, as ADR-0008 says.

### Metrics

- Good, because it reaches people through the alerts they have.
- Bad, because it is a component to run and give vault access.

## More Information

- 2026-12-26: accepted. Reopen it when a user needs metrics that the JSON cannot give.
