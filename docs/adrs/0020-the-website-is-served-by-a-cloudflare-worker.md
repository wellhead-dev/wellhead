---
status: "accepted"
date: "2026-12-26"
review-by: "2027-12-26"
supersedes: "0013"
---

# The website is served by a Cloudflare Worker

## Context and Problem Statement

[ADR-0013](0013-the-website-is-static-files-in-this-repository-on-github-pages.md) put the website on GitHub
Pages, mostly to avoid a stored deploy token and an account outside the organisation. The `wellhead.dev` zone
is already in a Cloudflare account, so the site depends on that account either way, and Cloudflare can deploy
from GitHub without a token in the repository. Pages was never switched on. Where should the site run?

## Decision Drivers

- One place to look when wellhead.dev does not answer.
- No deploy credential in this repository.
- Response headers that the project controls.

## Considered Options

- A Cloudflare Worker with static assets, deployed by Workers Builds.
- A Cloudflare Worker, deployed from GitHub Actions with an API token.
- GitHub Pages, as in ADR-0013.

## Decision Outcome

Chosen option: "a Cloudflare Worker with static assets, deployed by Workers Builds", because domain and site
are then in one place and the repository holds no token.

- `wrangler.jsonc` names the Worker, the folder `site/` and the domain. There is no Worker code and still no
  build step.
- Workers Builds deploys `development` when `site/`, `docs/brand/` or `wrangler.jsonc` changes. Cloudflare's
  GitHub app has access to this repository only. Its build token stays inside Cloudflare.
  The deploy command is `npx wrangler@4.177.0 deploy`, and previews of other branches are off.
- `site/_headers` sets the Content Security Policy, which now also forbids framing, and long caching for fonts.
- A redirect rule in the zone sends `www.wellhead.dev` to `wellhead.dev`.
- What ADR-0013 says about the files, the test and the page itself stands.

### Consequences

- Good, because the domain is attached to the Worker, so there is no DNS record to keep in step with a host.
- Bad, because the build settings live in Cloudflare and not in this repository.
- Bad, because whoever takes over needs access to the Cloudflare account. They already did for the domain.
  Without it, the same files work on any static host.

### Confirmation

- `TestSiteShowsWhatMissingPrints` in `internal/cli` still guards the content of the page.
- Workers Builds reports a check on the commit, which fails when the deploy fails.
- Not tested: the build settings and the redirect rule, which are set by hand.

## Pros and Cons of the Options

### A Worker deployed from GitHub Actions

- Good, because the whole deploy can be read in this repository.
- Bad, because it needs a stored API token that someone has to rotate.

### GitHub Pages

- Good, because the organisation holds the site.
- Bad, because response headers are fixed, and the domain is still in the Cloudflare account.
