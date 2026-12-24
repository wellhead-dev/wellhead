'use strict';

const parserOpts = {
  noteKeywords: ['BREAKING CHANGE', 'BREAKING CHANGES', 'BREAKING'],
  // A major update of a dependency (`fix(deps)!:`) is not a breaking change of wellhead.
  breakingHeaderPattern: '^(\\w*)(?:\\((?!deps\\))([^)]*)\\))?!: (.+)$',
};

const releaseRules = [
  // Before v1 a breaking change cuts a minor. Making this `major` is the decision to release v1.0.0.
  { breaking: true, release: 'minor' },
  { revert: true, release: 'patch' },
  { type: 'feat', release: 'minor' },
  { type: 'fix', release: 'patch' },
  { type: 'perf', release: 'patch' },
  { type: 'refactor', release: 'patch' },
  { type: 'chore', scope: 'deps', release: 'patch' },
  { type: 'build', scope: 'deps', release: 'patch' },
];

const types = [
  { type: 'chore', scope: 'deps', section: 'Dependencies' },
  { type: 'build', scope: 'deps', section: 'Dependencies' },
  { type: 'feat', section: 'Added' },
  { type: 'fix', section: 'Fixed' },
  { type: 'perf', section: 'Performance' },
  { type: 'refactor', section: 'Changed' },
  { type: 'revert', section: 'Reverts' },
  { type: 'docs', section: 'Docs' },
  { type: 'test', section: 'Tests' },
  { type: 'build', section: 'Build' },
  { type: 'ci', section: 'CI' },
  { type: 'style', section: 'Style' },
  { type: 'chore', section: 'Internal' },
];

module.exports = {
  branches: ['main', { name: 'development', prerelease: 'rc', channel: false }],
  tagFormat: 'v${version}',
  plugins: [
    ['@semantic-release/commit-analyzer', { preset: 'conventionalcommits', releaseRules, parserOpts }],
    ['@semantic-release/release-notes-generator', { preset: 'conventionalcommits', presetConfig: { types }, parserOpts }],
    ['@semantic-release/exec', { successCmd: 'echo "tag=${nextRelease.gitTag}" >> "$GITHUB_OUTPUT"' }],
    ['@semantic-release/github', { successComment: false, failComment: false, releasedLabels: false }],
  ],
};
