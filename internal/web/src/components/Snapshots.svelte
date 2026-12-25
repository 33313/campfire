<script>
  import Section from "./Section.svelte";
  import ConfirmDialog from "../dialogs/ConfirmDialog.svelte";
  import { api } from "../lib/api.js";
  import { failure, openModal, toast } from "../lib/ui.svelte.js";
  import { plural } from "../lib/format.js";

  let { snapshots, reload, restoring = $bindable("") } = $props();
  let checks = $state({});
  let busy = $state("");
  let restored = $state(false);
  let uncertain = $state(false);
  const name = (s) => s.path.split(/[\\/]/).pop();
  const taken = (s) => new Date(s.taken).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "medium" });
  const interval = (value) => value.replace(/^(\d+)([hm])$/, (_, n, unit) =>
    plural(Number(n), unit === "h" ? "hour" : "minute"));

  async function create() {
    busy = "create";
    try {
      await api.createSnapshot();
      toast("Snapshot saved");
    } catch (err) { failure(err); }
    await reload();
    busy = "";
  }

  async function remove(s) {
    if (!await openModal(ConfirmDialog, {
      title: `Delete the snapshot from ${taken(s)}?`,
      lines: ["Your current data and other snapshots stay intact."],
      consequence: "Cannot be undone", action: "Delete",
    })) return;
    busy = "delete";
    try { await api.deleteSnapshot(name(s)); } catch (err) { failure(err); }
    await reload();
    busy = "";
  }

  async function check(s, restore = false) {
    busy = s.path;
    try {
      const out = await api.verifySnapshot(s.path);
      const missing = out.missing || [];
      checks[s.path] = missing;
      if (!restore) return;
      const lines = [
        "All teams, items, accounts and files will return to this date. Campfire keeps a separate copy of the current database on the server.",
        "Everyone will need to sign in again with their credentials from that date. Agent tokens, invites and password reset links will stop working.",
      ];
      if (missing.length) lines.unshift(`${plural(missing.length, "file")} cannot be recovered. The affected media IDs are ${missing.join(", ")}.`);
      if (!await openModal(ConfirmDialog, {
        title: `Restore Campfire to ${taken(s)}?`, lines, confirmWord: "RESTORE",
        consequence: "Restarts Campfire", action: missing.length ? "Restore without missing files" : "Restore snapshot",
      })) return;
      await apply(s, missing);
    } catch (err) { failure(err); }
    finally { busy = ""; }
  }

  async function apply(s, missing) {
    restoring = "Preparing the restored database…";
    let job;
    try { job = await api.applySnapshot(name(s), missing); }
    catch (err) {
      if (!err.status) { uncertain = true; return; }
      restoring = "";
      throw err;
    }
    restoring = "Restarting Campfire…";
    for (let i = 0; i < 120; i++) {
      await new Promise((resolve) => setTimeout(resolve, 1000));
      const status = await api.restoreStatus(job.id).catch(() => null);
      if (!status?.finished) continue;
      if (!status.success) {
        restoring = "";
        failure("Restore failed. Campfire kept the current database. Check the server log.");
        return;
      }
      restored = true;
      restoring = `Restored the snapshot from ${taken(s)}.`;
      if (missing.length) restoring += ` Skipped ${plural(missing.length, "file")}.`;
      return;
    }
    uncertain = true;
  }
</script>

<Section title="Snapshots">
  {#snippet children()}
    {#if restoring}
      <div role="status" class="toolbar">
        {#if uncertain}
          <span>Couldn’t confirm the restore. Check the server log before trying again.</span>
          <button class="btn" onclick={() => location.reload()}>Reload</button>
        {:else}
          <span>{restoring}</span>
          {#if restored}<button class="btn primary" onclick={() => location.assign("/")}>Sign in</button>{/if}
        {/if}
      </div>
    {:else}
      <div class="toolbar">
        <div>
          {#if snapshots.enabled}
            Automatic backups every {interval(snapshots.interval)}
          {:else}
            Automatic backups are off
          {/if}
          {#if snapshots.keep > 0}
            <div class="muted">Campfire keeps the latest {plural(snapshots.keep, "complete snapshot")}.</div>
          {/if}
        </div>
        <button class="btn primary" disabled={!!busy} onclick={create}>
          {busy === "create" ? "Saving…" : "Create snapshot"}
        </button>
      </div>
      {#each snapshots.snapshots || [] as s (s.path)}
        {@const tooNew = s.version > snapshots.version}
        {@const checked = checks[s.path]}
        {@const missing = s.missing || checked}
        {@const blocked = tooNew || (!s.verified && !s.missing)}
        <div class="entry">
          <div>
            <strong>{taken(s)}</strong>
            <div aria-live="polite" class="muted" class:problem={blocked || missing?.length}>
              {#if tooNew}Requires a newer version of Campfire
              {:else if blocked}Can’t read this snapshot
              {:else if busy === s.path}Verifying records and files…
              {:else if missing?.length}{plural(missing.length, "file")} missing or damaged
              {:else if checked}Records and files verified
              {:else}Records checked{/if}
            </div>
          </div>
          <div class="actions">
            <button class="btn quiet" disabled={blocked || !!busy} onclick={() => check(s)}>Verify files</button>
            <button class="btn" disabled={blocked || !!busy} onclick={() => check(s, true)}>Restore…</button>
            <button class="btn quiet" disabled={!!busy} onclick={() => remove(s)}>Delete</button>
          </div>
        </div>
      {:else}
        <p>No snapshots yet. Create one to save a copy of your records and files.</p>
      {/each}
      <details>
        <summary>Storage details</summary>
        <dl class="facts">
          <dt class="field-label">Folder</dt><dd>{snapshots.directory}</dd>
          <dt class="field-label">Current schema</dt><dd>{snapshots.version}</dd>
        </dl>
        {#if snapshots.snapshots?.length}
          <table class="table">
            <thead><tr><th>Snapshot</th><th>Records only</th><th>Schema</th></tr></thead>
            <tbody>
              {#each snapshots.snapshots as s (s.path)}
                <tr><td>{name(s)}</td><td>{(s.size / 1e6).toFixed(1)} MB</td><td>{s.version || "—"}</td></tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </details>
    {/if}
  {/snippet}
</Section>

<style>
  .toolbar, .entry { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:12px; padding:14px 0; font-size:14px }
  .entry, details { border-top:1px solid var(--border) }
  .muted { color:var(--muted); font-size:13px; margin-top:4px }
  .problem { color:var(--alert) }
  summary { cursor:pointer; padding:14px 0; font-size:13px }
  details { overflow:auto }
  .table tbody tr { cursor:default }
</style>
