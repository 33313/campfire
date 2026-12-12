export function pref(key, fallback = null) {
  try { return JSON.parse(localStorage.getItem(key)) ?? fallback; } catch { return fallback; }
}

export function setPref(key, value) {
  try { localStorage.setItem(key, JSON.stringify(value)); } catch { }
}
