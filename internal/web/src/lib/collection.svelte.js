import { untrack } from "svelte";
import { latest } from "./latest.js";
import { createPager } from "./pages.js";
import { onNotify } from "./stream.svelte.js";
import { failure } from "./ui.svelte.js";

export function createCollection(query, fetch, field, changes) {
  const view = $state({ rows: [], cursor: null, error: null, stale: false, ready: false });
  const ask = latest();
  const pager = createPager(() => load());
  let answered = null;
  let paged = false;

  const load = () => pager.during(async () => {
    const asked = query();
    const res = await ask((signal) => fetch(asked, undefined, signal));
    if (res.superseded) return;
    if (res.error) {
      if (answered === asked) failure(res.error); else view.error = res.error;
      return;
    }
    answered = asked;
    paged = false;
    Object.assign(view, { rows: res.value[field], cursor: res.value.cursor, ready: true, stale: false, error: null });
  });

  async function more() {
    try {
      const asked = query();
      let cursor;
      const next = await pager.next(() => {
        cursor = view.cursor;
        return cursor && asked === answered && fetch(asked, cursor);
      });
      if (!next || cursor !== view.cursor || asked !== query()) return;
      view.rows = view.rows.concat(next[field]);
      view.cursor = next.cursor;
      paged = true;
    } catch (err) { failure(err); }
  }

  $effect(() => { if (query()) untrack(load); });
  $effect(() => onNotify(() => (paged ? (view.stale = true) : load()), changes));

  return { view, load, more, current: () => answered === query() };
}
