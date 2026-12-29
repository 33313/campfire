<script>

  import { untrack, tick } from "svelte";
  import { flip } from "svelte/animate";
  import { crossfade, fade } from "svelte/transition";

  import { api } from "../lib/api.js";
  import { createListing } from "../lib/listing.svelte.js";
  import { createDrag, gapAt, grabs } from "../lib/drag.svelte.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { failure } from "../lib/ui.svelte.js";
  import { clearAway } from "../lib/bulk.js";
  import { pref, setPref } from "../lib/prefs.js";
  import { NAV } from "../lib/icons.js";
  import { ms, easeOut, QUICK, GLIDE } from "../lib/motion.js";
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
  import ErrorPanel from "../components/ErrorPanel.svelte";

  let { teamId } = $props();

  let doneKey = $derived(`done:${teamId}:board`);
  let allDone = $state(untrack(() => !!pref(doneKey)));

  const list = createListing({
    teamId: untrack(() => teamId),
    option: () => allDone,
    kind: () => "kind = ticket",
    fetch: (filter, signal) => api.getBoard(teamId, filter, allDone, 100, signal),
    items: (data) => data.columns.flatMap((c) => c.items || []),
    merge: keep,
    shown: celebrate,
  });
  let board = $derived(list.data);
  $effect(() => onNotify(list.refresh, list.touched));
  $effect(() => clearAway(() => { if (!drag.held) list.selected = []; }));

  let landing = $state([]);
  let ghost = null;
  let card = null;

  const [send, receive] = crossfade({
    duration: () => ms(GLIDE), easing: easeOut,
    fallback: (node, p) => fade(node, { duration: p.instant ? 0 : ms(QUICK) }),
  });
  const leaveCard = (node, params) =>
    board.rejected?.includes(params.key) ? burnRejected(node) : send(node, params);

  function finished(before, after) {
    const open = new Set(before.columns.filter((c) => c.state.role !== "final")
      .flatMap((c) => (c.items || []).map((i) => i.id)));
    return after.columns.filter((c) => c.state.role === "final")
      .flatMap((c) => (c.items || []).filter((i) => open.has(i.id)).map((i) => [i.id, c.state.id]));
  }

  async function celebrate(before, after) {
    const done = before ? finished(before, after) : [];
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

  async function drop(target, ids) {
    const copy = ghost;
    const home = ids.includes(+card.dataset.id) ? +card.dataset.id : ids[0];
    const origin = card.closest(".column-body")?.dataset.state;
    ghost = null;
    if (target) {
      landing = ids;
      let { stateId, after, before } = target;
      try {
        for (const id of ids) {
          await api.rankItem(id, stateId, after, before);
          after = id;
        }
      } catch (err) { failure(err); }
      await list.load();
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
  <ScreenHeader title="Board"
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
                                     instant: landing.includes(item.id) }}
                       out:leaveCard={{ key: item.id }}
                       animate:flip={{ duration: landing.includes(item.id) ? 0 : ms(GLIDE),
                                       easing: easeOut }}>
                    <Card {item} selected={list.selected.includes(item.id)}
                          focused={list.focused?.item.id === item.id}
                          dragging={drag.carries(item.id)}
                          onpick={list.choose} ongrab={grab} onpreview={list.preview} onmenu={list.openMenu} />
                  </div>
                {/each}
                {#if !col.items?.length}
                  <div class="explain" style="padding:6px 2px">Nothing here.</div>
                {/if}
              </div>
            </section>
          {/each}
        </div>
      </div>
    </div>

    {#if list.focused}
      <ItemPreview item={list.focused.item} comments={list.focused.comments} history={list.focused.history}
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
