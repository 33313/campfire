// The browser tab's title and icon (DEV-178): the instance's own where an
// administrator set them, Campfire's otherwise. The server writes them into
// the page (DEV-184); this keeps the tab in step with a change made since.

/** Campfire's mark, as the server falls back to it. */
export const MARK_ICON = "/mark.svg";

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
