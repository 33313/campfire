import { attach, discardDrafts, rememberEditor } from "./uploads.svelte.js";

export function pictures(el, on = true) {
  if (!on) return;
  const files = (list) => [...(list || [])];
  const focus = () => rememberEditor(el);
  el.addEventListener("focus", focus);
  const paste = (e) => take(el, files(e.clipboardData?.files), e);
  const drop = (e) => take(el, files(e.dataTransfer?.files), e);
  const over = (e) => e.dataTransfer?.types.includes("Files") && e.preventDefault();
  el.addEventListener("paste", paste);
  el.addEventListener("drop", drop);
  el.addEventListener("dragover", over);
  return {
    destroy() {
      el.removeEventListener("focus", focus);
      discardDrafts(el);
      el.removeEventListener("paste", paste);
      el.removeEventListener("drop", drop);
      el.removeEventListener("dragover", over);
    },
  };
}

function take(el, files, e) {
  if (!files.length) return;
  e.preventDefault();
  if (el.readOnly || el.disabled) return;
  for (const file of files) attach(el, file);
}
