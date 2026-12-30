import { tick } from "svelte";

const KEPT = 20;
const PATIENCE = 3000;
const SCROLLERS = [".main .body", ".main .board-scroll"];
const INPUTS = ["wheel", "pointerdown", "keydown"];

const places = new Map();
let read = null;
let returned = null;
let stopScrolling = () => {};

export function keepContents(fn) {
  read = fn;
  return () => { if (read === fn) read = null; };
}

export const returnedContents = () => returned?.contents;

export function forgetPlaces() {
  places.clear();
  returned = null;
}

export function leavePlace(entry) {
  stopScrolling();
  returned = null;
  places.delete(entry);
  places.set(entry, {
    contents: read?.(),
    scroll: SCROLLERS.map((s) => document.querySelector(s)).map((el) => [el?.scrollTop || 0, el?.scrollLeft || 0]),
  });
  if (places.size > KEPT) places.delete(places.keys().next().value);
}

export function returnTo(entry) {
  returned = places.get(entry) || null;
  if (returned) scrollBack(returned.scroll);
}

async function scrollBack(scroll) {
  const until = performance.now() + PATIENCE;
  let going = true;
  const stop = () => {
    going = false;
    for (const input of INPUTS) removeEventListener(input, stop, true);
  };
  stopScrolling = stop;
  for (const input of INPUTS) addEventListener(input, stop, { capture: true, passive: true });
  await tick();
  (function attempt() {
    if (!going) return;
    const there = SCROLLERS.every((selector, i) => {
      const el = document.querySelector(selector);
      const [top, left] = scroll[i];
      el?.scrollTo({ top, left, behavior: "instant" });
      return (el?.scrollTop || 0) >= top - 1 && (el?.scrollLeft || 0) >= left - 1;
    });
    if (there || performance.now() > until) stop();
    else requestAnimationFrame(attempt);
  })();
}
