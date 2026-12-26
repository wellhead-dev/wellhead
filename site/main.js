for (const box of document.querySelectorAll('.copy')) {
  const button = box.querySelector('button');
  button.hidden = !navigator.clipboard;
  button.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(box.querySelector('code').textContent);
      button.textContent = 'Copied';
    } catch {
      getSelection().selectAllChildren(box.querySelector('code'));
      button.textContent = 'Selected';
    }
    setTimeout(() => { button.textContent = 'Copy'; }, 2000);
  });
}

const missing = 'helm template shop ./shop | wellhead missing --mount vault=secret -';
const render = 'helm template shop ./shop > shop.yaml';
const seed = 'wellhead seed -f shop.yaml --mount vault=secret --missing';
const words = [missing, render, seed, 'helm install shop ./shop', 'kubectl get pods', 'kubectl get externalsecret', 'wellhead missing', 'wellhead inventory shop.yaml', 'wellhead lint ./shop', 'wellhead help', 'cat shop/templates/secrets.yaml', 'ls', 'help', 'clear', 'reset'];
const marks = /(SecretSyncedError|CreateContainerConfigError|(?<!\d )\brejected\b|\bmissing\b(?= {2})|\bFalse\b|\bcancelled\b)|(\baccepted\b|\bSecretSynced\b|\bRunning\b|\bdeployed\b|\bwrote\b|\bTrue\b)/g;

const screen = document.getElementById('screen');
const log = document.getElementById('log');
const line = document.getElementById('line');
const command = document.getElementById('command');
const ask = document.getElementById('ask');
const next = document.getElementById('next');
const pod = document.getElementById('pod');
const caret = document.getElementById('caret');
const mode = document.getElementById('mode');
const frame = document.getElementById('window');
const grow = document.getElementById('grow');
const still = matchMedia('(prefers-reduced-motion: reduce)');

let state = { installed: false, rendered: false, pod: '', values: [{ present: true }, { present: false }, { present: false }] };
let question = null;
let engine = null;
let busy = false;
let block = null;
const queue = [];
const history = [];
let recalled = 0;
let typing = false;

function print(text, kind) {
  if (!block) {
    block = document.createElement('pre');
    log.append(block);
  }
  const target = kind ? document.createElement(kind) : block;
  let from = 0;
  for (const match of kind ? [] : text.matchAll(marks)) {
    const mark = document.createElement('span');
    mark.className = match[1] ? 'no' : 'yes';
    mark.textContent = match[0];
    target.append(text.slice(from, match.index), mark);
    from = match.index + match[0].length;
  }
  target.append(text.slice(from));
  if (kind) block.append(target);
  screen.scrollTop = screen.scrollHeight;
}

function table(output) {
  output.className = 'table';
  output.tabIndex = 0;
}

function show() {
  let news = '';
  for (const value of state.values) {
    const row = value.field && document.querySelector(`[data-value="${value.secret}/${value.field}"]`);
    if (!row) continue;
    if (value.present && row.className === 'out') news = 'yes';
    row.className = value.present ? 'in' : 'out';
    row.querySelector('i').textContent = value.present ? 'stored' : 'missing';
  }
  const health = { '': 'none', Running: 'yes' }[state.pod] ?? 'no';
  if (health !== pod.className && health !== 'none') news = health;
  if (news) document.dispatchEvent(new CustomEvent('wellhead', { detail: news }));
  pod.className = health;
  pod.textContent = state.pod ? `pod/shop ${state.pod}` : 'Nothing installed yet';
}

function suggestions() {
  if (question) {
    return question.label.startsWith('password')
      ? [['Type a password', ['correct-horse-battery']], ['Type one that is too short', ['1234']]]
      : [['Paste the right key', ['demo-mail-key']], ['Paste a wrong key', ['not-the-key']]];
  }
  const complete = state.values.every((value) => value.present);
  if (!complete) {
    const fill = ['Fill in what is missing', state.rendered ? [seed] : [render, seed]];
    return state.installed
      ? [fill, ['Ask Kubernetes why', ['kubectl get externalsecret']], ['Ask wellhead why', [missing]]]
      : [fill, ['Install without checking', ['helm install shop ./shop', 'kubectl get pods']]];
  }
  if (!state.installed) return [['Install the chart', ['helm install shop ./shop', 'kubectl get pods']], ['Check again', [missing]]];
  if (state.pod === 'Running') return [['Look at the pod', ['kubectl get pods']], ['Start over', ['reset']]];
  return [['Look at the pod', ['kubectl get pods']]];
}

function offer() {
  next.replaceChildren(...suggestions().map(([label, lines]) => {
    const button = document.createElement('button');
    button.type = 'button';
    button.textContent = label;
    button.addEventListener('click', () => {
      if (typing || (busy && !question)) return;
      queue.push(...lines);
      advance();
      command.focus({ preventScroll: true });
    });
    return button;
  }));
}

function prompt() {
  ask.textContent = question ? question.label : '$';
  line.classList.toggle('hidden', Boolean(question?.hidden));
  line.classList.toggle('waiting', busy && !question);
  line.classList.toggle('asking', Boolean(question));
  mode.textContent = question ? 'waiting for you' : busy ? 'running' : 'ready';
  command.setAttribute('aria-label', question ? question.label : 'Command');
  place();
  offer();
  screen.scrollTop = screen.scrollHeight;
}

function place() {
  const at = question?.hidden ? 0 : command.selectionStart ?? command.value.length;
  caret.style.left = `calc(${at}ch - ${command.scrollLeft}px)`;
}

const pause = (time) => new Promise((resolve) => { setTimeout(resolve, time); });

async function advance() {
  if (queue.length === 0 || typing || (busy && !question)) return;
  const text = queue.shift();
  if (!question?.hidden && !still.matches) {
    typing = true;
    const step = Math.max(1, Math.round(text.length / 28));
    for (let end = step; typing && end < text.length + step; end += step) {
      command.value = text.slice(0, end);
      command.scrollLeft = command.scrollWidth;
      place();
      await pause(16);
    }
    if (!typing) return;
    await pause(140);
    typing = false;
  }
  enter(text);
}

async function replay() {
  const code = document.getElementById('first-run');
  const whole = [...code.childNodes];
  const [typed, ...rest] = whole;
  const text = typed.textContent;
  let stopped = false;
  const stop = () => { stopped = true; };
  frame.addEventListener('pointerdown', stop, { once: true });
  frame.addEventListener('focusin', stop, { once: true });
  log.setAttribute('aria-live', 'off');
  line.classList.add('waiting');
  code.replaceChildren(typed);
  for (let end = 2; !stopped && end <= text.length; end += 2) {
    typed.textContent = text.slice(0, end);
    await pause(22);
  }
  typed.textContent = text;
  if (!stopped) await pause(260);
  code.replaceChildren(typed, ...rest);
  line.classList.toggle('waiting', busy);
  log.removeAttribute('aria-live');
}

async function load() {
  const response = await fetch('/terminal/wellhead.wasm.bin');
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  const total = Number(response.headers.get('content-length'));
  let received = 0;
  const counted = response.body.pipeThrough(new TransformStream({
    transform(chunk, controller) {
      received += chunk.length;
      ask.textContent = total ? `loading wellhead ${Math.min(100, Math.round((received / total) * 100))}%` : 'loading wellhead';
      controller.enqueue(chunk);
    },
  }));
  const bytes = new Response(counted.pipeThrough(new DecompressionStream('gzip')), { headers: { 'content-type': 'application/wasm' } });
  await new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = '/terminal/wasm_exec.js';
    script.onload = resolve;
    script.onerror = () => reject(new Error('wasm_exec.js did not load'));
    document.head.append(script);
  });
  const go = new globalThis.Go();
  const { instance } = await WebAssembly.instantiateStreaming(bytes, go.importObject);
  await new Promise((resolve, reject) => {
    globalThis.wellheadPage = {
      write: print,
      failed: (reason) => reject(new Error(reason)),
      ready: resolve,
      ask: (label, hidden) => new Promise((settle) => {
        question = { label, hidden, settle };
        prompt();
        advance();
      }),
      finished(code, json) {
        state = JSON.parse(json);
        busy = false;
        if (/^(EXTERNALSECRET|NAME) {2}/m.test(block?.textContent)) table(block);
        show();
        prompt();
        advance();
      },
    };
    go.run(instance);
  });
  prompt();
}

function start() {
  engine ??= load().catch((error) => {
    engine = null;
    throw error;
  });
  return engine;
}

async function enter(text) {
  command.value = '';
  if (question) {
    const { label, hidden, settle } = question;
    question = null;
    print(`${label}${hidden ? '' : text}\n`);
    prompt();
    settle(text);
    return;
  }
  block = null;
  print(`$ ${text}\n`, 'b');
  const name = text.trim();
  if (name) {
    history.push(text);
    recalled = history.length;
  }
  if (name === 'clear') {
    log.replaceChildren();
    block = null;
  } else if (name === 'reset') {
    location.hash = '';
    location.reload();
    return;
  } else if (name) {
    busy = true;
    prompt();
    try {
      await start();
      globalThis.wellheadPage.run(name);
      return;
    } catch (error) {
      queue.length = 0;
      busy = false;
      print(`The terminal could not load: ${error.message}. Try again, or install wellhead below.\n`);
    }
  }
  prompt();
  advance();
}

line.addEventListener('submit', (event) => {
  event.preventDefault();
  if (!typing && (question || !busy)) enter(command.value);
});
command.addEventListener('focus', () => { start().catch(() => {}); }, { once: true });
command.addEventListener('keydown', (event) => {
  if (event.ctrlKey && event.key === 'c' && command.selectionStart === command.selectionEnd) {
    event.preventDefault();
    queue.length = 0;
    typing = false;
    if (question) {
      const { label, settle } = question;
      question = null;
      print(`${label}^C\n`);
      settle(null);
    }
    command.value = '';
  } else if (event.ctrlKey && event.key === 'l') {
    event.preventDefault();
    log.replaceChildren();
    block = null;
  } else if (!question && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) {
    event.preventDefault();
    recalled = Math.max(0, Math.min(history.length, recalled + (event.key === 'ArrowUp' ? -1 : 1)));
    command.value = history[recalled] ?? '';
  } else if (!question && event.key === 'Tab' && !event.shiftKey && command.value) {
    const match = words.find((word) => word.startsWith(command.value) && word !== command.value);
    if (match) {
      event.preventDefault();
      command.value = match;
    }
  }
});
screen.addEventListener('click', (event) => {
  if (getSelection().isCollapsed && !(event.target instanceof Element && event.target.closest('.table'))) command.focus({ preventScroll: true });
});

if ('DecompressionStream' in globalThis && 'WebAssembly' in globalThis) {
  line.hidden = false;
  next.hidden = false;
  prompt();
  if (!still.matches && scrollY < 200) replay();
}

command.addEventListener('input', place);
document.addEventListener('selectionchange', place);

function resize(full) {
  frame.classList.toggle('full', full);
  document.documentElement.classList.toggle('held', full);
  grow.setAttribute('aria-pressed', String(full));
  grow.textContent = full ? 'Close full screen' : 'Full screen';
  for (const part of document.querySelectorAll('.skip, .bar, .hero, .real, .field ~ *, .foot')) part.inert = full;
  screen.scrollTop = screen.scrollHeight;
}
grow.hidden = false;
grow.addEventListener('click', () => resize(!frame.classList.contains('full')));
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape' && frame.classList.contains('full')) resize(false);
});
