<script>
  // The backlog is the default state's column, seen as a table.

  import { untrack } from "svelte";

  import { api, peek } from "../lib/api.js";
  import { latest } from "../lib/latest.js";
  import { app, viewsOn } from "../lib/state.svelte.js";
  import { navigate } from "../lib/router.svelte.js";
  import { onNotify, touches } from "../lib/stream.svelte.js";
  import { failure } from "../lib/ui.svelte.js";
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
  let focused = $state(null); // { item, comments } for the detail aside
  let menu = $state(null); // { item, ids, x, y } while the card menu is up
  $effect(() => clearAway(() => (selected = [])));
  // Set when live activity arrived while older pages were on screen: reloading
  // would throw them away, so the refresh is offered rather than taken.
  let stale = $state(false);
  let paged = $state(false);

  let key = $derived(`buckets:${teamId}:backlog`);
  let showBuckets = $state(untrack(() => !!pref(key)));

  // What the backlog shows: the filter bar's query and the header's search, as
  // last accepted, and-ed with the views switched on in the sidebar (SPEC.md
  // §9.4). A query being tried is not applied until the server accepts it, so
  // a refused one never rides along with the next request (SPEC.md §9.2).
  let applied = $state({ csql: "", text: "" });
  const ask = latest();
  const TZ = Intl.DateTimeFormat().resolvedOptions().timeZone;
  let drawn = "";
  const asking = (filter) => JSON.stringify([filter, viewsOn().map((v) => [v.id, v.query]), showBuckets]);
  // The search and the buckets toggle are clauses of the backlog's own,
  // and-ed with the reader's query.
  const composed = (filter) => conjoin(filter.csql,
    filter.text && `text ~ ${quote(filter.text)}`, !showBuckets && "kind = ticket");
  // The filter as the API takes it, for the column and for "load older".
  const asked = (filter) => ({ csql: composed(filter).query, viewIds: viewsOn().map((v) => v.id), tz: TZ });

  const fetchColumn = (filter, signal) => api.getBacklog(teamId, asked(filter), "", 100, signal);

  // Coming back to the backlog draws it at once, as it was last shown, and
  // asks again behind it: a 304 when nothing changed (SPEC.md §12.4). The
  // team and its states are still asked for once a visit.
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

  /** Asks with a filter, the applied one unless another is being tried.
      Resolves to what became of it: { ok }, { error } for a query the server
      refused, or { superseded } when a newer request took its place. */
  async function load(filter = applied) {
    const key = asking(filter);
    const res = await ask(async (signal) => {
      if (!known) [team, states] = await Promise.all([api.getTeam(teamId), api.listWorkStates(teamId)]);
      known = true;
      return fetchColumn(filter, signal);
    });
    if (res.superseded) return res;
    if (res.error) {
      if (res.error.field === "query") { // the backlog stays as it was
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

  // Its own team's changes, and another team's to what is on it; with
  // buckets shown, every item event, since a bucket's progress counts tickets
  // of any team.
  let onScreen = $derived(new Set((column?.items || []).flatMap((i) => [i.identifier, i.bucketIdentifier])));
  $effect(() => onNotify(() => (paged ? (stale = true) : refresh()),
    (n) => n.teamId === teamId || touches(n, onScreen, teamId) || (showBuckets && n.kind.startsWith("item."))));

  async function focus(item) {
    if (focused?.item.id === item.id) { focused = null; return; }
    try { focused = await fetchPreview(item.id); } catch (err) { failure(err); }
  }

  // A change of yours in flight is not cancelled by a refresh from the
  // stream: the refresh waits for it and runs after. Your own next change
  // does cancel it, since the newest of yours wins.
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
  // Picking works as on the board (DEV-177): ⌘/Ctrl picks a row, Shift picks
  // a run of rows, a plain click previews. A checkbox stands for its own row
  // only, so ticking one leaves the previewed row out.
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

  // "Load older" continues the column from its cursor (SPEC.md §13.2 rule 9).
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

  // A row's right-click is a card's (DEV-93): a row outside the selection
  // becomes the selection, so the menu acts on what it names.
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

  <!-- The selection bar takes the filter bar's place rather than a row of
       its own, so starting a selection moves nothing on the screen. -->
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

  <div class="body">
    <div class="backlog-layout">
      <div class="grow">
        {#if stale}
          <LoadOlder label="New activity — refresh" onclick={() => load()} />
        {/if}
        <!-- The title and the bucket wrap rather than widen, and the filler
             column at the end takes what is left, so the columns after the
             title sit beside it rather than across the screen (DEV-93). -->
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
              <!-- Unlabelled: the glyphs say it, and name themselves on hover. -->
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
              <!-- A click focuses the row into the aside; the identifier opens the item.
                   A modified press is stopped, or the browser selects the cell or the
                   text under it. The whole first cell is the checkbox's. -->
              <tr class:selected={selected.includes(item.id)} class:focused={focused?.item.id === item.id}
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
                    <!-- The bucket follows through to the bucket, like the key
                         beside it; the row click still focuses the ticket. -->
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

      {#if focused}
        <ItemPreview item={focused.item} comments={focused.comments} history={focused.history}
                     onclose={() => (focused = null)}
                     onchange={() => load()} />
      {/if}
    </div>
  </div>

  {#if menu}
    <CardMenu ids={menu.ids} item={menu.item} {states} x={menu.x} y={menu.y}
              onclose={() => (menu = null)} onapplied={afterChange} />
  {/if}
{/if}
