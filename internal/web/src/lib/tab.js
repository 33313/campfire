// The browser tab's title and icon (DEV-178): the instance's own where an
// administrator set them, Campfire's otherwise.

/** Campfire's mark, as index.html gives it. */
export const MARK_ICON = document.querySelector("link[rel='icon']")?.getAttribute("href") ?? "";

export function applyTab({ title, icon }) {
  document.title = title || "Campfire";
  // A new element rather than a new href: not every browser redraws the tab
  // for a changed one.
  const old = document.querySelector("link[rel='icon']");
  const href = icon || MARK_ICON;
  if (!old || old.getAttribute("href") === href) return;
  const link = document.createElement("link");
  link.rel = "icon";
  link.href = href;
  old.replaceWith(link);
}
