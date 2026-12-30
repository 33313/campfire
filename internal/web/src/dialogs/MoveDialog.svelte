<script>
  import { untrack } from "svelte";
  import Dialog from "../components/Dialog.svelte";
  import StatePip from "../components/StatePip.svelte";
  import RoleBadge from "../components/RoleBadge.svelte";
  import { plural } from "../lib/format.js";

  let { states, count = 1, identifiers = "", close } = $props();

  const onlyReject = untrack(() => states.length === 1 && states[0].role === "rejected");
  let stateId = $state(untrack(() => (onlyReject ? states[0].id : null)));
  let reason = $state("cancelled");
  let note = $state("");
  let target = $derived(states.find((s) => s.id === stateId));
  let rejecting = $derived(target?.role === "rejected");
  let moved = $derived(identifiers || plural(count, "item"));
</script>

<Dialog title={onlyReject ? `Reject ${moved}` : count > 1 ? `Move ${count} items` : "Move to a state"} {close}>
  {#snippet body()}
    {#if !onlyReject}
      {#if identifiers}<div class="explain">{identifiers}</div>{/if}
      <div style="display:flex;flex-direction:column;gap:2px">
        {#each states as s}
          <button class="option-row" class:on={stateId === s.id} aria-pressed={stateId === s.id} onclick={() => (stateId = s.id)}>
            <StatePip role={s.role} />
            <span>{s.name}</span>
            <RoleBadge role={s.role} />
          </button>
        {/each}
      </div>
    {/if}
    {#if rejecting}
      <div class="field" role="group" aria-label="Reason">
        <span class="field-label">Reason</span>
        <div style="display:flex;gap:6px">
          {#each ["cancelled", "duplicate"] as r}
            <button class="chip" class:on={reason === r} aria-pressed={reason === r} onclick={() => (reason = r)}>{r}</button>
          {/each}
        </div>
      </div>
      <label class="field">
        <span class="field-label">Note — optional</span>
        <input class="input" placeholder="Optional note" bind:value={note} />
      </label>
    {/if}
  {/snippet}
  {#snippet footer()}
    <span class="consequence">{target ? `Moves ${moved} to ${target.name}` : "Nothing chosen"}</span>
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>Cancel</button>
      <button class="btn primary" disabled={!stateId}
              onclick={() => close({ stateId, reason, note })}>{onlyReject ? "Reject" : "Move"}</button>
    </div>
  {/snippet}
</Dialog>
