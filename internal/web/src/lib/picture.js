import { openModal } from "./ui.svelte.js";
import CropDialog from "../dialogs/CropDialog.svelte";

export const AVATAR = 512;

const MAX_AVATAR = 256 * 1024;

function encode(canvas) {
  const data = canvas.toDataURL("image/webp", 0.85);
  return data.length <= MAX_AVATAR ? data : canvas.toDataURL("image/webp", 0.6);
}

function load(file) {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => {
      if (img.naturalWidth && img.naturalHeight) return resolve(img);
      URL.revokeObjectURL(img.src);
      reject("that picture has no size; give the SVG a width and height");
    };
    img.onerror = () => { URL.revokeObjectURL(img.src); reject("that file is not an image"); };
    img.src = URL.createObjectURL(file);
  });
}

export async function pickPicture(e) {
  const file = e.currentTarget.files?.[0];
  e.currentTarget.value = "";
  if (!file) return null;
  const img = await load(file);
  try {
    const square = await openModal(CropDialog, { img });
    if (!square) return null;
    const canvas = Object.assign(document.createElement("canvas"), { width: AVATAR, height: AVATAR });
    canvas.getContext("2d").drawImage(img, square.x, square.y, square.side, square.side,
      0, 0, AVATAR, AVATAR);
    return encode(canvas);
  } finally {
    URL.revokeObjectURL(img.src);
  }
}
