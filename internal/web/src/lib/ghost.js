import { ms } from "./motion.js";

const SWAY = 6;
const LIFT = 1.03;

export function lift(card, x, y, count = 1) {
  const box = card.getBoundingClientRect();
  const still = ms(1) === 0;
  const grip = { x: x - box.left, y: y - box.top };

  const el = card.cloneNode(true);
  el.classList.remove("selected", "focused", "dragging", "kindled");
  el.classList.add("ghost");
  el.removeAttribute("href");
  el.style.width = `${box.width}px`;
  el.style.transformOrigin = `${grip.x}px ${grip.y}px`;
  if (count > 1) el.insertAdjacentHTML("beforeend", `<span class="ghost-count">${count}</span>`);
  document.getElementById("app").append(el);

  let px = x, py = y, speed = 0, angle = 0, scale = 1, frame = 0;
  const place = () => {
    el.style.transform = `translate(${px - grip.x}px, ${py - grip.y}px) ` +
      `rotate(${angle}deg) scale(${scale})`;
  };
  const step = () => {
    if (!still) {
      angle += (Math.max(-SWAY, Math.min(SWAY, speed * 0.5)) - angle) * 0.2;
      scale += (LIFT - scale) * 0.3;
      speed *= 0.82;
    }
    place();
    frame = requestAnimationFrame(step);
  };
  step();

  return {
    move(x, y) { speed += x - px; px = x; py = y; },

    async land(rect) {
      cancelAnimationFrame(frame);
      const to = rect
        ? [{ transform: `translate(${rect.left}px, ${rect.top}px) rotate(0deg) scale(1)` }]
        : [{ opacity: 0 }];
      await el.animate(to, { duration: ms(rect ? 180 : 120), fill: "forwards",
        easing: "cubic-bezier(0.33, 1, 0.68, 1)" }).finished.catch(() => {});
      el.remove();
    },
  };
}
