import CopyDialog from "../dialogs/CopyDialog.svelte";
import { openModal, toast } from "./ui.svelte.js";

function writeThroughCopyEvent(text) {
  let written = false;
  const put = (e) => {
    e.clipboardData.setData("text/plain", text);
    e.preventDefault();
    written = true;
  };
  document.addEventListener("copy", put, true);
  const ran = document.execCommand("copy");
  document.removeEventListener("copy", put, true);
  return ran && written;
}

export async function writeClipboard(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return writeThroughCopyEvent(text);
  }
}

export async function copy(text, done = "Copied") {
  if (await writeClipboard(text)) toast(done);
  else openModal(CopyDialog, { text });
}
