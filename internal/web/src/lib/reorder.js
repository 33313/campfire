export const REORDER_KEYS = "Alt+ArrowUp Alt+ArrowDown";

export function onReorderKey(move) {
  let last = Promise.resolve();
  let waiting = 0;
  return (e, item) => {
    if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const by = { ArrowUp: -1, ArrowDown: 1 }[e.key];
    if (!by) return;
    e.preventDefault();
    if (e.repeat && waiting) return;
    waiting++;
    last = last.then(() => move(item, by)).finally(() => { waiting--; });
  };
}

export function stepTarget(order, ids, by) {
  const held = (id) => ids.includes(id);
  const rest = order.filter((id) => !held(id));
  const passed = by < 0
    ? order.slice(0, order.findIndex(held)).at(-1)
    : order.slice(order.findLastIndex(held) + 1)[0];
  if (passed === undefined) return null;
  const at = rest.indexOf(passed) + (by > 0 ? 1 : 0);
  return { after: rest[at - 1] || 0, before: rest[at] || 0 };
}

export function placeAfter(items, ids, after) {
  const moving = items.filter((i) => ids.includes(i.id));
  const rest = items.filter((i) => !ids.includes(i.id));
  const at = after ? rest.findIndex((i) => i.id === after) + 1 : 0;
  return [...rest.slice(0, at), ...moving, ...rest.slice(at)];
}

export function positionOf(name, order, ids, total) {
  const first = order.findIndex((id) => ids.includes(id)) + 1;
  if (!first) return "";
  return ids.length > 1
    ? `${ids.length} items, ${first} to ${first + ids.length - 1} of ${total}`
    : `${name}, ${first} of ${total}`;
}
