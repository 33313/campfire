import { leavePlace, returnTo } from "./places.js";

export const route = $state({
  path: location.pathname,
  search: new URLSearchParams(location.search),
});

const newEntry = () => Math.random().toString(36).slice(2);

function currentEntry() {
  if (!history.state?.entry) history.replaceState({ ...history.state, entry: newEntry() }, "");
  return history.state.entry;
}

let entry = currentEntry();

function read() {
  route.path = location.pathname;
  route.search = new URLSearchParams(location.search);
}

export function navigate(path, replace = false) {
  leavePlace(entry);
  entry = newEntry();
  if (replace) history.replaceState({ entry }, "", path);
  else history.pushState({ entry }, "", path);
  read();
}

addEventListener("popstate", () => {
  leavePlace(entry);
  entry = currentEntry();
  returnTo(entry);
  read();
});

addEventListener("click", (e) => {
  const a = e.target.closest?.("a[href^='/']");
  if (!a || e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey
      || e.button !== 0 || a.target || a.hasAttribute("download")) return;
  e.preventDefault();
  navigate(a.getAttribute("href"));
});
