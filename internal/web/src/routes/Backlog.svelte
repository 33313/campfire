<script>

  import { untrack, tick } from "svelte";

  import { api } from "../lib/api.js";
  import { createListing } from "../lib/listing.svelte.js";
  import { createDrag, gapAt, grabs } from "../lib/drag.svelte.js";
  import { navigate } from "../lib/router.svelte.js";
  import { PAGE, append, loadedOf } from "../lib/pages.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { failure } from "../lib/ui.svelte.js";
  import { ms, GLIDE } from "../lib/motion.js";
  import { clearAway } from "../lib/bulk.js";
  import { pref, setPref } from "../lib/prefs.js";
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
  import ItemPreview from "../components/ItemPreview.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";

  let { teamId } = $props();

  let stale = $state(false);
  let paged = $state(false);

  let key = $derived(`buckets:${teamId}:backlog`);
  let showBuckets = $state(untrack(() => !!pref(key)));

  const list = createListing({
    teamId: untrack(() => teamId),
    option: () => showBuckets,
    kind: () => !showBuckets && "kind = ticket",
    fetch: (filter, signal, held) =>
      api.getBacklog(teamId, filter, "", PAGE, signal, held ? loadedOf([held]) : []),
    items: (data) => data.items || [],
    shown: (before, after) => { paged = after.items.length > PAGE; stale = false; },
  });
  let column = $derived(list.data);
  function changed() {
    if (!paged) return list.refresh();
    stale = true;
    list.refreshPreview();
  }
  $effect(() => onNotify(changed,
    (n) => list.touched(n) || (showBuckets && n.kind.startsWith("item.")),
    { reorders: (n) => list.reordered(n) && !(paged && !n.identifier) }));
  $effect(() => clearAway(() => (list.selected = [])));

  function setShowBuckets(on) {
    showBuckets = on;
    setPref(key, on);
  }

  function clickRow(item, e) {
    if (e.metaKey || e.ctrlKey || e.shiftKey) list.choose(item.id, e.shiftKey && !e.metaKey && !e.ctrlKey);
    else list.preview(item);
  }

  let allSelected = $derived(list.rows.length > 0 && list.rows.every((i) => list.selected.includes(i.id)));
  let someSelected = $derived(list.rows.some((i) => list.selected.includes(i.id)));
  let older = $derived(column ? column.count - list.rows.length : 0);

  function toggleAll() {
    list.selected = allSelected ? [] : list.rows.map((i) => i.id);
  }

  async function loadOlder() {
    try {
      const page = await list.page((filter) => column.cursor && api.getBacklog(teamId, filter, column.cursor));
      if (!page) return;
      append([column], column.state.id, page);
      paged = true;
    } catch (err) { failure(err); }
  }

  let settling = $state([]);
  let dy = $state(0);
  let from = { y: 0, scroll: 0 };
  const scroller = () => document.querySelector(".preview-layout > .body");

  const drag = createDrag({
    edges: () => [{ el: scroller(), axis: "y", beyond: true, rounded: true }],
    aim: follow,
    drop,
  });

  function grab(item, e) {
    if (!grabs(e) || e.target.closest(".pick")) return;
    from = { y: e.clientY, scroll: scroller().scrollTop };
    drag.grab(e, list.carried(item.id));
  }

  function follow({ y }, held) {
    dy = y - from.y + scroller().scrollTop - from.scroll;
    const rows = document.querySelector(".backlog-rows");
    const { after, before, edge } = gapAt(rows.querySelectorAll("tbody tr[data-id]"), held, y);
    if (edge === null) return null;
    return { after, before, top: edge - rows.getBoundingClientRect().top - 1 };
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
    const still = ids.filter((id) => list.rows.some((i) => i.id === id));
    if (!target || !still.length) { await settle(was, still); return; }
    let { after, before } = target;
    const moving = list.rows.filter((i) => still.includes(i.id));
    const rest = list.rows.filter((i) => !still.includes(i.id));
    const at = after ? rest.findIndex((i) => i.id === after) + 1 : 0;
    column.items = [...rest.slice(0, at), ...moving, ...rest.slice(at)];
    settle(was, still);
    await list.rearrange(async () => {
      if (!before && column.cursor) {
        const next = await list.page((filter) => column.cursor && api.getBacklog(teamId, filter, column.cursor, 1));
        before = next?.items?.[0]?.id || 0;
      }
      for (const id of still) {
        await api.rankItem(id, column.state.id, after, before);
        after = id;
      }
    });
  }

  function openMenu(item, e) {
    e.preventDefault();
    list.openMenu(item, e.clientX, e.clientY);
  }
</script>

{#if list.error}
  <ErrorPanel error={list.error} retry={() => list.load()} />
{:else if column}
  <ScreenHeader title="Backlog" sub="{list.team.shortCode} · {column.count} items">
    {#snippet right()}
      <SearchBox value={list.applied.text} {teamId}
                 onsearch={(t) => list.apply({ ...list.applied, text: t })} />
      <button class="btn primary" onclick={list.create}>
        <Icon body={NAV.plus} size={13} />
        <span>Create</span>
      </button>
    {/snippet}
  </ScreenHeader>

  <div class="toolbar">
    <div inert={list.selected.length > 0}>
      <FilterBar {teamId} applied={list.applied} apply={list.apply} {showBuckets} {setShowBuckets} />
    </div>
    {#if list.selected.length}
      <SelectionBar ids={list.selected} states={list.states}
                    onapplied={list.afterChange}
                    onclear={() => (list.selected = [])} />
    {/if}
  </div>

  <div class="preview-layout">
    <div class="body">
      <div class="backlog-rows">
        {#if drag.target}
          <i class="drop-line" style:top="{drag.target.top}px"></i>
        {/if}
        {#if stale}
          <LoadOlder label="New activity — refresh" onclick={() => list.load()} />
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
            {#each list.rows as item (item.id)}
              {@const held = drag.carries(item.id)}
              <tr class:selected={list.selected.includes(item.id)} class:focused={list.focused?.item.id === item.id}
                  class:held class:settling={settling.includes(item.id)}
                  style:transform={held ? `translateY(${dy}px)` : null}
                  data-id={item.id} onpointerdown={(e) => grab(item, e)} ondragstart={(e) => e.preventDefault()}
                  onmousedown={(e) => { if (e.metaKey || e.ctrlKey || e.shiftKey) e.preventDefault(); }}
                  onclick={(e) => clickRow(item, e)} ondblclick={() => navigate(`/${item.identifier}`)}
                  oncontextmenu={(e) => openMenu(item, e)}>
                <td class="pick" onclick={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()}>
                  <label>
                    <input class="check" type="checkbox" aria-label="Select {item.identifier}"
                           checked={list.selected.includes(item.id)}
                           onchange={() => list.choose(item.id, false, true)} />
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

    {#if list.focused}
      <ItemPreview item={list.focused.item} activity={list.focused.activity} onolder={list.previewOlder}
                   onclose={() => (list.focused = null)}
                   onchange={() => list.load()} />
    {/if}
  </div>

  {#if list.menu}
    <CardMenu ids={list.menu.ids} item={list.menu.item} states={list.states} x={list.menu.x} y={list.menu.y}
              onclose={() => (list.menu = null)} onapplied={list.afterChange} />
  {/if}
{/if}
