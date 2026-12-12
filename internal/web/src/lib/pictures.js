import { api } from "./api.js";
import { app } from "./state.svelte.js";
import { toast, failure } from "./ui.svelte.js";

export function pictures(el, on = true) {
  if (!on) return;
  const files = (list) => [...(list || [])].filter((f) => f.type.startsWith("image/"));
  const paste = (e) => take(el, files(e.clipboardData?.files), e);
  const drop = (e) => take(el, files(e.dataTransfer?.files), e);
  const over = (e) => e.dataTransfer?.types.includes("Files") && e.preventDefault();
  el.addEventListener("paste", paste);
  el.addEventListener("drop", drop);
  el.addEventListener("dragover", over);
  return {
    destroy() {
      el.removeEventListener("paste", paste);
      el.removeEventListener("drop", drop);
      el.removeEventListener("dragover", over);
    },
  };
}

async function take(el, images, e) {
  if (!images.length) return;
  e.preventDefault();
  const max = app.imageMaxSize;
  if (!max) {
    toast("Picture uploads are off on this instance.", "alert");
    return;
  }
  await Promise.all(images.map(async (file) => {
    const name = (file.name || "picture").replace(/[[\]()]/g, "");
    if (file.size > max) {
      toast(`${name} is over the ${Math.round(max / 2 ** 20)}MB limit`, "alert");
      return;
    }
    const holder = `![Uploading ${name}…]()`;
    edit(el, holder);
    try {
      const { url } = await api.uploadImage(file);
      edit(el, `![${name}](${url})`, holder);
    } catch (err) {
      edit(el, "", holder);
      failure(err);
    }
  }));
}

function edit(el, text, from) {
  const at = from === undefined ? el.selectionStart : el.value.indexOf(from);
  if (at < 0) return;
  const end = from === undefined ? el.selectionEnd : at + from.length;
  el.setRangeText(text, at, end, from === undefined ? "end" : "preserve");
  el.dispatchEvent(new Event("input", { bubbles: true }));
}
