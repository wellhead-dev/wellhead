const url = process.env.SITE_URL ?? 'http://localhost:8787/';

module.exports = {
  url,
  local: !process.env.SITE_URL,
  command: 'cd ../.. && scripts/site/node_modules/.bin/wrangler dev --port 8787',
};
