'use strict';

const assert = require('node:assert/strict');
const { execFileSync, spawn, spawnSync } = require('node:child_process');
const fs = require('node:fs');
const http = require('node:http');
const os = require('node:os');
const path = require('node:path');
const { after, before, test } = require('node:test');

const ROOT = path.resolve(__dirname, '../..');
const SEMANTIC_RELEASE = path.join(__dirname, 'node_modules/semantic-release/bin/semantic-release.js');
const COMMIT_HEADERS_CHECK = path.join(ROOT, 'scripts/commit-headers-check.sh');
const REPOSITORY = 'wellhead-dev/wellhead';
const FORGE_URL = `https://github.com/${REPOSITORY}`;

let api;
let apiUrl;
let scratch;
let releases;

function answer(request, response, body) {
  const route = `${request.method} ${request.url}`;
  const reply = (status, value) => {
    response.writeHead(status, { 'content-type': 'application/json' });
    response.end(JSON.stringify(value));
  };
  if (route === `GET /repos/${REPOSITORY}`) {
    return reply(200, { permissions: { push: true }, clone_url: `${FORGE_URL}.git`, full_name: REPOSITORY });
  }
  if (route === `POST /repos/${REPOSITORY}/releases`) {
    releases.push(JSON.parse(body));
    return reply(201, { id: 1, html_url: `${FORGE_URL}/releases/1`, upload_url: `${apiUrl}/upload{?name,label}` });
  }
  return reply(404, { message: `unexpected ${route}` });
}

before(async () => {
  scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'wellhead-release-'));
  api = http.createServer((request, response) => {
    const chunks = [];
    request.on('data', (chunk) => chunks.push(chunk));
    request.on('end', () => answer(request, response, Buffer.concat(chunks).toString('utf8')));
  });
  await new Promise((resolve) => api.listen(0, '127.0.0.1', resolve));
  apiUrl = `http://127.0.0.1:${api.address().port}`;
});

after(() => {
  api.close();
  fs.rmSync(scratch, { recursive: true, force: true });
});

function fixture() {
  const directory = fs.mkdtempSync(path.join(scratch, 'repository-'));
  const remote = path.join(directory, 'remote.git');
  const checkout = path.join(directory, 'checkout');
  const output = path.join(directory, 'output');
  const settings = Object.entries({
    'user.name': 'Release test',
    'user.email': 'release-test@example.invalid',
    'commit.gpgsign': 'false',
    'protocol.file.allow': 'always',
    [`url.${remote}.insteadOf`]: `https://x-access-token:not-a-token@github.com/${REPOSITORY}`,
    [`url.${directory}/needs-the-token/.insteadOf`]: 'https://github.com/',
  });
  const environment = {
    PATH: process.env.PATH,
    HOME: directory,
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_CONFIG_COUNT: String(settings.length),
    ...Object.fromEntries(
      settings.flatMap(([key, value], index) => [
        [`GIT_CONFIG_KEY_${index}`, key],
        [`GIT_CONFIG_VALUE_${index}`, value],
      ])
    ),
  };
  fs.mkdirSync(checkout);
  const git = (...args) => execFileSync('git', args, { cwd: checkout, env: environment, encoding: 'utf8' }).trim();
  git('init', '--quiet', '--bare', '-b', 'main', remote);
  git('init', '--quiet', '-b', 'main');
  git('remote', 'add', 'origin', FORGE_URL);
  fs.copyFileSync(path.join(ROOT, '.releaserc.cjs'), path.join(checkout, '.releaserc.cjs'));
  const commit = (message) => git('commit', '--quiet', '--allow-empty', '-m', message);
  commit('chore: start');
  git('tag', 'v0.4.0');
  git('switch', '--quiet', '-c', 'development');
  return {
    git,
    commit,
    checkHeaders: () =>
      spawnSync('bash', [COMMIT_HEADERS_CHECK, 'v0.4.0', 'HEAD'], { cwd: checkout, env: environment, encoding: 'utf8' }),
    async release(branch) {
      git('push', '--quiet', remote, 'main', 'development', '--tags');
      git('switch', '--quiet', branch);
      fs.writeFileSync(output, '');
      releases = [];
      const child = spawn(process.execPath, [SEMANTIC_RELEASE], {
        cwd: checkout,
        env: {
          ...environment,
          CI: 'true',
          GITHUB_ACTION: 'cut',
          GITHUB_ACTIONS: 'true',
          GITHUB_EVENT_NAME: 'push',
          GITHUB_REF: `refs/heads/${branch}`,
          GITHUB_REPOSITORY: REPOSITORY,
          GITHUB_API_URL: apiUrl,
          GITHUB_TOKEN: 'not-a-token',
          GITHUB_OUTPUT: output,
        },
      });
      let log = '';
      child.stdout.on('data', (chunk) => (log += chunk));
      child.stderr.on('data', (chunk) => (log += chunk));
      const status = await new Promise((resolve) => child.on('close', resolve));
      assert.equal(status, 0, log);
      const tags = git('ls-remote', '--tags', remote).split('\n').map((line) => line.split('refs/tags/')[1]);
      const development = git('ls-remote', remote, 'refs/heads/development').split('\t')[0];
      return { development, output: fs.readFileSync(output, 'utf8').trim(), tags, releases };
    },
  };
}

test('a feature on development cuts a candidate as a tag and a prerelease, with notes', async () => {
  const repository = fixture();
  repository.commit('feat(lint): read a directory');
  const merged = repository.git('rev-parse', 'HEAD');

  const result = await repository.release('development');

  assert.equal(result.output, 'tag=v0.5.0-rc.1');
  assert.deepEqual(result.tags, ['v0.4.0', 'v0.5.0-rc.1']);
  assert.equal(result.development, merged);
  assert.equal(result.releases.length, 1);
  assert.equal(result.releases[0].tag_name, 'v0.5.0-rc.1');
  assert.equal(result.releases[0].prerelease, true);
  assert.match(result.releases[0].body, /### Added\n\n\* \*\*lint:\*\* read a directory \(\[/);
});

test('a breaking change promoted to main cuts a stable minor, not v1', async () => {
  const repository = fixture();
  repository.commit('feat(cli)!: drop a flag\n\nBREAKING CHANGE: use the other flag');
  repository.git('switch', '--quiet', 'main');
  repository.git('merge', '--quiet', '--ff-only', 'development');

  const result = await repository.release('main');

  assert.equal(result.output, 'tag=v0.5.0');
  assert.equal(result.releases[0].prerelease, false);
  assert.match(result.releases[0].body, /BREAKING CHANGES[\s\S]*use the other flag/);
});

test("a dependency's major update cuts a patch", async () => {
  const repository = fixture();
  repository.commit('fix(deps)!: update a module to v2');

  assert.equal((await repository.release('development')).output, 'tag=v0.4.1-rc.1');
});

test('documentation, tests, workflows and chores cut nothing', async () => {
  const repository = fixture();
  for (const message of ['docs: a', 'test: b', 'ci(release): c', 'chore: d']) repository.commit(message);

  const result = await repository.release('development');

  assert.equal(result.output, '');
  assert.deepEqual(result.tags, ['v0.4.0']);
  assert.equal(result.releases.length, 0);
});

test('the pull request check accepts the headers semantic-release reads and names any other', () => {
  const repository = fixture();
  for (const message of ['feat: a', 'fix(deps)!: b', 'chore(main): c', 'Revert "feat: a"']) repository.commit(message);
  assert.equal(repository.checkHeaders().status, 0, repository.checkHeaders().stderr);

  for (const message of ['Fixed something', 'feta: a typo', 'fix:no space', 'fixup! feat: a']) {
    repository.commit(message);
    const refused = repository.checkHeaders();
    assert.equal(refused.status, 1, message);
    assert.ok(refused.stderr.includes(message), refused.stderr);
    repository.git('reset', '--quiet', '--hard', 'HEAD~1');
  }
});
