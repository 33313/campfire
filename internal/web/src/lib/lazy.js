import { ApiError } from "./api.js";
import { failure, openModal } from "./ui.svelte.js";

const RELOAD_PATIENCE = 3000;
const problem = (message) => new ApiError(0, { error: { message } });
const unreachable = () => problem("Part of Campfire couldn't be loaded. Check your connection and try again.");

async function updated() {
  try {
    const res = await fetch("/", { cache: "no-cache" });
    const script = document.querySelector("script[type=module]").getAttribute("src");
    return res.ok && !(await res.text()).includes(script);
  } catch {
    return false;
  }
}

export async function loadScreen(source) {
  try {
    return (await source()).default;
  } catch {
    if (!await updated()) throw unreachable();
    location.reload();
    await new Promise((resolve) => setTimeout(resolve, RELOAD_PATIENCE));
    throw problem("Campfire was updated. Reload the page to continue.");
  }
}

async function openLater(source, props) {
  let dialog;
  try {
    dialog = (await source()).default;
  } catch {
    failure(await updated()
      ? problem("Campfire was updated. Copy any text you haven't saved, then reload the page.") : unreachable());
    return;
  }
  return openModal(dialog, props);
}

const gallery = () => import("../dialogs/Gallery.svelte");
export const prepareGallery = () => { gallery().catch(() => {}); };
export const openGallery = (props) => openLater(gallery, props);
export const openTotpSetup = (props) => openLater(() => import("../dialogs/TotpDialog.svelte"), props);
