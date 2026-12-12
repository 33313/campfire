// The bulk actions, shared by the selection bar and the card menu.
//
// One set of ids, one field at a time (SPEC.md §6.5). Both callers ask for the
// same thing in a different place on the screen, so they ask through here
// rather than each keeping a copy that drifts.

import { api } from "./api.js";
import { usedBucket } from "./options.js";
import { openModal, toast, failure } from "./ui.svelte.js";
import MoveDialog from "../dialogs/MoveDialog.svelte";
import BulkEditDialog from "../dialogs/BulkEditDialog.svelte";

/** Applies one field to every id. Resolves true when something was written. */
export async function applyToAll(ids, field, value, reason, note) {
  if (field === "bucket" && value) usedBucket(value);
  try {
    const res = await api.bulkEditItems({ itemIds: ids, field, value, reason, note });
    // An item the actor may not edit is refused on its own; the rest go
    // through, and the interface reports what was refused (SPEC.md §6.5).
    if (res.refused?.length) toast(`${res.refused.length} refused: ${res.refused[0].reason}`, "alert");
    return true;
  } catch (err) {
    failure(err);
    return false;
  }
}

export async function moveMany(ids, states, only) {
  const res = await openModal(MoveDialog, { states: states.filter(only), count: ids.length });
  return res ? applyToAll(ids, "state", res.stateId, res.reason, res.note) : false;
}

export async function editMany(ids, field, options) {
  const res = await openModal(BulkEditDialog, { field, count: ids.length, options });
  return res ? applyToAll(ids, field.toLowerCase(), res.value) : false;
}

// While one of these is open, Escape and a click away are its own: they close
// it, and the selection stays.
const OPEN = ".dialog, .pop, [role=menu], [role=listbox]";
// What a click can land on and mean something.
const MEANT = "a, button, input, select, textarea, label, [tabindex], [contenteditable], tbody tr, .selection-bar, .detail-aside, .toast-stack";
const FIELD = "input, textarea, select, [contenteditable]";

/** For an $effect on the board and the backlog (DEV-181): Escape, or a click
    on empty space, clears the selection. A click, not a press: dragging a
    scrollbar, swiping to scroll or dragging across text makes none. What was
    open is read on the way down, from listeners added when the screen mounts,
    so they run before a panel opened later closes itself and leaves the page. */
export function clearAway(clear) {
  let pressed = null; // empty space, pressed with nothing open
  const down = (e) => {
    pressed = e.button === 0 && !document.querySelector(OPEN) && !e.target.closest?.(MEANT) ? e.target : null;
    // A press on a classic scrollbar lands on the element that scrolls.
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

/** A modifier-click on the board or the backlog (DEV-177). ⌘/Ctrl adds the
    item or takes it out; Shift adds every item from the anchor to it, in the
    order the screen shows them, and takes nothing out. The anchor is the item
    last picked, while it is still selected; a selection made some other way
    (a right-click, select all) runs from its last item. A selection that
    starts from the previewed item takes it along: without that, the item
    already being looked at is the one the bulk action misses. Returns the new
    selection and anchor. */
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

/** What a selection keeps once a change has gone through (DEV-89). Several
    items stay selected, so the next change can follow without picking them
    again, less any the change took off the screen. One item is done with: a
    card right-clicked on its own is selected only for its menu. */
export const keepAfter = (selected, onScreen) =>
  selected.length > 1 ? selected.filter((id) => onScreen.has(id)) : [];
