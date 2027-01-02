---
status: "accepted"
date: "2026-12-29"
review-by: "2027-12-29"
---

# The website goes to staging first, and live with a stable release

## Context and Problem Statement

[ADR-0020](0020-the-website-is-served-by-a-cloudflare-worker.md) deploys wellhead.dev on every merge to
`development`. Nobody sees a change on a real address before visitors do, and the page can show a command that
is only in a release candidate. The program itself already has two steps: a release candidate from
`development`, and a stable release from `main`. How does the website get the same two steps?

## Decision Drivers

- A change can be seen on a real address before it is on wellhead.dev.
- The page shows what the newest stable release does.
- Still no deploy credential in this repository.

## Considered Options

- `development` deploys to staging, and `main` deploys to wellhead.dev.
- `development` deploys to staging, and a person puts that same build on wellhead.dev.
- Keep deploying `development` to wellhead.dev, with a preview address for each pull request.

## Decision Outcome

Chosen option: "`development` deploys to staging, and `main` deploys to wellhead.dev", because the website then
follows the release that visitors install, and promoting `development` to `main` is a step that already exists.

- `env.staging` in `wrangler.jsonc` is a second Worker, `wellhead-dev-staging`, on `staging.wellhead.dev`.
- Workers Builds deploys it from `development` with `npx wrangler@4.177.0 deploy --env staging`. The Worker of
  wellhead.dev deploys from `main`, with the command it already has. This replaces "Workers Builds deploys
  `development`" in ADR-0020.
- Staging is public. `site/_headers` sends `X-Robots-Tag: noindex` on that address, so that search engines
  leave it out.
- The switch goes in this order. `main` is behind `development`, so moving the Worker of wellhead.dev to `main`
  before a stable release would put an older page live.
  1. Connect `wellhead-dev-staging` to `development`.
  2. Cut a stable release.
  3. Move the Worker of wellhead.dev to `main`, and let `.github/workflows/site.yml` check out `main`, so that
     the live page is tested with its own tests.

### Consequences

- Good, because a visitor does not read about a command that the stable release lacks.
- Bad, because a correction of the page waits for a stable release.
- Bad, because wellhead.dev gets a new build of the same commit, and not the files that staging served.
- Bad, because a second Worker has build settings that live in Cloudflare and not in this repository.

### Confirmation

- Lighthouse in the `site` job fails when search engines may not index the page, so the rule for staging cannot
  reach wellhead.dev unseen.
- Workers Builds reports a check on the commit for each Worker.
- Not tested: the build settings of both Workers, and the header on `staging.wellhead.dev`.

## Pros and Cons of the Options

### A person puts the build of staging on wellhead.dev

- Good, because visitors get the files that staging served.
- Bad, because it needs a deploy credential outside Cloudflare, or a person in the Cloudflare dashboard for
  every change.

### A preview address for each pull request

- Good, because it shows a change before the merge.
- Bad, because the page still runs ahead of the stable release.
