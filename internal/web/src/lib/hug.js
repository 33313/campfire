export function hug(node) {
  const fit = () => {
    node.style.width = "";
    const text = node.querySelector(".name");
    const lines = document.createRange();
    lines.selectNodeContents(text);
    const rects = [...lines.getClientRects()];
    if (rects.length < 2) return;
    const slack = text.getBoundingClientRect().width - Math.max(...rects.map((r) => r.width));
    node.style.width = `${Math.ceil(node.getBoundingClientRect().width - slack)}px`;
  };

  let width = 0;
  const watch = new ResizeObserver(([entry]) => {
    if (entry.contentRect.width !== width) { width = entry.contentRect.width; fit(); }
  });
  watch.observe(node.parentElement);
  document.fonts.ready.then(fit);

  return { update: fit, destroy: () => watch.disconnect() };
}
