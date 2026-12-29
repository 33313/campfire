import { unfocused } from "./focus.js";

export function dismiss(els, away, escape = away) {
  const trigger = els().at(-1);
  const down = (e) => { if (!els().some((el) => el?.contains(e.target))) away(); };
  const key = (e) => {
    if (e.key !== "Escape") return;
    e.stopPropagation();
    e.preventDefault();
    escape();
  };
  addEventListener("pointerdown", down, true);
  addEventListener("keydown", key, true);
  return () => {
    removeEventListener("pointerdown", down, true);
    removeEventListener("keydown", key, true);
    if (unfocused()) (trigger.querySelector("button") || trigger).focus({ preventScroll: true });
  };
}

export function under(anchor, width = 260) {
  const r = anchor.getBoundingClientRect();
  return { left: Math.max(8, Math.min(r.left, innerWidth - width - 8)), top: r.bottom + 4 };
}
