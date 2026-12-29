import { press } from "./press.js";

const EDGE = 48;
const EDGE_SPEED = 1100;

export const grabs = (e) => e.button === 0 && !(e.metaKey || e.ctrlKey || e.shiftKey);

function pull(at, lo, hi, beyond) {
  const zone = Math.min(EDGE, (hi - lo) / 4);
  const depth = at < lo + zone ? (at - lo - zone) / zone : at > hi - zone ? (at - hi + zone) / zone : 0;
  if (!beyond && Math.abs(depth) > 1 + EDGE / zone) return 0;
  return Math.sign(depth) * Math.min(1, Math.abs(depth)) ** 2;
}

export function gapAt(els, held, y, space = 0) {
  let after = 0, before = 0, edge = null;
  for (const el of els) {
    const id = +el.dataset.id;
    if (held.includes(id)) continue;
    const box = el.getBoundingClientRect();
    if (y < box.top + box.height / 2) { before = id; edge = box.top - space; break; }
    after = id; edge = box.bottom + space;
  }
  return { after, before, edge };
}

export function createDrag({ edges, aim, lift, move, drop }) {
  let drag = $state(null);
  let scrolling = 0, last = 0, pointer = { x: 0, y: 0 };
  const carry = { x: 0, y: 0 };

  const follow = () => { drag.target = aim(pointer, drag.ids); };

  function autoscroll(now) {
    if (!drag?.live) { scrolling = 0; last = 0; return; }
    const dt = last ? Math.min(now - last, 50) / 1000 : 0;
    last = now;
    let moved = false;
    for (const { el, axis, beyond, rounded } of edges()) {
      const r = el.getBoundingClientRect();
      const speed = axis === "y" ? pull(pointer.y, r.top, r.bottom, beyond) : pull(pointer.x, r.left, r.right, beyond);
      const want = speed * EDGE_SPEED * dt + carry[axis];
      const by = rounded ? Math.round(want) : Math.trunc(want);
      carry[axis] = speed && !rounded ? want - by : 0;
      if (!by) continue;
      const side = axis === "y" ? "scrollTop" : "scrollLeft";
      const was = el[side];
      el[side] += by;
      moved ||= el[side] !== was;
    }
    if (moved) follow();
    scrolling = requestAnimationFrame(autoscroll);
  }

  function grab(e, ids) {
    drag = { ids, live: false, target: null };
    press(e, {
      lift: () => {
        drag.live = true;
        lift?.(e, ids);
      },
      move: (m) => {
        pointer = { x: m.clientX, y: m.clientY };
        move?.(pointer);
        follow();
        if (!scrolling) scrolling = requestAnimationFrame(autoscroll);
      },
      end: (cancelled) => {
        const { live, target } = drag;
        drag = null;
        if (live) drop(cancelled ? null : target, ids);
      },
    });
  }

  return {
    grab,
    get held() { return !!drag; },
    get target() { return drag?.target; },
    carries: (id) => !!drag?.live && drag.ids.includes(id),
  };
}
