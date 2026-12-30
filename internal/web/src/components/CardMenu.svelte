<script>

  import { untrack, tick } from "svelte";

  import { api } from "../lib/api.js";
  import { navigate } from "../lib/router.svelte.js";
  import { openModal, toast, failure } from "../lib/ui.svelte.js";
  import { rememberFocus } from "../lib/focus.js";
  import { moveMany, applyToAll } from "../lib/bulk.js";
  import { FIND, assigneeOptions, priorityOptions, bucketOptions } from "../lib/options.js";
  import { ranked } from "../lib/matches.js";
  import { cloneItem } from "../lib/create.js";
  import { NAV } from "../lib/icons.js";
  import Icon from "./Icon.svelte";
  import OptionIcon from "../dialogs/OptionIcon.svelte";
  import SplitDialog from "../dialogs/SplitDialog.svelte";

  let { ids, item, states, x, y, onapplied, onclose } = $props();

  const [picked, target, workStates] = untrack(() => [[...ids], item, states]);

  let el = $state(null);
  let one = picked.length === 1;
  const ticket = target.kind === "ticket";
  const head = one ? target.identifier : `${picked.length} selected`;

  const SUBS = {
    "Move to": { field: "state", now: target.stateId, options: () => workStates
      .filter((s) => s.role !== "rejected")
      .map((s) => ({ value: s.id, label: s.name, icon: { pip: s.role } })) },
    Assignee: { field: "assignee", now: target.assigneeId || 0, options: assigneeOptions },
    Priority: { field: "priority", now: target.priority, options: priorityOptions },
    Bucket: { field: "bucket", now: target.bucketId || 0, options: () => bucketOptions(target.bucketId) },
  };

  let sub = $state(null);
  let query = $state("");
  let wait = 0;
  async function openSub(name, row, keyboard = false) {
    if (sub?.name !== name) {
      const options = await SUBS[name].options();
      query = "";
      sub = { name, options, row };
    }
    if (keyboard) {
      await tick();
      el?.querySelector(".sub-menu input, .sub-menu button")?.focus();
    }
  }
  function closeSub() {
    sub?.row.focus();
    sub = null;
  }
  function hover(name, row) {
    clearTimeout(wait);
    wait = setTimeout(() => (name ? openSub(name, row) : (sub = null)), sub ? 160 : 60);
  }

  $effect(() => {
    const returnFocus = rememberFocus();
    el.querySelector("button").focus();
    const away = (e) => { if (!el?.contains(e.target)) onclose(); };
    const key = (e) => e.key === "Escape" && onclose();
    addEventListener("pointerdown", away, true);
    addEventListener("keydown", key);
    return () => {
      clearTimeout(wait);
      removeEventListener("pointerdown", away, true);
      removeEventListener("keydown", key);
      returnFocus();
    };
  });

  const MARGIN = 8;
  let viewportWidth = $state(innerWidth), viewportHeight = $state(innerHeight);
  let width = $state(0), height = $state(0), subWidth = $state(0), subHeight = $state(0);
  let scrollY = $state(0);
  const fit = (at, size, space) => Math.max(MARGIN, Math.min(at, space - size - MARGIN));
  const left = $derived(fit(x, width, viewportWidth));
  const top = $derived(fit(y, height, viewportHeight));
  const subLeft = $derived(fit(left + width + subWidth + MARGIN > viewportWidth
    ? left - subWidth + 1 : left + width - 1, subWidth, viewportWidth));
  const subTop = $derived(sub ? fit(top + sub.row.offsetTop - scrollY - 4, subHeight, viewportHeight) : 0);

  async function run(fn) {
    onclose();
    await tick();
    if (await fn()) onapplied();
  }

  const reject = () => run(() => moveMany(picked, workStates, (s) => s.role === "rejected",
    one ? target.identifier : ""));
  function apply(value) {
    const { field } = SUBS[sub.name];
    run(() => applyToAll(picked, field, value));
  }

  const clone = () => run(async () => {
    try {
      return !!(await cloneItem(await api.getItem(target.id), async () => {}));
    } catch (err) { failure(err); return false; }
  });

  const split = () => run(async () => {
    let full;
    try { full = await api.getItem(target.id); } catch (err) { failure(err); return false; }
    const created = await openModal(SplitDialog, { item: full });
    if (created) toast(`${created.identifier} created`);
    return true;
  });
</script>

<svelte:window bind:innerWidth={viewportWidth} bind:innerHeight={viewportHeight} />

{#snippet parent(name)}
  <button class="team-option" class:open={sub?.name === name} role="menuitem" aria-haspopup="menu"
          aria-expanded={sub?.name === name}
          onpointerenter={(e) => hover(name, e.currentTarget)}
          onclick={(e) => { clearTimeout(wait); openSub(name, e.currentTarget); }}
          onkeydown={(e) => e.key === "ArrowRight" && openSub(name, e.currentTarget, true)}>
    <span>{name}</span>
    <span class="sub-chevron"><Icon body={NAV.chevron} size={11} /></span>
  </button>
{/snippet}

{#snippet plain(label, fn)}
  <button class="team-option" role="menuitem" onpointerenter={() => hover(null)} onclick={fn}>{label}</button>
{/snippet}

<div class="card-menu" role="menu" aria-label={head} bind:this={el} bind:offsetWidth={width} bind:offsetHeight={height}
     onscroll={(e) => { scrollY = e.currentTarget.scrollTop; }} style="left:{left}px;top:{top}px">
  <span class="menu-head">{head}</span>
  {@render parent("Move to")}
  {@render plain("Reject…", reject)}
  <span class="menu-rule"></span>
  {@render parent("Assignee")}
  {@render parent("Priority")}
  {#if !one || ticket}{@render parent("Bucket")}{/if}
  {#if one}
    <span class="menu-rule"></span>
    {#if ticket}
      {@render plain("Clone", clone)}
      {@render plain("Split…", split)}
    {/if}
    {@render plain("Open", () => { onclose(); navigate(`/${target.identifier}`); })}
  {/if}

  {#if sub}
    <div class="card-menu sub-menu" role="menu" tabindex="-1" aria-label={sub.name}
         bind:offsetWidth={subWidth} bind:offsetHeight={subHeight}
         style="left:{subLeft}px;top:{subTop}px" onpointerenter={() => clearTimeout(wait)}
         onkeydown={(e) => e.key === "ArrowLeft" && e.target.tagName !== "INPUT" && closeSub()}>
      {#if FIND[sub.name]}
        <input class="input" aria-label={FIND[sub.name]} placeholder={FIND[sub.name]} bind:value={query}
               style="width:100%" />
      {/if}
      {#each ranked(sub.options, query) as o}
        <button class="team-option" class:on={one && o.value === SUBS[sub.name].now}
                role={one ? "menuitemradio" : "menuitem"} aria-checked={one ? o.value === SUBS[sub.name].now : null}
                onclick={() => apply(o.value)}>
          <OptionIcon icon={o.icon} />
          <span class="sub-label">{o.label}</span>
        </button>
      {/each}
    </div>
  {/if}
</div>
