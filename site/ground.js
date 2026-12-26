const vertex = `#version 300 es
in vec2 at;
void main() { gl_Position = vec4(at, 0.0, 1.0); }`;

const fragment = `#version 300 es
precision highp float;
uniform vec2 well;
uniform vec2 pointer;
uniform float unit;
uniform float dpr;
uniform float time;
uniform float ring;
uniform vec3 tint;
out vec4 color;

float hash(vec2 p) {
  p = fract(p * vec2(123.34, 456.21));
  p += dot(p, p + 45.32);
  return fract(p.x * p.y);
}
float noise(vec2 p) {
  vec2 i = floor(p), f = fract(p);
  f = f * f * f * (f * (f * 6.0 - 15.0) + 10.0);
  return mix(mix(hash(i), hash(i + vec2(1, 0)), f.x), mix(hash(i + vec2(0, 1)), hash(i + vec2(1, 1)), f.x), f.y);
}
float height(vec2 p) {
  float sum = 0.0, part = 0.56;
  mat2 turn = mat2(0.8, 0.6, -0.6, 0.8);
  vec2 q = p * 1.15 + vec2(time * 0.011, time * 0.007);
  for (int i = 0; i < 4; i++) { sum += part * noise(q); q = turn * q * 2.03 + 7.3; part *= 0.46; }
  float away = length((p - well) * vec2(0.62, 1.0));
  sum -= 0.62 * exp(-away * away * 2.2);
  if (ring >= 0.0) {
    float front = away - ring * 2.6;
    sum += 0.075 * exp(-front * front * 60.0) * (1.0 - ring);
  }
  return sum;
}
float contour(float level, float width) {
  float edge = fwidth(level);
  return 1.0 - smoothstep(edge * width, edge * (width + 1.1), abs(fract(level - 0.5) - 0.5));
}
void main() {
  vec2 p = gl_FragCoord.xy / unit;
  float e = 1.4 / unit * 4.0;
  float h = height(p);
  vec3 normal = normalize(vec3(h - height(p + vec2(e, 0)), h - height(p + vec2(0, e)), e * 1.15));
  float away = length((p - well) * vec2(0.62, 1.0));
  float glow = exp(-away * away * 1.5);
  vec3 toWell = normalize(vec3(well - p, 0.42));
  float lit = max(dot(normal, toWell), 0.0);
  float rim = max(dot(normal, normalize(vec3(-0.5, 0.8, 0.45))), 0.0);
  vec3 ink = vec3(0.020, 0.027, 0.043);
  vec3 cobalt = vec3(0.059, 0.345, 0.918);
  vec3 base = ink + cobalt * (0.62 * lit * lit * (0.18 + glow)) + vec3(0.10, 0.13, 0.19) * rim * rim * 0.55;
  float fine = contour(h * 30.0, 0.3);
  float bold = contour(h * 5.2, 0.7);
  vec3 stroke = mix(vec3(0.26, 0.38, 0.62), vec3(0.50, 0.70, 1.0), glow);
  base += stroke * fine * (0.20 + 0.34 * glow + 0.10 * lit);
  base += stroke * bold * (0.26 + 0.50 * glow);
  vec2 cell = (fract((p - well) * 7.0 + 0.5) - 0.5) / 7.0 * unit;
  float arm = 4.5 * dpr;
  float cross = step(max(abs(cell.x), abs(cell.y)), arm) * step(min(abs(cell.x), abs(cell.y)), 0.5 * dpr);
  base += vec3(0.55, 0.70, 1.0) * cross * (0.16 + 0.4 * glow);
  float near = exp(-dot(p - pointer, p - pointer) * 26.0);
  base += stroke * (fine * 0.55 + bold * 0.5) * near;
  if (ring >= 0.0) {
    float front = away - ring * 2.6;
    float wave = exp(-front * front * 34.0) * (1.0 - ring);
    base = mix(base, base * 0.5 + tint * (0.16 + 0.9 * fine + 0.9 * bold), wave * 0.85);
  }
  base += (hash(gl_FragCoord.xy) - 0.5) / 128.0;
  color = vec4(base, 1.0);
}`;

function ground(canvas, target) {
  const gl = canvas.getContext('webgl2', { alpha: false, antialias: false, powerPreference: 'low-power' });
  if (!gl) return;
  const program = gl.createProgram();
  for (const [kind, source] of [[gl.VERTEX_SHADER, vertex], [gl.FRAGMENT_SHADER, fragment]]) {
    const shader = gl.createShader(kind);
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    gl.attachShader(program, shader);
  }
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return;
  gl.useProgram(program);
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  gl.enableVertexAttribArray(0);
  gl.bindAttribLocation(program, 0, 'at');
  gl.vertexAttribPointer(gl.getAttribLocation(program, 'at'), 2, gl.FLOAT, false, 0, 0);
  const uniform = Object.fromEntries(['dpr', 'well', 'pointer', 'unit', 'time', 'ring', 'tint'].map((name) => [name, gl.getUniformLocation(program, name)]));
  const still = matchMedia('(prefers-reduced-motion: reduce)');
  const tints = { yes: [0.5, 0.89, 0.69], no: [1, 0.56, 0.49] };
  let scale = 1;
  let unit = 1;
  let visible = true;
  let last = 0;
  let clock = 40;
  let started = -1;
  let pointer = [-9, -9];
  let aim = null;
  let slow = 0;

  function measure() {
    const box = canvas.getBoundingClientRect();
    const goal = target.getBoundingClientRect();
    scale = Math.min(devicePixelRatio, 1.5);
    canvas.width = Math.round(box.width * scale);
    canvas.height = Math.round(box.height * scale);
    gl.viewport(0, 0, canvas.width, canvas.height);
    unit = Math.max(520, Math.min(box.width, 1500) * 0.6) * scale;
    gl.uniform1f(uniform.unit, unit);
    gl.uniform1f(uniform.dpr, scale);
    gl.uniform2f(uniform.well, ((goal.left - box.left + goal.width / 2) * scale) / unit, ((box.bottom - goal.top - goal.height * 0.42) * scale) / unit);
    draw(performance.now());
  }

  function draw(now) {
    const ring = started < 0 ? -1 : (now - started) / 1500;
    if (ring >= 1) started = -1;
    gl.uniform1f(uniform.time, clock);
    gl.uniform1f(uniform.ring, ring >= 1 ? -1 : ring);
    gl.uniform2f(uniform.pointer, ...pointer);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  }

  function frame(now) {
    if (!visible || document.hidden || still.matches || slow > 12) {
      last = 0;
      return;
    }
    requestAnimationFrame(frame);
    if (last && now - last < 30) return;
    slow = last && now - last > 90 ? slow + 1 : Math.max(0, slow - 1);
    clock += last ? Math.min(now - last, 100) / 1000 : 0;
    last = now;
    if (aim) pointer = pointer[0] < -5 ? aim : pointer.map((value, axis) => value + (aim[axis] - value) * 0.18);
    draw(now);
  }

  function wake() {
    slow = 0;
    if (last === 0) requestAnimationFrame(frame);
  }

  new ResizeObserver(measure).observe(canvas);
  new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    wake();
  }).observe(canvas);
  document.addEventListener('visibilitychange', wake);
  still.addEventListener('change', wake);
  canvas.parentElement.addEventListener('pointermove', (event) => {
    if (event.pointerType !== 'mouse') return;
    const box = canvas.getBoundingClientRect();
    aim = [((event.clientX - box.left) * scale) / unit, ((box.bottom - event.clientY) * scale) / unit];
  });
  document.addEventListener('wellhead', (event) => {
    if (still.matches) return;
    gl.uniform3f(uniform.tint, ...tints[event.detail]);
    started = performance.now();
  });
  canvas.classList.add('drawn');
}

ground(document.getElementById('ground'), document.getElementById('window'));
