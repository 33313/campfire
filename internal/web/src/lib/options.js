import { offeredBuckets } from "./catalog.svelte.js";
import { api } from "./api.js";
import { app } from "./state.svelte.js";
import { PRIORITY } from "./icons.js";
import { pref, setPref } from "./prefs.js";

export const activeUsers = (keep = 0) => app.users.filter((u) => !u.deactivated || u.id === keep);
export const unlessDeactivated = (id) => (app.users.find((u) => u.id === id)?.deactivated ? "" : id || "");

export const FIND = { Assignee: "Find a person", Bucket: "Find a bucket" };

const userOption = (u) => ({ value: u.id, label: u.username, title: u.username, icon: { avatar: u.username },
  note: u.deactivated && "deactivated" });

export const userOptions = () => activeUsers().map(userOption);
export const everyUserOption = () => app.users.map(userOption);

const unassigned = (value) => ({ value, label: "Unassigned", title: "Unassigned", icon: { avatar: null } });

export const assigneeOptions = () => [unassigned(0), ...userOptions()];
export const ownerFilterOptions = () => [unassigned(-1), ...everyUserOption()];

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