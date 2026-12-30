<script>
  import Dialog from "../components/Dialog.svelte";
  import OptionIcon from "./OptionIcon.svelte";
  import { ranked } from "../lib/matches.js";

  let { title, options, any = false, explain = null, find = null, close } = $props();

  let query = $state("");
  let shown = $derived(ranked(options, query));

  function pickFirst(e) {
    if (e.key !== "Enter" || e.isComposing || !query.trim() || !shown.length) return;
    e.preventDefault();
    close(shown[0].value);
  }
</script>

<Dialog {title} lookup {close}>
  {#snippet body()}
    {#if explain}<p class="explain">{explain}</p>{/if}
    {#if find}
      <input class="input" aria-label={find} placeholder={find} bind:value={query} onkeydown={pickFirst} />
    {/if}
    {#if any}
      <button class="option-row" onclick={() => close(null)}>Any</button>
    {/if}
    {#each shown as o}
      <button class="option-row" onclick={() => close(o.value)}>
        <OptionIcon icon={o.icon} />
        <span>{o.label}</span>
        {#if o.note}<span class="note">{o.note}</span>{/if}
      </button>
    {:else}
      <span class="explain">Nothing matches.</span>
    {/each}
  {/snippet}
</Dialog>
