export const MARK_ICON = "/mark.svg";

let page = $state("");

export function nameTab(name) {
  $effect(() => {
    const mine = name();
    if (!mine) return;
    page = mine;
    return () => { if (page === mine) page = ""; };
  });
}

export function applyTab({ title, icon }) {
  document.title = [page, title || "Campfire"].filter(Boolean).join(" · ");
  const old = document.querySelector("link[rel='icon']");
  const href = icon || MARK_ICON;
  if (!old || old.getAttribute("href") === href) return;
  const link = document.createElement("link");
  link.rel = "icon";
  link.href = href;
  old.replaceWith(link);
}
