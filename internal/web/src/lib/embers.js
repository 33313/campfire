const still = matchMedia("(prefers-reduced-motion: reduce)");

const RAMP = ["--bright", "--accent-hover", "--accent", "--alert", "--faint"];
let ramp = null;
const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.trim().slice(i, i + 2), 16));
function heat(t) {
  ramp ||= RAMP.map((v) => rgb(getComputedStyle(document.documentElement).getPropertyValue(v)));
  const x = (1 - Math.max(0, Math.min(1, t))) * (ramp.length - 1);
  const i = Math.min(ramp.length - 2, Math.floor(x));
  const f = x - i;
  return ramp[i].map((c, k) => Math.round(c + (ramp[i + 1][k] - c) * f));
}

let canvas = null, ctx = null, frame = 0, last = 0;
const embers = [];
const carriers = [];

function surface() {
  if (canvas) return;
  ramp = null;
  canvas = document.createElement("canvas");
  canvas.className = "embers";
  document.body.append(canvas);
  ctx = canvas.getContext("2d");
  const fit = () => {
    const dpr = devicePixelRatio || 1;
    canvas.width = innerWidth * dpr; canvas.height = innerHeight * dpr;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.lineCap = "square";
  };
  fit();
  addEventListener("resize", fit);
  canvas.fit = fit;
}

export function burnRejected(node) {
  if (still.matches) return { duration: 0 };
  const box = node.getBoundingClientRect();
  if (box.bottom > 0 && box.top < innerHeight && box.right > 0 && box.left < innerWidth) {
    surface();
    const first = embers.length;
    burst(box.left, box.top, box.width, Math.min(20, box.height), 14, 0.45);
    for (let i = first; i < embers.length; i++) embers[i].life *= 0.35;
    if (!frame) { last = performance.now(); frame = requestAnimationFrame(step); }
  }
  return {
    duration: 280,
    css: (t) => {
      const edge = (1 - t) * 100;
      const y = (offset) => Math.max(0, Math.min(100, edge + offset));
      return `pointer-events:none;opacity:${t};filter:sepia(${1 - t});clip-path:polygon(` +
        `0 ${y(0)}%,18% ${y(-5)}%,38% ${y(4)}%,57% ${y(-4)}%,80% ${y(5)}%,100% ${y(-2)}%,100% 100%,0 100%)`;
    },
  };
}

function burst(x, y, w, h, n, power = 1) {
  for (let i = 0; i < n; i++) {
    embers.push({
      x: x + Math.random() * w, y: y + Math.random() * h,
      vx: (Math.random() - 0.5) * 90 * power,
      vy: -(90 + Math.random() * 190) * power,
      age: -Math.random() * 0.12, life: 0.6 + Math.random() * 0.8,
      size: Math.random() < 0.25 ? 1 : 1.5 + Math.random() * 2.2,
      seed: Math.random() * 100,
    });
  }
}

function draw(x, y, size, t, alpha) {
  const [r, g, b] = heat(t);
  const glow = size * 2.4;
  ctx.fillStyle = `rgba(${r},${g},${b},${alpha * 0.25})`;
  ctx.fillRect(x - glow / 2, y - glow / 2, glow, glow);
  ctx.fillStyle = `rgba(${r},${g},${b},${alpha})`;
  ctx.fillRect(x - size / 2, y - size / 2, size, size);
}

function step(now) {
  const dt = Math.min(0.05, (now - last) / 1000 || 0.016);
  last = now;
  ctx.clearRect(0, 0, innerWidth, innerHeight);
  ctx.globalCompositeOperation = "lighter";

  for (let i = embers.length - 1; i >= 0; i--) {
    const e = embers[i];
    e.age += dt;
    if (e.age < 0) continue;
    if (e.age > e.life) { embers.splice(i, 1); continue; }
    e.vy -= 40 * dt;
    e.vx += Math.sin(e.age * 7 + e.seed) * 220 * dt;
    const drag = Math.pow(0.08, dt);
    e.vx *= drag; e.vy *= Math.pow(0.35, dt);
    e.x += e.vx * dt; e.y += e.vy * dt;
    const t = 1 - e.age / e.life;
    const flicker = 0.6 + 0.4 * Math.sin(e.age * 38 + e.seed * 3);
    draw(e.x, e.y, e.size * (0.45 + 0.55 * t), 0.05 + 0.72 * t, Math.min(1, t * 2) * flicker);
  }

  for (let i = carriers.length - 1; i >= 0; i--) {
    const c = carriers[i];
    c.age += dt;
    if (c.age < 0) continue;
    const u = Math.min(1, c.age / c.life);
    const k = u * u * (3 - 2 * u);
    const mx = c.to.x + (c.from.x - c.to.x) * 0.35;
    const my = Math.max(24, c.from.y - c.bend);
    const x = (1 - k) ** 2 * c.from.x + 2 * (1 - k) * k * mx + k ** 2 * c.to.x;
    const y = (1 - k) ** 2 * c.from.y + 2 * (1 - k) * k * my + k ** 2 * c.to.y;
    if (!c.done) c.trail.unshift([x, y]);
    for (let j = 1, run = 0; j < c.trail.length; j++) {
      run += Math.hypot(c.trail[j][0] - c.trail[j - 1][0], c.trail[j][1] - c.trail[j - 1][1]);
      if (run > 64) { c.trail.length = j + 1; break; }
    }
    for (let j = 1; j < c.trail.length; j++) {
      const f = 1 - j / c.trail.length;
      const [r, g, b] = heat(0.3 + 0.65 * f);
      ctx.strokeStyle = `rgba(${r},${g},${b},${0.85 * f})`;
      ctx.lineWidth = 0.6 + 2.8 * f;
      ctx.beginPath();
      ctx.moveTo(...c.trail[j - 1]);
      ctx.lineTo(...c.trail[j]);
      ctx.stroke();
    }
    if (!c.done) draw(x, y, 3.4, 1, 1);
    if (u >= 1 && !c.done) {
      c.done = true;
      roar();
      burst(c.to.x - 5, c.to.y - 4, 10, 6, 10, 0.55);
    }
    if (c.done) c.trail.pop();
    if (c.done && !c.trail.length) carriers.splice(i, 1);
  }

  if (embers.length || carriers.length) frame = requestAnimationFrame(step);
  else { removeEventListener("resize", canvas.fit); canvas.remove(); canvas = ctx = null; frame = 0; }
}

function roar() {
  const mark = document.querySelector(".sidebar .mark");
  if (!mark) return;
  mark.classList.remove("roar");
  void mark.getBoundingClientRect();
  mark.classList.add("roar");
  mark.addEventListener("animationend", () => mark.classList.remove("roar"), { once: true });
}

function play(el, cls) {
  if (!el) return;
  el.classList.remove(cls);
  void el.offsetWidth;
  el.classList.add(cls);
  el.addEventListener("animationend", () => el.classList.remove(cls), { once: true });
}

export function kindle(card, delay = 0) {
  if (still.matches || !card) return;
  play(card, "kindled");
  play(card.closest(".column")?.querySelector(".column-count"), "bump");

  const box = card.getBoundingClientRect();
  surface();
  burst(box.left + 8, box.top + box.height * 0.25, box.width - 16, box.height * 0.6, 26);

  const mark = document.querySelector(".sidebar .mark")?.getBoundingClientRect();
  if (mark) {
    carriers.push({
      from: { x: box.left + box.width / 2, y: box.top + 6 },
      to: { x: mark.left + mark.width / 2, y: mark.top + mark.height * 0.55 },
      bend: 110 + Math.random() * 50, age: -0.18 - delay, life: 0.62, trail: [], done: false,
    });
  }
  if (!frame) { last = performance.now(); frame = requestAnimationFrame(step); }
}
