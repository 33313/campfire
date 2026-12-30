import { flushSync } from "svelte";
import { ApiError } from "./api.js";
import { rememberFocus } from "./focus.js";

export const modals = $state([]);
export const toasts = $state([]);

export function openModal(component, props = {}) {
  return new Promise((resolve) => {
    modals.push({ id: ++seq, component, props, resolve, returnFocus: rememberFocus() });
  });
}

export function closeModal(entry, value) {
  const i = modals.indexOf(entry);
  if (i < 0) return;
  modals.splice(i, 1);
  flushSync();
  entry.returnFocus();
  entry.resolve(value);
}

export const spoken = $state({ text: "" });

export function announce(text) {
  spoken.text = text === spoken.text ? `${text}\u00a0` : text;
}

let seq = 0;

export function toast(message, kind = "") {
  const id = ++seq;
  toasts.push({ id, message, kind });
  setTimeout(() => {
    const i = toasts.findIndex((t) => t.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, kind === "alert" ? 6000 : 4000);
  return id;
}

export function failure(err) {
  toast(err instanceof ApiError ? err.message : String(err), "alert");
}
