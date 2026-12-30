const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun",
  "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const two = (n) => String(n).padStart(2, "0");

const day = (d) => `${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}`;
const midnight = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate());
const daysBetween = (from, to) => Math.round((midnight(to) - midnight(from)) / 86400000);
const localDay = (iso) => {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(y, m - 1, d);
};

export function when(micros, withTime = false) {
  if (!micros) return "";
  const d = new Date(micros / 1000);
  return withTime ? `${day(d)}, ${two(d.getHours())}:${two(d.getMinutes())}` : day(d);
}

export const whenDay = (iso) => (iso ? day(localDay(iso)) : "");

export const daysUntil = (iso) => daysBetween(new Date(), localDay(iso));

export function ago(micros) {
  if (!micros) return "never";
  const then = new Date(micros / 1000);
  const now = new Date();
  const mins = Math.floor((now - then) / 60000);
  const days = daysBetween(then, now);
  if (mins < 1) return "now";
  if (mins < 60) return `${mins} min`;
  if (mins < 24 * 60 || days === 0) return `${Math.floor(mins / 60)} h`;
  return days === 1 ? "yesterday" : when(micros);
}

export function initials(name) {
  if (!name) return "";
  const parts = String(name).trim().split(/[\s._-]+/).filter(Boolean);
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
  return name.slice(0, 2).toUpperCase();
}

export function plural(n, word) {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}
