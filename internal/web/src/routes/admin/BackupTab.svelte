<script>
  import { api } from "../../lib/api.js";
  import { liveData } from "../../lib/live.svelte.js";
  import { openModal, failure } from "../../lib/ui.svelte.js";
  import { when } from "../../lib/format.js";
  import Section from "../../components/Section.svelte";
  import ShowOnceDialog from "../../dialogs/ShowOnceDialog.svelte";
  import Snapshots from "./Snapshots.svelte";

  let { active, restoring = $bindable("") } = $props();

  let snapshots = $state(null);
  let replica = $derived(snapshots?.replica);

  const backups = liveData({
    active: () => active,
    paused: () => !!restoring,
    fetch: api.listSnapshots,
    apply: (v) => { snapshots = v; },
    changes: { fields: ["snapshots"] },
  });

  const at = (t) => when(Date.parse(t) * 1000, true);
  const local = (t) => {
    const d = new Date(t);
    return new Date(d - d.getTimezoneOffset() * 60e3).toISOString().slice(0, 16);
  };

  let moment = $state("");
  async function restoreMoment() {
    const out = await api.restoreAt(new Date(moment).toISOString()).catch(failure);
    if (out) await openModal(ShowOnceDialog, {
      title: "Restore from a shell", explain: out.note, value: out.command,
    });
  }
</script>

{#if !active}{:else if backups.error}
  <Section title="Backup and restore">
    {#snippet children()}<p class="explain">Snapshots are unavailable.</p>{/snippet}
  </Section>
{:else if snapshots}
  <Snapshots {snapshots} reload={backups.refresh} bind:restoring />
  {#if !restoring}
    <Section title="Point-in-time recovery" sub={replica ? "On" : "Off"}>
      {#snippet children()}
        {#if !replica}
          <details>
            <summary style="cursor:pointer">How to recover changes between snapshots</summary>
            <p>Set <code>snapshots.replica</code> in Campfire’s configuration to a folder on a separate disk
              and restart Campfire. Recovery starts when the replica begins recording changes.</p>
          </details>
        {:else if !replica.from}
          <p>Preparing the replica in <code>{replica.directory}</code>. Recovery times will appear here once it’s ready.</p>
        {:else}
          <p>Choose a time between {at(replica.from)} and {at(replica.to)} to recover from the replica.</p>
          <div style="display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin-top:10px">
            <input class="input" type="datetime-local" aria-label="Moment to restore to"
                   min={local(replica.from)} max={local(replica.to)} bind:value={moment} />
            <button class="btn" disabled={!moment} onclick={restoreMoment}>Get restore command</button>
          </div>
          <details style="margin-top:10px">
            <summary style="cursor:pointer">Replica folder</summary>
            <code>{replica.directory}</code>
          </details>
        {/if}
      {/snippet}
    </Section>
  {/if}
{/if}
