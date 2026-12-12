<script>

  import { untrack, tick } from "svelte";
  import { flip } from "svelte/animate";
  import { crossfade, fade } from "svelte/transition";

  import { api, peek } from "../lib/api.js";
  import { latest } from "../lib/latest.js";
  import { app, viewsOn } from "../lib/state.svelte.js";
  import { onNotify, touches } from "../lib/stream.svelte.js";
  import { failure } from "../lib/ui.svelte.js";
  import { createItem } from "../lib/create.js";
  import { keepAfter, clearAway, pick } from "../lib/bulk.js";
  import { pref, setPref } from "../lib/prefs.js";
  import { NAV } from "../lib/icons.js";
  import { ms, easeOut, QUICK, GLIDE } from "../lib/motion.js";
  import { burnRejected, kindle } from "../lib/embers.js";
  import { conjoin, quote } from "../lib/csql.js";
  import { lift } from "../lib/ghost.js";

  import Icon from "../components/Icon.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import SearchBox from "../components/SearchBox.svelte";
  import FilterBar from "../components/FilterBar.svelte";
  import SelectionBar from "../components/SelectionBar.svelte";
  import StatePip from "../components/StatePip.svelte";
  import Card from "../components/Card.svelte";
  import CardMenu from "../components/CardMenu.svelte";
  import ItemPreview, { fetchPreview } from "../components/ItemPreview.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";

  let { teamId } = $props();

  let team = $state(null);
  let states = $state([]);
  let board = $state(null);
  let error = $state(null);
  let selected = $state([]);
  let focused = $state(null);
  let menu = $state(null);
  let drag = $state(null);
  let landing = $state([]);
  let ghost = null;
  let held = null;
  $effect(() => clearAway(() => { if (!drag) selected = []; }));

  let key = $derived(`buckets:${teamId}:board`);
  let showBuckets = $state(untrack(() => !!pref(key)));
  let doneKey = $derived(`done:${teamId}:board`);
  const TZ = Intl.DateTimeFormat().resolvedOptions().timeZone;
  let allDone = $state(untrack(() => !!pref(doneKey)));

  let applied = $state({ csql: "", text: "" });
  const ask = latest();
  let drawn = "";
  const asking = (filter) => JSON.stringify([filter, viewsOn().map((v) => [v.id, v.query]), showBuckets, allDone]);

  $effect(() => {
    const now = asking(applied);
    untrack(() => { if (now !== drawn) load(); });
  });

  const [send, receive] = crossfade({
    duration: () => ms(GLIDE), easing: easeOut,
    fallback: (node, p) => fade(node, { duration: p.instant ? 0 : ms(QUICK) }),
  });
  let rejected = new Set();
  const leaveCard = (node, params) => rejected.has(params.key) ? burnRejected(node) : send(node, params);

  function finished(before, after) {
    const open = new Set(before.columns.filter((c) => c.state.role !== "final")
      .flatMap((c) => (c.items || []).map((i) => i.id)));
    return after.columns.filter((c) => c.state.role === "final")
      .flatMap((c) => (c.items || []).filter((i) => open.has(i.id)).map((i) => [i.id, c.state.id]));
  }

  const composed = (filter) => conjoin(filter.csql,
    filter.text && `text ~ ${quote(filter.text)}`, !showBuckets && "kind = ticket");
  const fetchBoard = (filter, signal) => api.getBoard(teamId,
    { csql: composed(filter).query, viewIds: viewsOn().map((v) => v.id), tz: TZ }, allDone, 100, signal);

  let known = false;
  {
    const was = [peek(() => api.getTeam(teamId)), peek(() => api.listWorkStates(teamId)),
      peek(() => fetchBoard(applied))];
    if (was.every(Boolean)) {
      team = was[0];
      states = was[1];
      board = was[2];
    }
  }

  async function load(filter = applied) {
    const key = asking(filter);
    const shown = board;
    const res = await ask(async (signal) => {
      if (!known) [team, states] = await Promise.all([api.getTeam(teamId), api.listWorkStates(teamId)]);
      known = true;
      const next = await fetchBoard(filter, signal);
      const rejected = key === drawn && shown ? await keep(shown, next) : [];
      return { next, rejected };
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
    try {
      const before = board;
      rejected = new Set(res.value.rejected);
      board = res.value.next;
      applied = filter;
      drawn = key;
      if (before) {
        const done = finished(before, board);
        if (done.length) {
          await tick();
          setTimeout(() => done.slice(0, 6).forEach(([id, state], i) => kindle(
            document.querySelector(`.column-body[data-state="${state}"] .card[data-id="${id}"]`),
            i * 0.09)), ms(GLIDE));
        }
      }
      if (focused) focused = await fetchPreview(focused.item.id).catch(() => null);
      error = null;
    } catch (err) {
      error = err;
    }
    return { ok: true };
  }

  let onScreen = $derived(new Set((board?.columns || []).flatMap((c) => c.items || [])
    .flatMap((i) => [i.identifier, i.bucketIdentifier])));
  $effect(() => onNotify(refresh, (n) => n.teamId === teamId || touches(n, onScreen, teamId)
    || (showBuckets && n.kind.startsWith("item."))));

  async function keep(shown, next) {
    const there = new Set(next.columns.flatMap((c) => (c.items || []).map((i) => i.id)));
    const gone = shown.columns.flatMap((c) => c.items || []).filter((i) => !there.has(i.id)).slice(0, 10);
    if (!gone.length) return [];
    const found = await Promise.all(gone.map((i) => api.getItem(i.id).catch(() => null)));
    const columns = new Map(next.columns.map((c) => [c.state.id, c]));
    for (const item of found) {
      const col = item && item.teamId === teamId && columns.get(item.stateId);
      if (!col) continue;
      const items = (col.items ||= []);
      const at = items.findIndex((i) => i.rank > item.rank);
      items.splice(at < 0 ? items.length : at, 0, { ...item, kept: true });
    }
    return found.filter((i) => i?.teamId === teamId && i.kind === "ticket" && i.stateRole === "rejected")
      .map((i) => i.id);
  }

  async function preview(item) {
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
  function setAllDone(on) {
    allDone = on;
    setPref(doneKey, on);
  }
  let anchor = null;
  function choose(id, range) {
    const order = (board?.columns || []).flatMap((c) => (c.items || []).map((i) => i.id));
    ({ selected, anchor } = pick({ selected, anchor, previewed: focused?.item.id, order, id, range }));
  }

  const create = () => createItem({ team, states, reload: () => load() });

  async function afterChange() {
    await load();
    selected = keepAfter(selected, new Set(board.columns.flatMap((c) => (c.items || []).map((i) => i.id))));
  }

  function openMenu(item, x, y) {
    if (!selected.includes(item.id)) selected = [item.id];
    menu = { item, ids: [...selected], x, y };
  }

  function grab(item, e) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
    const ids = !selected.includes(item.id) ? [item.id]
      : (board?.columns || []).flatMap((c) => c.items || [])
        .map((i) => i.id).filter((id) => selected.includes(id));
    drag = { ids, x: e.clientX, y: e.clientY, live: false, target: null };
    held = e.currentTarget;
    addEventListener("pointermove", move);
    addEventListener("pointerup", release);
    addEventListener("pointercancel", cancel);
    addEventListener("keydown", escape);
  }

  function move(e) {
    if (!drag.live) {
      if (Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 5) return;
      drag.live = true;
      getSelection()?.removeAllRanges();
      document.body.classList.add("grabbing");
      ghost = lift(held, drag.x, drag.y, drag.ids.length);
    }
    ghost.move(e.clientX, e.clientY);
    pointer = { x: e.clientX, y: e.clientY };
    drag.target = targetAt(e.clientX, e.clientY);
    if (!scrolling) scrolling = requestAnimationFrame(autoscroll);
  }

  const EDGE = 48;
  const EDGE_SPEED = 1100;
  let scrolling = 0, last = 0, pointer = { x: 0, y: 0 };
  const carry = { x: 0, y: 0 };

  function pull(at, lo, hi) {
    const zone = Math.min(EDGE, (hi - lo) / 4);
    const depth = at < lo + zone ? (at - lo - zone) / zone : at > hi - zone ? (at - hi + zone) / zone : 0;
    if (Math.abs(depth) > 1 + EDGE / zone) return 0;
    return Math.sign(depth) * Math.min(1, Math.abs(depth)) ** 2;
  }

  function autoscroll(now) {
    if (!drag?.live) { scrolling = 0; last = 0; return; }
    const dt = last ? Math.min(now - last, 50) / 1000 : 0;
    last = now;
    const { x, y } = pointer;
    const step = (axis, speed) => {
      const want = speed * EDGE_SPEED * dt + carry[axis];
      const whole = Math.trunc(want);
      carry[axis] = speed ? want - whole : 0;
      return whole;
    };
    const board = document.querySelector(".board")?.parentElement;
    const body = board?.closest(".body");
    let moved = false;
    if (body) {
      const r = body.getBoundingClientRect();
      const by = step("y", pull(y, r.top, r.bottom));
      if (by) { const was = body.scrollTop; body.scrollTop += by; moved ||= body.scrollTop !== was; }
    }
    if (board) {
      const r = board.getBoundingClientRect();
      const bx = step("x", pull(x, r.left, r.right));
      if (bx) { const was = board.scrollLeft; board.scrollLeft += bx; moved ||= board.scrollLeft !== was; }
    }
    if (moved) drag.target = targetAt(x, y);
    scrolling = requestAnimationFrame(autoscroll);
  }

  function targetAt(x, y) {
    const body = document.elementFromPoint(x, y)?.closest(".column")?.querySelector(".column-body");
    if (!body) return null;
    let after = 0, before = 0, edge = null;
    for (const el of body.querySelectorAll(".card[data-id]")) {
      if (drag.ids.includes(+el.dataset.id)) continue;
      const box = el.getBoundingClientRect();
      if (y < box.top + box.height / 2) { before = +el.dataset.id; edge = box.top - 4; break; }
      after = +el.dataset.id; edge = box.bottom + 4;
    }
    const frame = body.getBoundingClientRect();
    const top = (edge ?? frame.top + 10) - frame.top + body.scrollTop - 1;
    return { stateId: +body.dataset.state, after, before, top };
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

  async function drop(target, ids) {
    const copy = ghost;
    const home = ids.includes(+held.dataset.id) ? +held.dataset.id : ids[0];
    const origin = held.closest(".column-body")?.dataset.state;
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
      await load();
      await tick();
    }
    const at = (state) => state &&
      document.querySelector(`.column-body[data-state="${state}"] .card[data-id="${home}"]`);
    const spot = at(target?.stateId) || at(origin);
    await copy.land(spot?.getBoundingClientRect());
    landing = [];
  }
</script>

{#if error}
  <ErrorPanel {error} retry={() => load()} />
{:else if board}
  <ScreenHeader title="Board"
                sub="{board.team.shortCode} · {board.columns.length} of {states.length} states">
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
      <FilterBar {teamId} {applied} {apply} {showBuckets} {setShowBuckets} {allDone} {setAllDone} />
    </div>
    {#if selected.length}
      <SelectionBar ids={selected} {states}
                    onapplied={afterChange}
                    onclear={() => (selected = [])} />
    {/if}
  </div>

  <div class="body">
    <div class="backlog-layout">
      <div class="grow" style="overflow-x:auto">
        <div class="board">
          {#each board.columns as col (col.state.id)}
            <section class="column">
              <div class="column-head">
                <StatePip role={col.state.role} />
                <h2>{col.state.name}</h2>
                <span class="column-count">{col.count}</span>
              </div>
              <div class="column-body" data-state={col.state.id}>
                {#if drag?.target?.stateId === col.state.id}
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
                    <Card {item} selected={selected.includes(item.id)}
                          focused={focused?.item.id === item.id}
                          dragging={drag?.live && drag.ids.includes(item.id)}
                          onpick={choose} ongrab={grab} onpreview={preview} onmenu={openMenu} />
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

      {#if focused}
        <ItemPreview item={focused.item} comments={focused.comments} history={focused.history}
                     onclose={() => (focused = null)}
                     onchange={() => load()} />
      {/if}
    </div>
  </div>

  {#if menu}
    <CardMenu ids={menu.ids} item={menu.item} {states} x={menu.x} y={menu.y}
              onclose={() => (menu = null)}
              onapplied={afterChange} />
  {/if}
{/if}
