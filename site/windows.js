const desk = document.getElementById('desk');
const windows = [...desk.querySelectorAll('.win')];
const root = document.documentElement;
const wide = matchMedia('(min-width: 75rem)');
const order = [...windows];

function put(win, x, y, w, h) {
  Object.assign(win.style, { left: `${x}px`, top: `${y}px`, width: `${w}px`, height: `${h}px` });
}

function box(win) {
  return [win.offsetLeft, win.offsetTop, win.offsetWidth, win.offsetHeight];
}

function front(win) {
  order.push(...order.splice(order.indexOf(win), 1));
  const [x, y, w, h] = box(win);
  const covered = order.filter((each) => {
    const [left, top, width, height] = box(each);
    const across = Math.min(left + width, x + w) - Math.max(left, x);
    const down = Math.min(top + height, y + h) - Math.max(top, y);
    return each !== win && across > 0 && down > 0 && across * down > (width * height) / 2;
  });
  order.push(...covered.map((each) => order.splice(order.indexOf(each), 1)[0]));
  order.forEach((each, index) => {
    each.style.zIndex = index + 1;
    each.classList.toggle('front', each === win);
  });
}

function move(win, x, y, w, h) {
  const area = desk.getBoundingClientRect();
  const left = Math.max(90 - w - area.left, Math.min(root.clientWidth - area.left - 90, x));
  const top = Math.max(-area.top - scrollY + 8, Math.min(desk.clientHeight - 40, y));
  put(win, left, top, w, h);
}

function follow(event, step) {
  const target = event.currentTarget;
  const from = [event.clientX, event.clientY];
  const drag = (next) => step(next.clientX - from[0], next.clientY - from[1]);
  const drop = () => {
    root.classList.remove('moving');
    target.removeEventListener('pointermove', drag);
  };
  target.setPointerCapture(event.pointerId);
  root.classList.add('moving');
  target.addEventListener('pointermove', drag);
  target.addEventListener('lostpointercapture', drop, { once: true });
}

function enlarge(win, big) {
  for (const each of windows) {
    const on = each === win && big;
    each.classList.toggle('big', on);
    each.querySelector('.max').setAttribute('aria-pressed', String(on));
  }
  root.classList.toggle('held', big);
}

for (const win of windows) {
  const title = win.querySelector('.title');
  const button = win.querySelector('.max');
  button.hidden = false;
  win.addEventListener('pointerdown', () => front(win));
  win.addEventListener('focusin', () => front(win));
  title.addEventListener('pointerdown', (event) => {
    if (!wide.matches || event.button !== 0 || event.target.closest('button') || win.classList.contains('big')) return;
    const [x, y, w, h] = box(win);
    follow(event, (dx, dy) => move(win, x + dx, y + dy, w, h));
  });
  title.addEventListener('dblclick', (event) => {
    if (!event.target.closest('button')) enlarge(win, !win.classList.contains('big'));
  });
  title.addEventListener('keydown', (event) => {
    const step = { ArrowLeft: [-24, 0], ArrowRight: [24, 0], ArrowUp: [0, -24], ArrowDown: [0, 24] }[event.key];
    if (!step || !wide.matches || event.target !== title || win.classList.contains('big')) return;
    event.preventDefault();
    const [x, y, w, h] = box(win);
    if (event.shiftKey) put(win, x, y, Math.max(280, w + step[0]), Math.max(110, h + step[1]));
    else move(win, x + step[0], y + step[1], w, h);
  });
  win.querySelector('.corner').addEventListener('pointerdown', (event) => {
    if (!wide.matches || win.classList.contains('big')) return;
    event.preventDefault();
    const [x, y, w, h] = box(win);
    follow(event, (dx, dy) => put(win, x, y, Math.max(280, w + dx), Math.max(110, h + dy)));
  });
  button.addEventListener('click', () => enlarge(win, !win.classList.contains('big')));
}

function settle() {
  for (const win of windows) {
    win.querySelector('.title').tabIndex = wide.matches ? 0 : -1;
    for (const side of ['left', 'top', 'width', 'height']) win.style[side] = '';
  }
}

let width = innerWidth;
addEventListener('resize', () => {
  if (innerWidth === width) return;
  width = innerWidth;
  settle();
});
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape') enlarge(null, false);
});
document.addEventListener('cluster', () => {
  if (!root.classList.contains('held')) front(document.getElementById('clusterwin'));
});
settle();
