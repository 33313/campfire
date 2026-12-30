<script>
  import { tick } from "svelte";
  import Dialog from "../components/Dialog.svelte";
  import ItemSearch from "../components/ItemSearch.svelte";
  import RelationList from "../components/RelationList.svelte";
  import { RELATION_LABELS } from "../lib/icons.js";

  let { item, close } = $props();

  let kind = $state("blocks");
  let other = $state(null);
  let add = $state();

  async function pick(it) {
    other = it;
    await tick();
    add.focus();
  }
</script>

<Dialog title="Add a relation" dirty={!!other} {close}>
  {#snippet body()}
    <label class="field">
      <span class="field-label">Kind</span>
      <select class="input" bind:value={kind}>
        {#each Object.entries(RELATION_LABELS) as [value, label]}<option {value}>{label}</option>{/each}
      </select>
    </label>
    <div class="field">
      <span class="field-label">To</span>
      {#if other}
        <div>
          <RelationList relations={[{ ...other, kind }]} compact links={false} onremove={() => (other = null)} />
        </div>
      {:else}
        <ItemSearch label="To" placeholder="A title or an identifier, such as {item.identifier}"
                    exclude={[item.id]} onpick={pick} />
      {/if}
    </div>
    <p class="explain">Relations may cross teams and may link a ticket to a bucket.</p>
  {/snippet}
  {#snippet footer()}
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>Cancel</button>
      <button class="btn primary" bind:this={add} disabled={!other} onclick={() => close({ kind, other })}>Add</button>
    </div>
  {/snippet}
</Dialog>
