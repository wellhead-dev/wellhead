---
status: "accepted"
date: "2026-12-26"
review-by: "2027-12-26"
---

# The website is tested in every browser engine and has speed budgets

## Context and Problem Statement

wellhead.dev runs wellhead in the page ([ADR-0022](0022-the-website-runs-wellhead-in-the-browser.md)). It was
tried by hand in Chromium only, so a break in Safari or Firefox, or a page that slowly gets heavier, would
reach visitors first. How do we find that before a merge, and after a deploy?

## Decision Drivers

- The test uses the headers and the files that Cloudflare serves, including the Content Security Policy.
- A limit is a number a visitor notices, or bytes, and not a score.
- Renovate keeps the tools current.

## Considered Options

- Playwright and Lighthouse CI against `wrangler dev`, in CI and once a day against the live site.
- A hosted service that measures the live site.
- Measuring real visitors.

## Decision Outcome

Chosen option: "Playwright and Lighthouse CI against `wrangler dev`, in CI and once a day against the live
site", because it stops a slow or broken page before the merge and needs no account.

- `mise run site` runs both. The tools are pinned in `scripts/site/package.json`.
- Playwright runs in Chromium, Firefox and WebKit, the engine of Safari, and as an iPhone and an Android
  phone. It takes the terminal from a broken install to a running pod.
- Lighthouse CI loads the page five times as a mid-range phone on slow 4G and judges the median run. The
  budgets are in `scripts/site/lighthouse.cjs`, about twice what the page needed on the day they were set:
  largest contentful paint 0.8 s, layout shift 0.006, 78 KB in total.
- The terminal's own download starts later, so the page total does not count it. It has its own limit in
  `scripts/site/site.spec.mjs`.
- The `site` job is part of the gate. `.github/workflows/site.yml` runs the same checks on wellhead.dev every
  day and opens an issue when they fail.

### Consequences

- Good, because a change that makes the page slower or breaks it in one browser does not merge.
- Bad, because every pull request waits for one more job.
- Bad, because a lab measures one simulated phone. It cannot measure interaction to next paint; total blocking
  time stands in for it. It says nothing about what visitors really get.

### Confirmation

- The `site` job in `.github/workflows/ci.yml` and the daily `Website` workflow.
- Not tested: a real iPhone. WebKit in Playwright is not Safari itself.

## Pros and Cons of the Options

### A hosted service

- Good, because it keeps a history and measures from several places.
- Bad, because it is one more account, and it finds a problem only after the deploy.

### Measuring real visitors

- Good, because it is the truth about speed.
- Bad, because the page promises to load nothing from other sites, and it has too few visitors yet for a
  percentile that means something.
