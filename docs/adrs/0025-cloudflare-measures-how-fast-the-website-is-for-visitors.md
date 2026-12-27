---
status: "accepted"
date: "2026-12-27"
review-by: "2027-12-27"
---

# Cloudflare measures how fast the website is for visitors

## Context and Problem Statement

[ADR-0024](0024-the-website-is-tested-in-every-browser-engine-and-has-speed-budgets.md) measures wellhead.dev
in a lab. That cannot measure interaction to next paint, and it does not show what visitors get. The first
daily run also found that Cloudflare put its Web Analytics script in the live page by itself, where the
Content Security Policy blocked it. Do we allow that script, and who puts it in the page?

## Decision Drivers

- The page in this repository is the page a visitor gets.
- No cookies, and no new account.
- The other hosts in the `wellhead.dev` zone are not measured.

## Considered Options

- Cloudflare Web Analytics, loaded by `site/measure.js`.
- Cloudflare Web Analytics, with Cloudflare adding the script to every page in the zone.
- No measurement of visitors.

## Decision Outcome

Chosen option: "Cloudflare Web Analytics, loaded by `site/measure.js`", because a review then
shows what the page loads, and the script runs on this page only.

- `site/measure.js` adds the script one second after the page has loaded. As a tag in the page it moved the
  largest contentful paint in the lab from 0.77 to 1.39 seconds, three runs out of three; now it is 0.77 again.
- The token names the Web Analytics site. Every visitor receives it, so it is not a secret.
- `site/_headers` allows this one script, and `https://cloudflareinsights.com` for its results.
- Two things in the Cloudflare account are not in Git: the Web Analytics site, and a configuration rule in the
  zone that sets `disable_rum`. With automatic installation off, Cloudflare still added its own copy of the
  script to the live page; the rule stopped that.
- The budgets on the live site leave room for the script: 12 KB and three requests to other hosts. In CI the
  page's own code keeps the budget of ADR-0024.
- The footer of the page says that Cloudflare measures loading speed. It no longer says that the page loads
  nothing from other sites.
- The tests replace the script with an empty one, and Lighthouse blocks it in CI. On the live site Lighthouse
  loads it, to count its cost, and blocks what it reports. So no test counts as a visit.

### Consequences

- Good, because largest contentful paint, layout shift and interaction to next paint come from real visits.
- Bad, because the page now runs a script from another host that this repository does not pin.
- Bad, because content blockers stop the script and very short visits end before it loads, so some visits are
  missing.

### Confirmation

- `scripts/site/site.spec.mjs` fails when the script is blocked by the policy or loads more than once, which is
  what happens if Cloudflare adds it as well.

## Pros and Cons of the Options

### Cloudflare adds the script

- Good, because this repository needs no code for it.
- Bad, because the page a visitor gets then differs from the one in this repository, and the tests in CI
  cannot see it.

### No measurement of visitors

- Good, because the page loads nothing from other hosts.
- Bad, because the lab is then the only source.
