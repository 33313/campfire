import { offeredBuckets } from "./catalog.svelte.js";
import { api } from "./api.js";
import { app } from "./state.svelte.js";
import { PRIORITY } from "./icons.js";
import { pref, setPref } from "./prefs.js";

export function assigneeOptions(unassignedValue = 0) {
  return [{ value: unassignedValue, label: "Unassigned", icon: { avatar: null } }].concat(
    app.users.map((u) => ({ value: u.id, label: u.username, icon: { avatar: u.username } })));
}

export function priorityOptions() {
  return [1, 2, 3, 4].map((p) => ({ value: p, label: PRIORITY[p].name, icon: { priority: p } }));
}

const PICKS = "bucketPicks";
export const byUse = (list) => {
  const n = pref(PICKS, {});
  return [...list].sort((a, b) => (n[b.id] || 0) - (n[a.id] || 0));
};
export function usedBucket(id) {
  const n = pref(PICKS, {});
  n[id] = (n[id] || 0) + 1;
  setPref(PICKS, n);
}

export async function bucketOptions(keep = 0) {
  const list = await offeredBuckets();
  const kept = keep && !list.some((b) => b.id === keep) && await api.getItem(keep).catch(() => null);
  return [{ value: 0, label: "No bucket", title: "No bucket" }].concat(byUse(kept ? [...list, kept] : list).map((b) => ({
    value: b.id, label: `${b.identifier}  ${b.title}`, identifier: b.identifier, title: b.title, icon: { bucket: b.icon },
  })));
}

export function userOptions() {
  return app.users.map((u) => ({ value: u.id, label: u.username, icon: { avatar: u.username } }));
}
