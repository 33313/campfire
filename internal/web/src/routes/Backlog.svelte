<script>

  import { untrack, tick } from "svelte";

  import { api, peek } from "../lib/api.js";
  import { latest } from "../lib/latest.js";
  import { app, viewsOn } from "../lib/state.svelte.js";
  import { navigate } from "../lib/router.svelte.js";
  import { onNotify, touches } from "../lib/stream.svelte.js";
  import { failure } from "../lib/ui.svelte.js";
  import { ms, GLIDE } from "../lib/motion.js";
  import { createItem } from "../lib/create.js";
  import { keepAfter, clearAway, pick } from "../lib/bulk.js";
  import { pref, setPref } from "../lib/prefs.js";
  import { conjoin, quote } from "../lib/csql.js";
  import { whenDay } from "../lib/format.js";
  import { NAV } from "../lib/icons.js";

  import Icon from "../components/Icon.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import SearchBox from "../components/SearchBox.svelte";
  import FilterBar from "../components/FilterBar.svelte";
  import SelectionBar from "../components/SelectionBar.svelte";
  import CardMenu from "../components/CardMenu.svelte";
  import PriorityGlyph from "../components/PriorityGlyph.svelte";
  import BucketIcon from "../components/BucketIcon.svelte";
  import Avatar from "../components/Avatar.svelte";
  import LoadOlder from "../components/LoadOlder.svelte";
  import ItemPreview, { fetchPreview } from "../components/ItemPreview.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";

  let { teamId } = $props();

  let team = $state(null);
  let states = $state([]);
  let column = $state(null);
  let error = $state(null);
  let selected = $state([]);
  let focused = $state(null);
  let menu = $state(null);
  $effect(() => clearAway(() => (selected = [])));
  let stale = $state(false);
  let paged = $state(false);

  let key = $derived(`buckets:${teamId}:backlog`);
  let showBuckets = $state(untrack(() => !!pref(key)));

  let applied = $state({ csql: "", text: "" });
  const ask = latest();
  const TZ = Intl.DateTimeFormat().resolvedOptions().timeZone;
  let drawn = "";
  const asking = (filter) => JSON.stringify([filter, viewsOn().map((v) => [v.id, v.query]), showBuckets]);
  const composed = (filter) => conjoin(filter.csql,
    filter.text && `text ~ ${quote(filter.text)}`, !showBuckets && "kind = ticket");
  const asked = (filter) => ({ csql: composed(filter).query, viewIds: viewsOn().map((v) => v.id), tz: TZ });

  const fetchColumn = (filter, signal) => api.getBacklog(teamId, asked(filter), "", 100, signal);

  let known = false;
  {
    const was = [peek(() => api.getTeam(teamId)), peek(() => api.listWorkStates(teamId)),
      peek(() => fetchColumn(applied))];
    if (was.every(Boolean)) {
      team = was[0];
      states = was[1];
      column = was[2];
    }
  }

  $effect(() => {
    const now = asking(applied);
    untrack(() => { if (now !== drawn) load(); });
  });

  async function load(filter = applied) {
    const key = asking(filter);
    const res = await ask(async (signal) => {
      if (!known) [team, states] = await Promise.all([api.getTeam(teamId), api.listWorkStates(teamId)]);
      known = true;
      return fetchColumn(filter, signal);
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
    column = res.value;
    applied = filter;
    drawn = key;
    paged = false;
    stale = false;
    error = null;
    if (focused) focused = await fetchPreview(focused.item.id).catch(() => null);
    return { ok: true };
  }

  let onScreen = $derived(new Set((column?.items || []).flatMap((i) => [i.identifier, i.bucketIdentifier])));
  $effect(() => onNotify(() => (paged ? (stale = true) : refresh()),
    (n) => n.teamId === teamId || touches(n, onScreen, teamId) || (showBuckets && n.kind.startsWith("item."))));

  async function focus(item) {
    if (focused?.item.id === item.id) { focused = null; return; }
    try { focused = await fetchPreview(item.id); } catch (err) { failure(err); }
  }

  let trying = 0;
  let again = false;
  async function apply(filter) {
    trying++;
    try { return await load(filter); } finally {
      if (!--trying && again) { again = false; load(); }
    }
  }
  const refresh = () => (trying ? (again = true) : load());
  function setShowBuckets(on) {
    showBuckets = on;
    setPref(key, on);
  }
  let anchor = null;
  function choose(id, range, box = false) {
    const previewed = box ? null : focused?.item.id;
    ({ selected, anchor } = pick({ selected, anchor, previewed, order: items.map((i) => i.id), id, range }));
  }
  function clickRow(item, e) {
    if (e.metaKey || e.ctrlKey || e.shiftKey) choose(item.id, e.shiftKey && !e.metaKey && !e.ctrlKey);
    else focus(item);
  }

  let items = $derived(column?.items || []);
  let allSelected = $derived(items.length > 0 && items.every((i) => selected.includes(i.id)));
  let someSelected = $derived(items.some((i) => selected.includes(i.id)));
  let older = $derived(column ? column.count - items.length : 0);

  function toggleAll() {
    selected = allSelected ? [] : items.map((i) => i.id);
  }

  async function loadOlder() {
    try {
      const page = await api.getBacklog(teamId, asked(applied), column.cursor);
      column.items = items.concat(page.items || []);
      column.cursor = page.cursor || "";
      paged = true;
    } catch (err) { failure(err); }
  }

  const create = () => createItem({ team, states, reload: () => load() });

  async function afterChange() {
    await load();
    selected = keepAfter(selected, new Set(items.map((i) => i.id)));
  }

  let drag = $state(null);
  let settling = $state([]);
  let scrolling = 0, last = 0, pointerY = 0;
  const EDGE = 48;
  const EDGE_SPEED = 1100;
  const scroller = () => document.querySelector(".preview-layout > .body");

  function grab(item, e) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.target.closest(".pick")) return;
    const ids = selected.includes(item.id) ? items.map((i) => i.id).filter((id) => selected.includes(id)) : [item.id];
    drag = { ids, x: e.clientX, y: e.clientY, scroll: scroller().scrollTop, dy: 0, live: false, target: null };
    addEventListener("pointermove", move);
    addEventListener("pointerup", release);
    addEventListener("pointercancel", cancel);
    addEventListener("keydown", escape);
  }

  function follow() {
    drag.dy = pointerY - drag.y + scroller().scrollTop - drag.scroll;
    drag.target = targetAt(pointerY);
  }

  function move(e) {
    if (!drag.live) {
      if (Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 5) return;
      drag.live = true;
      getSelection()?.removeAllRanges();
      document.body.classList.add("grabbing");
    }
    pointerY = e.clientY;
    follow();
    if (!scrolling) scrolling = requestAnimationFrame(autoscroll);
  }

  function autoscroll(now) {
    if (!drag?.live) { scrolling = 0; last = 0; return; }
    const dt = last ? Math.min(now - last, 50) / 1000 : 0;
    last = now;
    const body = scroller();
    const r = body.getBoundingClientRect();
    const zone = Math.min(EDGE, r.height / 4);
    const y = pointerY;
    const depth = y < r.top + zone ? (y - r.top - zone) / zone : y > r.bottom - zone ? (y - r.bottom + zone) / zone : 0;
    const by = Math.round(Math.sign(depth) * Math.min(1, Math.abs(depth)) ** 2 * EDGE_SPEED * dt);
    if (by) {
      const was = body.scrollTop;
      body.scrollTop += by;
      if (body.scrollTop !== was) follow();
    }
    scrolling = requestAnimationFrame(autoscroll);
  }

  function targetAt(y) {
    const rows = document.querySelector(".backlog-rows");
    let after = 0, before = 0, edge = null;
    for (const el of rows.querySelectorAll("tbody tr[data-id]")) {
      if (drag.ids.includes(+el.dataset.id)) continue;
      const box = el.getBoundingClientRect();
      if (y < box.top + box.height / 2) { before = +el.dataset.id; edge = box.top; break; }
      after = +el.dataset.id; edge = box.bottom;
    }
    if (edge === null) return null;
    return { after, before, top: edge - rows.getBoundingClientRect().top - 1 };
  }

  function release() {
    const { live, target, ids } = drag;
    stop();
    if (!live) return;
    swallowClick();
    drop(target, ids);
  }

  function swallowClick() {
    const eat = (e) => { e.preventDefault(); e.stopPropagation(); };
    addEventListener("click", eat, { capture: true, once: true });
    setTimeout(() => removeEventListener("click", eat, { capture: true }));
  }

  function cancel() {
    if (drag?.live) drag.target = null;
    release();
  }

  function stop() {
    drag = null;
    document.body.classList.remove("grabbing");
    removeEventListener("pointermove", move);
    removeEventListener("pointerup", release);
    removeEventListener("pointercancel", cancel);
    removeEventListener("keydown", escape);
  }

  function escape(e) {
    if (e.key !== "Escape") return;
    if (drag?.live) addEventListener("pointerup", swallowClick, { capture: true, once: true });
    cancel();
  }

  const rowTops = () => new Map([...document.querySelectorAll(".backlog-rows tbody tr[data-id]")]
    .map((el) => [el, el.getBoundingClientRect().top]));

  async function settle(was, held) {
    settling = held;
    await tick();
    const lifted = "0 10px 24px rgba(0, 0, 0, 0.5)";
    const runs = [...rowTops()].map(([el, top]) => {
      const from = was.get(el) - top;
      const raised = held.includes(+el.dataset.id);
      if (!from && !raised) return null;
      return el.animate([
        { transform: `translateY(${from || 0}px)`, ...(raised && { boxShadow: lifted }) },
        { transform: "none", ...(raised && { boxShadow: "0 0 0 transparent" }) },
      ], { duration: ms(GLIDE), easing: "cubic-bezier(0.33, 1, 0.68, 1)" }).finished.catch(() => {});
    });
    await Promise.all(runs);
    settling = [];
  }

  async function drop(target, ids) {
    const was = rowTops();
    const still = ids.filter((id) => items.some((i) => i.id === id));
    if (!target || !still.length) { await settle(was, still); return; }
    let { after, before } = target;
    const moving = items.filter((i) => still.includes(i.id));
    const rest = items.filter((i) => !still.includes(i.id));
    const at = after ? rest.findIndex((i) => i.id === after) + 1 : 0;
    column.items = [...rest.slice(0, at), ...moving, ...rest.slice(at)];
    settle(was, still);
    try {
      if (!before && column.cursor) {
        const next = await api.getBacklog(teamId, asked(applied), column.cursor, 1);
        before = next.items?.[0]?.id || 0;
      }
      for (const id of still) {
        await api.rankItem(id, column.state.id, after, before);
        after = id;
      }
    } catch (err) { failure(err); }
    await load();
  }

  function openMenu(item, e) {
    e.preventDefault();
    if (!selected.includes(item.id)) selected = [item.id];
    menu = { item, ids: [...selected], x: e.clientX, y: e.clientY };
  }
</script>

{#if error}
  <ErrorPanel {error} retry={() => load()} />
{:else if column}
  <ScreenHeader title="Backlog" sub="{team.shortCode} · {column.count} items">
    {#snippet right()}
      <SearchBox value={applied.text} {teamId}
                 onsearch={(t) => apply({ ...applied, text: t })} />
      <button class="btn primary" onclick={create}>
        <Icon body={NAV.plus} size={13} />
        <span>Create</span>
      </button>
    {/snippet}
  </ScreenHeader>

  <div class="toolbar">
    <div inert={selected.length > 0}>
      <FilterBar {teamId} {applied} {apply} {showBuckets} {setShowBuckets} />
    </div>
    {#if selected.length}
      <SelectionBar ids={selected} {states}
                    onapplied={afterChange}
                    onclear={() => (selected = [])} />
    {/if}
  </div>

  <div class="preview-layout">
    <div class="body">
      <div class="backlog-rows">
        {#if drag?.target}
          <i class="drop-line" style:top="{drag.target.top}px"></i>
        {/if}
        {#if stale}
          <LoadOlder label="New activity — refresh" onclick={() => load()} />
        {/if}
        <table class="table backlog-table">
          <thead>
            <tr>
              <th class="pick" style="width:34px">
                <label>
                  <input class="check" type="checkbox" aria-label="Select every row"
                         checked={allSelected} indeterminate={someSelected && !allSelected}
                         onchange={toggleAll} />
                </label>
              </th>
              <th style="width:26px" aria-label="Priority"></th>
              <th style="width:84px">Key</th>
              <th style="width:560px">Title</th>
              <th style="width:200px">Bucket</th>
              <th style="width:150px">Assignee</th>
              <th style="width:90px">Planned</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {#each items as item (item.id)}
              <tr class:selected={selected.includes(item.id)} class:focused={focused?.item.id === item.id}
                  class:held={drag?.live && drag.ids.includes(item.id)} class:settling={settling.includes(item.id)}
                  style:transform={drag?.live && drag.ids.includes(item.id) ? `translateY(${drag.dy}px)` : null}
                  data-id={item.id} onpointerdown={(e) => grab(item, e)} ondragstart={(e) => e.preventDefault()}
                  onmousedown={(e) => { if (e.metaKey || e.ctrlKey || e.shiftKey) e.preventDefault(); }}
                  onclick={(e) => clickRow(item, e)} ondblclick={() => navigate(`/${item.identifier}`)}
                  oncontextmenu={(e) => openMenu(item, e)}>
                <td class="pick" onclick={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()}>
                  <label>
                    <input class="check" type="checkbox" aria-label="Select {item.identifier}"
                           checked={selected.includes(item.id)}
                           onchange={() => choose(item.id, false, true)} />
                  </label>
                </td>
                <td><PriorityGlyph level={item.priority} /></td>
                <td class="num">
                  <a class="ident" href="/{item.identifier}" onclick={(e) => e.stopPropagation()}>
                    {item.identifier}
                  </a>
                </td>
                <td class="cell-title">{item.title}</td>
                <td>
                  {#if item.bucketIdentifier}
                    <a style="display:flex;align-items:center;gap:6px;color:var(--text)"
                       href="/{item.bucketIdentifier}" onclick={(e) => e.stopPropagation()}>
                      <BucketIcon name={item.bucketIcon} size={11} color={item.bucketColor} />
                      <span style="font-size:12px">{item.bucketTitle}</span>
                    </a>
                  {:else}
                    <span class="dash">—</span>
                  {/if}
                </td>
                <td>
                  <span class="cell-assignee">
                    <Avatar name={item.assigneeName} />
                    {#if item.assigneeName}<span>{item.assigneeName}</span>{/if}
                  </span>
                </td>
                <td class="num">
                  {#if item.plannedEnd}{whenDay(item.plannedEnd)}{:else}<span class="dash">—</span>{/if}
                </td>
                <td></td>
              </tr>
            {:else}
              <tr><td colspan="8"><div class="empty-note">Nothing in the backlog.</div></td></tr>
            {/each}
          </tbody>
        </table>
        {#if older > 0 && column.cursor}
          <LoadOlder label="Load {older} older" onclick={loadOlder} />
        {/if}
      </div>
    </div>

    {#if focused}
      <ItemPreview item={focused.item} comments={focused.comments} history={focused.history}
                   onclose={() => (focused = null)}
                   onchange={() => load()} />
    {/if}
  </div>

  {#if menu}
    <CardMenu ids={menu.ids} item={menu.item} {states} x={menu.x} y={menu.y}
              onclose={() => (menu = null)} onapplied={afterChange} />
  {/if}
{/if}
