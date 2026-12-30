<script>

  import { tick } from "svelte";
  import { app } from "../lib/state.svelte.js";
  import { NAV } from "../lib/icons.js";
  import Icon from "./Icon.svelte";

  let { labels = [], draft = $bindable(""), onadd, onremove } = $props();

  let active = $state(0);
  let open = $state(false);
  let plus = $state();
  const list = $props.id();

  async function shut() {
    draft = "";
    open = false;
    await tick();
    plus?.focus();
  }

  let matches = $derived.by(() => {
    const typed = draft.trim().toLowerCase();
    if (!typed) return [];
    return app.labels
      .map((l) => l.name)
      .filter((n) => !labels.includes(n) && n.toLowerCase().startsWith(typed))
      .slice(0, 6);
  });

  const focus = (el) => el.focus();

  function add(name) {
    const value = (name ?? draft).trim();
    draft = "";
    active = 0;
    if (value && !labels.includes(value)) onadd(value);
  }

  function key(e) {
    if (e.key === "Enter") {
      e.preventDefault();
      add(matches[active]);
    } else if (e.key === "ArrowDown" && matches.length) {
      e.preventDefault();
      active = (active + 1) % matches.length;
    } else if (e.key === "ArrowUp" && matches.length) {
      e.preventDefault();
      active = (active - 1 + matches.length) % matches.length;
    } else if (e.key === "Escape") {
      e.stopPropagation();
      shut();
    } else if (e.key === "Backspace" && !draft && labels.length) {
      onremove(labels[labels.length - 1]);
    } else {
      active = 0;
    }
  }
</script>

<div class="label-editor">
  {#each labels as name}
    <span class="label-chip">
      <span>{name}</span>
      <button class="btn quiet" style="padding:0;height:auto;border:0"
              aria-label="Remove {name}" onclick={() => onremove(name)}>
        <Icon body={NAV.close} size={9} />
      </button>
    </span>
  {/each}
  {#if open || draft}
    <input class="label-input" aria-label="Labels" role="combobox" aria-controls={list}
           aria-expanded={matches.length > 0} aria-autocomplete="list"
           aria-activedescendant={matches[active] ? `${list}-${active}` : null} bind:value={draft} onkeydown={key}
           use:focus onblur={() => setTimeout(() => { active = 0; open = false; }, 0)} />
  {:else}
    <button type="button" class="btn quiet label-add" aria-label="Add a label" title="Add a label"
            bind:this={plus} onclick={() => (open = true)}>
      <Icon body={NAV.plus} size={11} />
    </button>
  {/if}
  {#if matches.length}
    <div class="label-suggestions" id={list} role="listbox" aria-label="Suggestions">
      {#each matches as name, i}
        <button class="label-suggestion" class:on={i === active} id="{list}-{i}" role="option"
                aria-selected={i === active} onmousedown={() => add(name)}>
          <b>{name.slice(0, draft.trim().length)}</b><span>{name.slice(draft.trim().length)}</span>
        </button>
      {/each}
    </div>
  {/if}
</div>
