import { untrack } from "svelte";
import { loadOlder } from "./activity.js";
import { api, peek } from "./api.js";
import { keepAfter, pick } from "./bulk.js";
import { createItem } from "./create.js";
import { conjoin, quote } from "./csql.js";
import { latest } from "./latest.js";
import { createPager, firstPages, loadedOf } from "./pages.js";
import { keepContents, returnedContents } from "./places.js";
import { viewsOn } from "./state.svelte.js";
import { touches } from "./stream.svelte.js";
import { failure } from "./ui.svelte.js";
import { fetchPreview } from "../components/ItemPreview.svelte";

const TZ = Intl.DateTimeFormat().resolvedOptions().timeZone;

export function createListing({
  teamId, option, kind, fetch, columns, landed = () => null, merge = (shown, next) => next, shown = () => {},
}) {
  let selected = $state([]);
  let focused = $state(null);
  let menu = $state(null);
  let anchor = null;

  let rows = $derived(data ? columns(data).flatMap((c) => c.items || []) : []);
  let onScreen = $derived(new Set(rows.flatMap((i) => [i.identifier, i.bucketIdentifier])));

  const ask = latest();
  let drawn = "";
  const asking = (filter) => JSON.stringify([filter, viewsOn().map((v) => [v.id, v.query]), option()]);
  const composed = (filter) => conjoin(filter.csql, filter.text && `text ~ ${quote(filter.text)}`, kind());
  const asked = (filter) => ({ csql: composed(filter).query, viewIds: viewsOn().map((v) => v.id), tz: TZ });

  const left = returnedContents();
  let known = false;
  let paged = !!left;
  let applied = $state(left?.applied ?? { csql: "", text: "" });
  let team = $state(left?.team ?? null);
  let states = $state(left?.states ?? []);
  let data = $state(left?.data ?? null);
  let error = $state(null);

  if (!left) {
    const cachedTeam = peek(() => api.getTeam(teamId));
    const cachedStates = peek(() => api.listWorkStates(teamId));
    const cached = peek(() => fetch(asked(applied), []));
    if (cachedTeam && cachedStates && cached) {
      firstPages(columns(cached));
      team = cachedTeam;
      states = cachedStates;
      data = cached;
    }
  }

  $effect(() => keepContents(() => (drawn ? { team, states, data, applied } : null)));

  $effect(() => {
    const now = asking(applied);
    untrack(() => { if (now !== drawn) load(); });
  });

  const pager = createPager(() => load());
  const load = (filter = applied) => pager.during(() => reload(filter));

  async function reload(filter) {
    const key = asking(filter);
    const res = await ask(async (signal) => {
      if (!known) [team, states] = await Promise.all([api.getTeam(teamId), api.listWorkStates(teamId)]);
      known = true;
      const next = await fetch(asked(filter), paged ? loadedOf(columns(data), landed()) : [], signal);
      return data && key === drawn ? merge(data, next) : next;
    });
    if (res.superseded) return res;
    if (res.error) {
      if (res.error.field === "query") {
        const { offset } = composed(filter);
        res.error.span &&= res.error.span.map((n) => n - offset);
        return res;
      }
      error = res.error;
      return { failed: true };
    }
    const before = data;
    data = res.value;
    applied = filter;
    drawn = key;
    paged = true;
    error = null;
    await shown(before, data);
    await reloadPreview();
    return { ok: true };
  }

  let previews = 0;
  async function reloadPreview() {
    if (!focused) return;
    const mine = ++previews;
    const { item, activity } = focused;
    const fresh = await fetchPreview(item.id, activity).catch(() => null);
    if (mine === previews && focused?.item.id === item.id) focused = fresh;
  }

  const previewOlder = (name, place) => loadOlder(name, pager, () => focused?.activity, place).catch(failure);

  let trying = 0;
  let again = false;
  async function holding(work) {
    trying++;
    try { return await work(); } finally {
      if (!--trying && again) { again = false; load(); }
    }
  }
  const apply = (filter) => holding(() => load(filter));
  const rearrange = (rank) => holding(async () => {
    try { await rank(); } catch (err) { failure(err); }
    again = false;
    return load();
  });
  const refresh = () => (trying ? (again = true) : load());

  async function preview(item) {
    if (focused?.item.id === item.id) { focused = null; return; }
    try { focused = await fetchPreview(item.id); } catch (err) { failure(err); }
  }

  const order = () => rows.map((i) => i.id);

  function choose(id, range, box = false) {
    const previewed = box ? null : focused?.item.id;
    ({ selected, anchor } = pick({ selected, anchor, previewed, order: order(), id, range }));
  }

  async function afterChange() {
    await load();
    selected = keepAfter(selected, new Set(order()));
  }

  function openMenu(item, x, y) {
    if (!selected.includes(item.id)) selected = [item.id];
    menu = { item, ids: [...selected], x, y };
  }

  return {
    get team() { return team; },
    get states() { return states; },
    get data() { return data; },
    get error() { return error; },
    get applied() { return applied; },
    get rows() { return rows; },
    get selected() { return selected; },
    set selected(ids) { selected = ids; },
    get focused() { return focused; },
    set focused(item) { focused = item; },
    get menu() { return menu; },
    set menu(open) { menu = open; },
    load, apply, rearrange, refresh, preview, previewOlder, choose, afterChange, openMenu,
    page: (fetch) => pager.next(() => fetch(asked(applied))),
    create: () => createItem({ team, states, reload: () => load() }),
    carried: (id) => (selected.includes(id) ? order().filter((i) => selected.includes(i)) : [id]),
    touched: (n) => n.teamId === teamId || touches(n, onScreen, teamId),
    reordered: (n) => !n.identifier || (n.teamId === teamId
      && !(rows.find((i) => i.identifier === n.identifier)?.version >= n.version)),
  };
}
