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

const steps = [...document.querySelectorAll('.steps button')];
const next = document.querySelector('.next');

function openScene(index) {
  steps.forEach((step, i) => {
    const scene = document.getElementById(`scene-${step.dataset.scene}`);
    scene.hidden = i !== index;
    scene.classList.toggle('shown', i === index);
    if (i === index) step.setAttribute('aria-current', 'step');
    else step.removeAttribute('aria-current');
  });
  const following = steps[(index + 1) % steps.length];
  next.firstChild.textContent = index + 1 < steps.length ? 'Next: ' : 'Again: ';
  next.querySelector('span').textContent = following.textContent;
  next.onclick = () => openScene((index + 1) % steps.length);
}

document.querySelector('.steps').hidden = false;
next.hidden = false;
steps.forEach((step, index) => step.addEventListener('click', () => openScene(index)));
openScene(0);
