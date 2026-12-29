const AHEAD = 1500;

export function near(node, reached) {
  const watch = new IntersectionObserver((seen) => { if (seen.at(-1).isIntersecting) reached(); },
    { root: node.closest(".body"), rootMargin: `10000000px 0px ${AHEAD}px 0px` });
  watch.observe(node);
  return { destroy: () => watch.disconnect() };
}
