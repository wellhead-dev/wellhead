const { url, local, command } = require('./serve.cjs');

const measuring = local ? { bytes: 0, requests: 1 } : { bytes: 12_000, requests: 3 };

const most = (maxNumericValue) => ['error', { maxNumericValue, aggregationMethod: 'median-run' }];
const all = ['error', { minScore: 1, aggregationMethod: 'median-run' }];

module.exports = {
  ci: {
    collect: {
      url: [url],
      numberOfRuns: 5,
      settings: {
        chromeFlags: process.env.CHROME_FLAGS ?? '',
        blockedUrlPatterns: [local ? '*cloudflareinsights.com*' : '*://cloudflareinsights.com/*'],
      },
      ...(local && { startServerCommand: command, startServerReadyPattern: 'Ready on', startServerReadyTimeout: 180000 }),
    },
    assert: {
      assertions: {
        'largest-contentful-paint': most(1500),
        'first-contentful-paint': most(1500),
        'cumulative-layout-shift': most(0.05),
        'total-blocking-time': most(100),
        'resource-summary:document:size': most(20_000),
        'resource-summary:script:size': most(20_000 + measuring.bytes),
        'resource-summary:stylesheet:size': most(10_000),
        'resource-summary:font:size': most(60_000),
        'resource-summary:total:size': most(110_000),
        'resource-summary:third-party:count': most(measuring.requests),
        'categories:accessibility': all,
        'categories:best-practices': all,
        'categories:seo': all,
      },
    },
    upload: { target: 'filesystem', outputDir: '../../dist/lighthouse' },
  },
};
