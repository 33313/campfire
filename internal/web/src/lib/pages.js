export const PAGE = 100;

const matching = (column) => (column.items || []).filter((i) => !i.kept);

export const hidden = (column) =>
  (column.cursor ? Math.max(0, column.count - matching(column).length) : 0);

export function loadedOf(columns, landed) {
  const out = [];
  for (const column of columns) {
    const items = matching(column);
    const added = landed?.stateId === column.state.id ? landed.ids : [];
    const count = items.length + added.length;
    if (count < PAGE) continue;
    out.push([column.state.id, hidden(column) ? count : count + PAGE, added.at(-1) || items.at(-1).id].join(":"));
  }
  return out;
}

export function firstPages(columns) {
  for (const column of columns) {
    if (column.items.length > PAGE) { column.items.length = PAGE; column.cursor = ""; }
  }
}

export function dropOlderCopies(columns) {
  const newest = new Map();
  for (const column of columns) for (const item of column.items || []) {
    if (!(newest.get(item.id)?.version > item.version)) newest.set(item.id, item);
  }
  for (const column of columns) {
    if (column.items?.some((i) => newest.get(i.id) !== i)) {
      column.items = column.items.filter((i) => newest.get(i.id) === i);
    }
  }
  return columns;
}

export function append(columns, stateId, page) {
  const column = columns.find((c) => c.state.id === stateId);
  column.items = [...column.items, ...page.items];
  column.count = page.count;
  column.cursor = page.cursor || "";
  dropOlderCopies(columns);
}

const expired = (err) => err.status === 400 && err.field === "cursor";

export function createPager(reload) {
  let begun = 0;
  let loading = null;

  async function during(load) {
    begun++;
    const mine = load();
    const all = (loading = Promise.allSettled([loading, mine]));
    all.then(() => { if (loading === all) loading = null; });
    return mine;
  }

  async function next(fetch) {
    for (let reloaded = false; ;) {
      while (loading) await loading;
      const at = begun;
      try {
        const page = await fetch();
        if (begun === at) return page;
      } catch (err) {
        if (begun !== at) continue;
        if (!expired(err) || reloaded) throw err;
        reloaded = true;
        await reload();
      }
    }
  }

  return { during, next };
}
