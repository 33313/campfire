import { api } from "./api.js";
import { usedBucket } from "./options.js";
import { openModal, toast, failure } from "./ui.svelte.js";
import MoveDialog from "../dialogs/MoveDialog.svelte";
import BulkEditDialog from "../dialogs/BulkEditDialog.svelte";

export async function applyToAll(ids, field, value, reason, note) {
  if (field === "bucket" && value) usedBucket(value);
  try {
    const res = await api.bulkEditItems({ itemIds: ids, field, value, reason, note });
    if (res.refused?.length) toast(`${res.refused.length} refused: ${res.refused[0].reason}`, "alert");
    return true;
  } catch (err) {
    failure(err);
    return false;
  }
}

export async function moveMany(ids, states, only, identifiers) {
  const res = await openModal(MoveDialog, { states: states.filter(only), count: ids.length, identifiers });
  return res ? applyToAll(ids, "state", res.stateId, res.reason, res.note) : false;
}

export async function editMany(ids, field, options) {
  const res = await openModal(BulkEditDialog, { field, count: ids.length, options });
  return res ? applyToAll(ids, field.toLowerCase(), res.value) : false;
}

const OPEN = ".dialog, .pop, [role=menu], [role=listbox]";
const MEANT = "a, button, input, select, textarea, label, [tabindex], [contenteditable], tbody tr, .selection-bar, .detail-aside, .toast-stack";
const FIELD = "input, textarea, select, [contenteditable]";

export function clearAway(clear) {
  let pressed = null;
  const down = (e) => {
    pressed = e.button === 0 && !document.querySelector(OPEN) && !e.target.closest?.(MEANT) ? e.target : null;
    const el = e.target;
    if (e.offsetX >= el.clientWidth && el.scrollHeight > el.clientHeight) pressed = null;
    if (e.offsetY >= el.clientHeight && el.scrollWidth > el.clientWidth) pressed = null;
  };
  const click = (e) => { if (pressed && e.target === pressed) clear(); };
  const key = (e) => {
    if (e.key !== "Escape" || document.querySelector(OPEN) || e.target.closest?.(FIELD)) return;
    clear();
  };
  addEventListener("pointerdown", down, true);
  addEventListener("click", click);
  addEventListener("keydown", key, true);
  return () => {
    removeEventListener("pointerdown", down, true);
    removeEventListener("click", click);
    removeEventListener("keydown", key, true);
  };
}

export function pick({ selected, anchor, previewed, order, id, range }) {
  const from = !selected.length ? previewed : selected.includes(anchor) ? anchor : selected.at(-1);
  if (range) {
    const a = order.indexOf(from), b = order.indexOf(id);
    const run = a < 0 || b < 0 ? [id] : order.slice(Math.min(a, b), Math.max(a, b) + 1);
    return { selected: [...selected, ...run.filter((i) => !selected.includes(i))], anchor: a < 0 ? id : from };
  }
  const next = !selected.length && previewed != null && previewed !== id ? [previewed] : [...selected];
  const i = next.indexOf(id);
  if (i < 0) next.push(id); else next.splice(i, 1);
  return { selected: next, anchor: id };
}

export const keepAfter = (selected, onScreen) =>
  selected.length > 1 ? selected.filter((id) => onScreen.has(id)) : [];
