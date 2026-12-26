---
status: "accepted"
date: "2026-12-26"
review-by: "2027-12-26"
---

# The website runs wellhead in the browser

## Context and Problem Statement

The page on wellhead.dev showed recorded output. A visitor could read what `wellhead missing` prints, but not
type anything, and the recording had to be made again after a change. How can a visitor try wellhead before
installing it?

## Decision Drivers

- What the terminal prints has to be what the released program prints.
- No service to run, pay for or protect.
- The page has to work for a visitor who never uses the terminal, or has scripts turned off.

## Considered Options

- Compile wellhead to WebAssembly and run it in the page.
- Play a recording.
- Imitate the output in JavaScript.
- Give each visitor a shell in a container.

## Decision Outcome

Chosen option: "compile wellhead to WebAssembly and run it in the page", because it is the same code and it
needs no server.

- `internal/playground` calls `cli.Run` with a vault, a cluster and a mail provider that live in memory.
  `helm`, `kubectl`, `ls` and `cat` are small stand-ins for one example chart. The page says so.
- `cmd/wellhead-web` connects that to the page. It is not part of a release.
- `scripts/build-site.sh` builds the program into `site/terminal/`, which is not committed. Wrangler runs the
  script before it deploys, through `build.command` in `wrangler.jsonc`. This replaces "still no build step" in
  [ADR-0020](0020-the-website-is-served-by-a-cloudflare-worker.md). The rest of that decision stands.
- The program is stored compressed under the name `wellhead.wasm.bin` and unpacked in the browser. It is
  downloaded when someone uses the terminal, not when the page opens.
- The Content Security Policy allows WebAssembly (`'wasm-unsafe-eval'`) and requests to the site itself. It
  still allows no inline script and no other host.

### Consequences

- Good, because nothing a visitor types leaves the browser.
- Good, because the page cannot show output that the program does not print.
- Bad, because the first command waits for a download of about 6 MB.
- Bad, because the stand-ins for `helm` and `kubectl` have to be kept believable by hand.
- Bad, because a deploy now needs Go in the build image.
- Bad, because a change outside `site/` does not start a deploy, so the terminal can run an older commit
  until the page changes.

### Confirmation

- `TestThePageOpensWithRealOutput` compares the examples in `site/index.html` with what the program prints.
  It replaces `TestSiteShowsWhatMissingPrints`.
- `TestTheStoryOnThePage` runs the commands behind the buttons.
- Not tested in CI: the JavaScript, and the build for the browser. Workers Builds fails when that build does.

## Pros and Cons of the Options

### Play a recording

- Good, because it is small and always works.
- Bad, because a visitor can only watch.

### Imitate the output in JavaScript

- Good, because it is small.
- Bad, because it is a second program that has to print the same text.

### A shell in a container

- Good, because `helm` and `kubectl` would be real.
- Bad, because it is a public service that runs what strangers type.
