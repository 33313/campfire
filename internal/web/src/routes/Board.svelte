<script>

  import { untrack, tick } from "svelte";
  import { crossfade, fade } from "svelte/transition";

  import { api } from "../lib/api.js";
  import { createListing } from "../lib/listing.svelte.js";
  import { createDrag, gapAt, grabs } from "../lib/drag.svelte.js";
  import { PAGE, append, dropOlderCopies, hidden } from "../lib/pages.js";
  import { near } from "../lib/near.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { rememberFocus } from "../lib/focus.js";
  import { onReorderKey, placeAfter, positionOf, stepTarget } from "../lib/reorder.js";
  import { announce, failure } from "../lib/ui.svelte.js";
  import { clearAway } from "../lib/bulk.js";
  import { pref, setPref } from "../lib/prefs.js";
  import { NAV } from "../lib/icons.js";
  import { ms, easeOut, glide, QUICK, GLIDE } from "../lib/motion.js";
  import { burnRejected, kindle } from "../lib/embers.js";
  import { lift } from "../lib/ghost.js";

  import Icon from "../components/Icon.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import SearchBox from "../components/SearchBox.svelte";
  import FilterBar from "../components/FilterBar.svelte";
  import SelectionBar from "../components/SelectionBar.svelte";
  import StatePip from "../components/StatePip.svelte";
  import Card from "../components/Card.svelte";
  import CardMenu from "../components/CardMenu.svelte";
  import ItemPreview from "../components/ItemPreview.svelte";
  import LoadOlder from "../components/LoadOlder.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";

  let { teamId } = $props();

  let doneKey = $derived(`done:${teamId}:board`);
  let allDone = $state(untrack(() => !!pref(doneKey)));

  const list = createListing({
    teamId: untrack(() => teamId),
    option: () => allDone,
    kind: () => "kind = ticket",
    fetch: (filter, loaded, signal) => api.getBoard(teamId, filter, allDone, PAGE, signal, loaded),
    columns: (data) => data.columns,
    landed: () => landed,
    merge: keep,
    shown,
  });
  let board = $derived(list.data);
  $effect(() => onNotify(list.refresh, list.touched, { reorders: list.reordered }));
  $effect(() => clearAway(() => { if (!drag.held) list.selected = []; }));

  let landing = $state([]);
  let landed = null;
  let ghost = null;
  let card = null;

  const columnOf = (stateId) => board.columns.find((c) => c.state.id === stateId);
  const loading = new Set();
  const added = new Set();

  async function loadMore(stateId) {
    if (loading.has(stateId)) return;
    loading.add(stateId);
    try {
      const page = await list.page((filter) => {
        const col = columnOf(stateId);
        return hidden(col) ? api.getBoardColumn(teamId, stateId, filter, allDone, col.cursor, PAGE) : null;
      });
      if (!page) return;
      for (const i of page.items) added.add(i.id);
      append(board.columns, stateId, page);
      await tick();
      added.clear();
    } catch (err) { failure(err); } finally { loading.delete(stateId); }
  }

  async function follower(stateId, after, ids) {
    const page = await list.page((filter) => {
      const col = columnOf(stateId);
      const at = col.items.findIndex((i) => i.id === after);
      if (after && at < 0) return { items: [] };
      const next = col.items.slice(at + 1).filter((i) => !ids.includes(i.id));
      if (next.length || !hidden(col)) return { items: next };
      return api.getBoardColumn(teamId, stateId, filter, allDone, col.cursor, ids.length + 1);
    });
    return page.items.find((i) => !ids.includes(i.id))?.id || 0;
  }

  const [send, receive] = crossfade({
    duration: () => ms(GLIDE), easing: easeOut,
    fallback: (node, p) => fade(node, { duration: p.instant ? 0 : ms(QUICK) }),
  });
  const swept = new WeakSet();
  const leaveCard = (node, params) => (swept.has(node) ? () => ({ duration: 0 })
    : board.rejected?.includes(params.key) ? burnRejected(node) : send(node, params));

  let abrupt = false;
  const move = (node, rects, params) => (abrupt ? { duration: 0 } : glide(node, rects, params));

  async function sweep(after) {
    const columns = after.columns.map((col) => {
      const items = new Set((col.items || []).map((i) => i.id));
      const slots = [...document.querySelectorAll(`.column-body[data-state="${col.state.id}"] > .card-slot`)];
      const stays = (slot) => items.has(+slot.firstElementChild.dataset.id);
      return { staying: slots.filter(stays), leaving: slots.filter((slot) => !stays(slot)) };
    });
    const large = columns.find((c) => c.leaving.length > PAGE);
    abrupt = !!large;
    if (!abrupt) return;
    const body = document.querySelector(".board").closest(".body");
    const { top } = body.getBoundingClientRect();
    const anchor = large.staying.find((slot) => slot.getBoundingClientRect().bottom > top);
    const above = anchor && anchor.offsetTop - body.scrollTop;
    for (const slot of columns.flatMap((c) => c.leaving)) {
      swept.add(slot);
      slot.style.position = "absolute";
      slot.style.display = "none";
    }
    await tick();
    if (anchor) body.scrollTop = anchor.offsetTop - above;
  }

  function finished(before, after) {
    const open = new Set(before.columns.filter((c) => c.state.role !== "final")
      .flatMap((c) => (c.items || []).map((i) => i.id)));
    return after.columns.filter((c) => c.state.role === "final")
      .flatMap((c) => (c.items || []).filter((i) => open.has(i.id)).map((i) => [i.id, c.state.id]));
  }

  async function shown(before, after) {
    dropOlderCopies(after.columns);
    if (!before) return;
    await sweep(after);
    const done = finished(before, after);
    if (!done.length) return;
    await tick();
    setTimeout(() => done.slice(0, 6).forEach(([id, state], i) => kindle(
      document.querySelector(`.column-body[data-state="${state}"] .card[data-id="${id}"]`),
      i * 0.09)), ms(GLIDE));
  }

  async function keep(shown, next) {
    const there = new Set(next.columns.flatMap((c) => (c.items || []).map((i) => i.id)));
    const gone = shown.columns.flatMap((c) => c.items || []).filter((i) => !there.has(i.id)).slice(0, 10);
    if (!gone.length) return next;
    const found = await Promise.all(gone.map((i) => api.getItem(i.id).catch(() => null)));
    const columns = new Map(next.columns.map((c) => [c.state.id, c]));
    for (const item of found) {
      const col = item && item.teamId === teamId && columns.get(item.stateId);
      if (!col) continue;
      const items = (col.items ||= []);
      if (hidden(col) && item.rank > items.at(-1).rank) continue;
      const at = items.findIndex((i) => i.rank > item.rank);
      items.splice(at < 0 ? items.length : at, 0, { ...item, kept: true });
    }
    next.rejected = found
      .filter((i) => i?.teamId === teamId && i.kind === "ticket" && i.stateRole === "rejected")
      .map((i) => i.id);
    return next;
  }

  function setAllDone(on) {
    allDone = on;
    setPref(doneKey, on);
  }

  const drag = createDrag({
    edges: () => {
      const across = document.querySelector(".board-scroll");
      return across ? [{ el: across.closest(".body"), axis: "y" }, { el: across, axis: "x" }] : [];
    },
    aim: targetAt,
    lift: (e, ids) => { ghost = lift(card, e.clientX, e.clientY, ids.length); },
    move: ({ x, y }) => ghost.move(x, y),
    drop,
  });

  function grab(item, e) {
    if (!grabs(e)) return;
    card = e.currentTarget;
    drag.grab(e, list.carried(item.id));
  }

  function targetAt({ x, y }, held) {
    const body = document.elementFromPoint(x, y)?.closest(".column")?.querySelector(".column-body");
    if (!body) return null;
    const { after, before, edge } = gapAt(body.querySelectorAll(".card[data-id]"), held, y, 4);
    const frame = body.getBoundingClientRect();
    const top = (edge ?? frame.top + 10) - frame.top + body.scrollTop - 1;
    return { stateId: +body.dataset.state, after, before, top };
  }

  async function rank({ stateId, after, before }, ids) {
    before ||= await follower(stateId, after, ids);
    for (const id of ids) {
      await api.rankItem(id, stateId, after, before);
      after = id;
    }
  }

  const reorder = onReorderKey(async (item, by) => {
    const stateId = board.columns.find((c) => c.items?.some((i) => i.id === item.id))?.state.id;
    if (!stateId) return;
    const order = () => columnOf(stateId).items.map((i) => i.id);
    const ids = list.carried(item.id).filter((id) => order().includes(id));
    let target = stepTarget(order(), ids, by);
    if (!target && by > 0 && hidden(columnOf(stateId))) {
      await loadMore(stateId);
      target = stepTarget(order(), ids, by);
    }
    if (target) {
      const refocus = rememberFocus();
      const col = columnOf(stateId);
      col.items = placeAfter(col.items, ids, target.after);
      await tick();
      refocus();
      document.querySelector(`.board .card[data-id="${item.id}"]`)?.scrollIntoView({ block: "nearest" });
      await list.rearrange(() => rank({ stateId, ...target }, ids));
      refocus();
    }
    const col = columnOf(stateId);
    if (col) announce(positionOf(item.identifier, order(), ids, col.count));
  });

  async function drop(target, ids) {
    const copy = ghost;
    const home = ids.includes(+card.dataset.id) ? +card.dataset.id : ids[0];
    const origin = card.closest(".column-body")?.dataset.state;
    ghost = null;
    if (target) {
      landing = ids;
      await list.rearrange(async () => {
        try { await rank(target, ids); } finally { landed = { stateId: target.stateId, ids }; }
      });
      landed = null;
      await tick();
    }
    const at = (state) => state &&
      document.querySelector(`.column-body[data-state="${state}"] .card[data-id="${home}"]`);
    const spot = at(target?.stateId) || at(origin);
    await copy.land(spot?.getBoundingClientRect());
    landing = [];
  }
</script>

{#if list.error}
  <ErrorPanel error={list.error} retry={() => list.load()} />
{:else if board}
  <ScreenHeader title="Board" tab="Board · {board.team.name}"
                sub="{board.team.shortCode} · {board.columns.length} of {list.states.length} states">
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
      <FilterBar {teamId} applied={list.applied} apply={list.apply} {allDone} {setAllDone} />
    </div>
    {#if list.selected.length}
      <SelectionBar ids={list.selected} states={list.states}
                    onapplied={list.afterChange}
                    onclear={() => (list.selected = [])} />
    {/if}
  </div>

  <div class="preview-layout">
    <div class="body">
      <div class="board-scroll">
        <div class="board">
          {#each board.columns as col (col.state.id)}
            <section class="column">
              <div class="column-head">
                <StatePip role={col.state.role} />
                <h2>{col.state.name}</h2>
                <span class="column-count">{col.count}</span>
              </div>
              <div class="column-body" data-state={col.state.id}>
                {#if drag.target?.stateId === col.state.id}
                  <i class="drop-line" style:top="{drag.target.top}px"></i>
                {/if}
                {#each col.items || [] as item (item.id)}
                  <div class="card-slot" class:landing={landing.includes(item.id)} class:kept={item.kept}
                       title={item.kept ? "No longer matches the filter. Hidden when the filter changes." : null}
                       in:receive={{ key: landing.includes(item.id) ? -item.id : item.id,
                                     instant: landing.includes(item.id) || added.has(item.id) }}
                       out:leaveCard={{ key: item.id }}
                       animate:move={{ duration: landing.includes(item.id) ? 0 : ms(GLIDE),
                                       easing: easeOut }}>
                    <Card {item} selected={list.selected.includes(item.id)}
                          focused={list.focused?.item.id === item.id}
                          dragging={drag.carries(item.id)}
                          onpick={list.choose} ongrab={grab} onreorder={reorder} onpreview={list.preview} onmenu={list.openMenu} />
                  </div>
                {/each}
                {#if !col.items?.length}
                  <div class="explain" style="padding:6px 2px">Nothing here.</div>
                {/if}
                {#if hidden(col)}
                  {#key col.cursor}
                    <div use:near={() => loadMore(col.state.id)}>
                      <LoadOlder label="Load {hidden(col)} more" onclick={() => loadMore(col.state.id)} />
                    </div>
                  {/key}
                {/if}
              </div>
            </section>
          {/each}
        </div>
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
              onclose={() => (list.menu = null)}
              onapplied={list.afterChange} />
  {/if}
{/if}
