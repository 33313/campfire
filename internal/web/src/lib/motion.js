import { flip } from "svelte/animate";

const still = matchMedia("(prefers-reduced-motion: reduce)");

export const ms = (n) => (still.matches ? 0 : n);

export const QUICK = 140;
export const GLIDE = 220;

export const easeOut = (t) => 1 - (1 - t) ** 3;

const unseen = ({ from, to }) => (from.bottom < 0 && to.bottom < 0)
  || (from.top > innerHeight && to.top > innerHeight);

export const glide = (node, rects, params) => (unseen(rects) ? { duration: 0 } : flip(node, rects, params));
