const runs = JSON.parse(document.getElementById('runs').textContent);
const holes = [...document.querySelectorAll('.hole')];
const held = document.getElementById('held');
const output = document.querySelector('#output code');
const code = document.getElementById('code');
const meaning = document.getElementById('meaning');
const words = ['none', 'one', 'two', 'three'];

function show() {
  const values = holes.map((hole) => hole.getAttribute('aria-pressed') === 'true');
  const count = values.filter(Boolean).length;
  const missing = holes.length - count;
  output.textContent = runs[values.map(Number).join('')];
  held.textContent = words[count];
  code.textContent = missing ? '1' : '0';
  meaning.textContent = missing
    ? `${missing} of 3 values ${missing === 1 ? 'is' : 'are'} missing. A CI job stops here.`
    : 'All 3 values are in the vault. The install can go ahead.';
}

for (const hole of holes) {
  hole.disabled = false;
  hole.addEventListener('click', () => {
    hole.parentElement.classList.add('used');
    const pressed = hole.getAttribute('aria-pressed') !== 'true';
    hole.setAttribute('aria-pressed', String(pressed));
    hole.querySelector('.state').textContent = pressed ? 'in the vault' : 'missing';
    show();
  });
}
document.getElementById('hint').classList.add('ready');
