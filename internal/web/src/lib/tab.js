export const MARK_ICON = "/mark.svg";

export function applyTab({ title, icon }) {
  document.title = title || "Campfire";
  const old = document.querySelector("link[rel='icon']");
  const href = icon || MARK_ICON;
  if (!old || old.getAttribute("href") === href) return;
  const link = document.createElement("link");
  link.rel = "icon";
  link.href = href;
  old.replaceWith(link);
}
