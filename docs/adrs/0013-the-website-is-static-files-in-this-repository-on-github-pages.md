---
status: "accepted"
date: "2026-12-26"
review-by: "2027-12-26"
---

# The website is static files in this repository, on GitHub Pages

## Context and Problem Statement

Every wellhead annotation starts with `wellhead.dev/`, so people open that address. It answered with a
Cloudflare 522 error: the zone had a record and no site behind it. Where does a one-page site live, and what
publishes it?

## Decision Drivers

- The site keeps working, and can still be changed, when one person is away.
- No stored credential and no account that belongs to a person.
- The fewest moving parts for one page.
- The page may not show output that wellhead does not print.

## Considered Options

- Static files in `site/`, published to GitHub Pages by a workflow.
- A Cloudflare Worker with static assets.
- A site generator, on either host.

## Decision Outcome

Chosen option: "static files in `site/`, published to GitHub Pages", because the organisation that holds the
source then also holds the site, and the workflow publishes with a short-lived token of its own.

- `site/` holds HTML, one stylesheet, one script and the fonts. There is no build step. The icons and the
  preview image are symbolic links to `docs/brand`, which the upload follows.
- `.github/workflows/site.yml` publishes on a push to `development` that touches `site/` or `docs/brand/`.
- The zone stays at Cloudflare and only points `wellhead.dev` and `www` at GitHub Pages, without the
  Cloudflare proxy, so that GitHub can issue the certificate.
- The page loads nothing from other hosts and sets no cookies. Its Content Security Policy enforces the first.

### Consequences

- Good, because there is no deploy token to store, rotate or lose.
- Good, because a fork can publish the same site.
- Bad, because GitHub Pages sends fixed response headers. The policy is a `<meta>` element, which cannot
  forbid framing, and files are cached for ten minutes.
- Bad, because the site is down when GitHub Pages is. The CLI and the policy never contact it.

### Confirmation

- `TestSiteShowsWhatMissingPrints` in `internal/cli` runs `wellhead missing` for all eight states of the
  example on the page and fails when the page shows something else.
- The `Site` workflow fails when the site cannot be published.
- Not tested: the DNS records and the custom domain in the repository settings, which are set by hand.

## Pros and Cons of the Options

### A Cloudflare Worker with static assets

- Good, because the zone is already there and response headers can be set.
- Bad, because it needs an API token in this repository, and the account is not the organisation's.

### A site generator

- Good, because it pays off with many pages.
- Bad, because one page would bring a dependency tree that has to be updated.
