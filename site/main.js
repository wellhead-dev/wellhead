const runs = JSON.parse(document.getElementById('runs').textContent);
const holes = [...document.querySelectorAll('.hole')];
const output = document.querySelector('#output code');
const verdict = document.getElementById('verdict');

function show() {
  const values = holes.map((hole) => hole.getAttribute('aria-pressed') === 'true');
  output.textContent = runs[values.map(Number).join('')];
  verdict.textContent = values.every(Boolean)
    ? 'Nothing is missing, so the install can go ahead.'
    : 'Values are missing, so a CI job stops here.';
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
