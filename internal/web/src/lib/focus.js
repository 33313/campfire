const FOCUSABLE = "a[href], button, input, select, textarea, [tabindex]";

export const unfocused = () => !document.activeElement || document.activeElement === document.body;

function take(el) {
  el.focus({ preventScroll: true });
  return document.activeElement === el;
}

function focusScreen() {
  const main = document.querySelector(".main");
  if (!main) return;
  main.tabIndex = -1;
  main.addEventListener("blur", () => main.removeAttribute("tabindex"), { once: true });
  take(main);
}

function focusNear(ancestors) {
  for (const el of ancestors) {
    if (el.matches(".main")) break;
    if (el.isConnected && [...el.querySelectorAll(FOCUSABLE)].some(take)) return;
  }
  focusScreen();
}

function followRemoval(origin, ancestors) {
  const observer = new MutationObserver(() => {
    if (origin.isConnected) return;
    observer.disconnect();
    if (unfocused()) focusNear(ancestors);
  });
  observer.observe(document.body, { childList: true, subtree: true });
  origin.addEventListener("blur", () => queueMicrotask(() => {
    if (origin.isConnected) observer.disconnect();
  }), { once: true });
}

export function rememberFocus() {
  const path = [];
  for (let el = document.activeElement; el && el !== document.body; el = el.parentElement) path.push(el);
  const [origin, ...ancestors] = path;
  return () => {
    if (!origin || !unfocused()) return;
    if (take(origin)) followRemoval(origin, ancestors);
    else focusNear(ancestors);
  };
}
