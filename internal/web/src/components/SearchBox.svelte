<script>
  import { untrack } from "svelte";
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";
  import { api } from "../lib/api.js";
  import { navigate } from "../lib/router.svelte.js";

  let { value = "", placeholder = "Title and description", teamId = null, onsearch } = $props();

  const WAIT = 200;
  const LEAST = 2;
  const list = $props.id();

  let text = $state(untrack(() => value));
  let hits = $state([]);
  let active = $state(-1);
  let open = $state(false);
  let timer = null;
  let issued = 0;

  function typed() {
    clearTimeout(timer);
    issued++;
    active = -1;
    hits = [];
    const q = text.trim();
    open = true;
    if (q.length < LEAST) { hits = []; return; }
    timer = setTimeout(() => look(q), WAIT);
  }

  async function look(q) {
    const mine = ++issued;
    try {
      const items = await api.suggestItems(q, teamId);
      if (mine === issued) hits = items;
    } catch {
      if (mine === issued) hits = [];
    }
  }

  function go(item) {
    close();
    navigate(`/${item.identifier}`);
  }

  function close() {
    clearTimeout(timer);
    open = false;
    active = -1;
  }

  function key(e) {
    if (e.key === "Enter") {
      if (active >= 0 && hits[active]) { e.preventDefault(); go(hits[active]); return; }
      close();
      onsearch(text);
    } else if (e.key === "ArrowDown" && hits.length) {
      e.preventDefault();
      active = (active + 1) % hits.length;
    } else if (e.key === "ArrowUp" && hits.length) {
      e.preventDefault();
      active = (active - 1 + hits.length) % hits.length;
    } else if (e.key === "Escape") {
      close();
    }
  }
</script>

<div class="search-box">
  <Icon body={NAV.search} size={13} />
  <input class="input" {placeholder} aria-label="Search" role="combobox" aria-controls={list}
         aria-expanded={open && hits.length > 0} aria-autocomplete="list"
         aria-activedescendant={open && hits[active] ? `${list}-${active}` : null}
         bind:value={text} oninput={typed} onkeydown={key}
         onfocus={() => (open = true)}
         onblur={() => setTimeout(close, 120)} />
  {#if open && hits.length}
    <div class="search-suggestions" id={list} role="listbox" aria-label="Suggestions">
      {#each hits as item, i}
        <button class="search-suggestion" class:on={i === active} id="{list}-{i}" role="option"
                aria-selected={i === active} onmousedown={() => go(item)}>
          <span class="ident">{item.identifier}</span>
          <span class="title">{item.title}</span>
        </button>
      {/each}
    </div>
  {/if}
</div>
