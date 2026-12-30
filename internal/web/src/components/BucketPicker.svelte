<script>

  import { untrack } from "svelte";
  import { offeredBuckets } from "../lib/catalog.svelte.js";
  import { api } from "../lib/api.js";
  import { byUse, usedBucket } from "../lib/options.js";
  import { ranked } from "../lib/matches.js";
  import BucketIcon from "./BucketIcon.svelte";

  let { value = 0, invalid = false, label = "Bucket", onpick } = $props();

  let offered = $state([]);

  let input;
  let open = $state(false);
  let text = $state("");
  let active = $state(0);
  let place = $state({ left: 0, top: 0, width: 0 });
  const list = `bucket-offers-${Math.random().toString(36).slice(2)}`;

  let chosen = $state(null);
  $effect(() => {
    let alive = true;
    const id = value;
    chosen = null;
    if (id) api.getItem(id).then((b) => { if (alive) chosen = b; }).catch(() => {});
    return () => { alive = false; };
  });
  let live = $derived(byUse(chosen && !offered.some((b) => b.id === value)
    ? [...offered, chosen] : offered));
  const name = () => (chosen ? `${chosen.identifier}  ${chosen.title}` : "");
  const start = () => Math.max(0, live.findIndex((b) => b.id === value) + 1);
  $effect(() => {
    const n = name();
    untrack(() => {
      if (open && text) return;
      text = n;
      if (open) { active = start(); queueMicrotask(() => input.select()); }
    });
  });

  let offers = $derived.by(() => {
    const q = text.trim().toLowerCase();
    if (!open || q === name().toLowerCase() || !q) return [{ id: 0 }, ...live];
    return ranked(live, q);
  });

  function measure() {
    const r = input.getBoundingClientRect();
    place = { left: r.left, top: r.bottom + 4, width: r.width };
  }
  function show() {
    if (open) return;
    measure();
    const rising = input.closest(".dialog")?.getAnimations() || [];
    if (rising.length) Promise.all(rising.map((a) => a.finished)).then(measure, () => {});
    open = true;
    offered = [];
    active = start();
    offeredBuckets().then((list) => {
      offered = list;
      if (open && text === name()) active = start();
    });
    input.select();
  }
  function hide() {
    open = false;
    text = name();
  }
  function pick(b) {
    hide();
    if (b.id) usedBucket(b.id);
    onpick?.(b.id);
  }

  function key(e) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (!open) return show();
      const n = offers.length;
      if (n) active = (active + (e.key === "ArrowDown" ? 1 : n - 1)) % n;
      queueMicrotask(() => document.getElementById(list)?.children[active]?.scrollIntoView({ block: "nearest" }));
    } else if (e.key === "Enter" && open) {
      e.preventDefault();
      if (offers[active]) pick(offers[active]);
    } else if (e.key === "Escape" && open) {
      e.stopPropagation();
      hide();
    }
  }
</script>

<div class="bucket-picker">
  {#if chosen}
    <span class="bucket-picker-icon"><BucketIcon name={chosen.icon} size={13} color={chosen.color} /></span>
  {/if}
  <input class="input" class:error={invalid} class:iconed={!!chosen} bind:this={input} bind:value={text}
         aria-label={label} placeholder="None" autocomplete="off" spellcheck="false"
         role="combobox" aria-controls={list} aria-expanded={open} aria-autocomplete="list"
         aria-activedescendant={open && offers[active] ? `${list}-${active}` : null}
         onfocus={show} onclick={show} oninput={() => { if (!open) show(); active = 0; }}
         onkeydown={key} onblur={hide} />
</div>

{#if open}
  <div class="query-offers bucket-offers" id={list} role="listbox"
       style="left:{place.left}px;top:{place.top}px;width:{place.width}px">
    {#each offers as b, i (b.id)}
      <button class="search-suggestion" class:on={i === active} id="{list}-{i}" role="option" aria-selected={i === active}
              onmousedown={(e) => { e.preventDefault(); pick(b); }} onmouseenter={() => (active = i)}>
        {#if b.id}
          <BucketIcon name={b.icon} size={13} color={b.color} />
          <span class="ident">{b.identifier}</span>
          <span class="title">{b.title}</span>
        {:else}
          <span class="title">No bucket</span>
        {/if}
      </button>
    {:else}
      <div class="explain" style="padding:6px">No bucket matches.</div>
    {/each}
  </div>
{/if}
