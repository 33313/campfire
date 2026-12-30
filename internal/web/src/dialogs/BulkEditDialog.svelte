<script>
  import Dialog from "../components/Dialog.svelte";
  import OptionIcon from "./OptionIcon.svelte";
  import { plural } from "../lib/format.js";
  import { ranked } from "../lib/matches.js";
  import { FIND } from "../lib/options.js";

  let { field, count, options, close } = $props();

  const CLEARING = { Assignee: "Remove assignee", Bucket: "Remove from bucket" };
  let named = $derived(options.map((o) =>
    (o.value === 0 ? { ...o, label: CLEARING[field], title: CLEARING[field] } : o)));

  let value = $state(null);
  let query = $state("");
  let shown = $derived(ranked(named, query));
  let chosen = $derived(shown.some((o) => o.value === value));

  function focusList(list) {
    if (!list.querySelector("input")) list.focus();
  }

  function arrow(e) {
    const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (!step) return;
    e.preventDefault();
    const rows = [...e.currentTarget.querySelectorAll(".option-row")];
    const at = rows.indexOf(document.activeElement);
    rows.at(at < 0 && step < 0 ? -1 : (at + step) % rows.length)?.focus();
  }
</script>

<Dialog title="{field} for {plural(count, 'item')}" {close}>
  {#snippet body()}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div role="group" aria-label={field} tabindex="-1" use:focusList onkeydown={arrow}
         style="display:flex;flex-direction:column;gap:2px;outline:none">
      {#if FIND[field]}
        <input class="input" aria-label={FIND[field]} placeholder={FIND[field]} bind:value={query} />
      {/if}
      {#each shown as o}
        <button class="option-row" class:on={value === o.value} aria-pressed={value === o.value}
                onclick={() => (value = o.value)}>
          <OptionIcon icon={o.icon} />
          <span>{o.label}</span>
          {#if o.note}<span class="note">{o.note}</span>{/if}
        </button>
      {/each}
    </div>
  {/snippet}
  {#snippet footer()}
    <span class="consequence">{chosen ? plural(count, "event") : "Nothing chosen"}</span>
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>Cancel</button>
      <button class="btn primary" disabled={!chosen} onclick={() => close({ value })}>Apply</button>
    </div>
  {/snippet}
</Dialog>
