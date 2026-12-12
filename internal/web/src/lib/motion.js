const still = matchMedia("(prefers-reduced-motion: reduce)");

export const ms = (n) => (still.matches ? 0 : n);

export const QUICK = 140;
export const GLIDE = 220;

export const easeOut = (t) => 1 - (1 - t) ** 3;
