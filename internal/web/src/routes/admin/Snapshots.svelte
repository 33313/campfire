<script>
  import Section from "../../components/Section.svelte";
  import ConfirmDialog from "../../dialogs/ConfirmDialog.svelte";
  import { api } from "../../lib/api.js";
  import { closeStream, openStream } from "../../lib/stream.svelte.js";
  import { failure, openModal, toast } from "../../lib/ui.svelte.js";
  import { plural } from "../../lib/format.js";

  let { snapshots, reload, restoring = $bindable("") } = $props();
  let checks = $state({});
  let busy = $state("");
  let restored = $state(false);
  let uncertain = $state(false);
  const name = (s) => s.path.split(/[\\/]/).pop();
  const taken = (s) => new Date(s.taken).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "long" });
  const interval = (value) => value.replace(/^(\d+)([hm])$/, (_, n, unit) =>
    plural(Number(n), unit === "h" ? "hour" : "minute"));

  let picker = $state();

  async function importSnapshot(event) {
    const file = event.target.files[0];
    if (!file) return;
    event.target.value = "";
    busy = "import";
    try {
      const snap = await api.importSnapshot(file);
      await reload();
      toast("Snapshot imported");
      await check(snap, true, snap.missing || []);
    } catch (err) { failure(err); }
    finally { busy = ""; }
  }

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
      filenames: [name(s)],
      lines: ["Your current data and other snapshots stay intact."],
      consequence: "Cannot be undone", action: "Delete",
    })) return;
    busy = "delete";
    try { await api.deleteSnapshot(name(s)); } catch (err) { failure(err); }
    await reload();
    busy = "";
  }

  async function check(s, restore = false, verified) {
    busy = s.path;
    try {
      const missing = verified ?? (await api.verifySnapshot(s.path)).missing ?? [];
      checks[s.path] = missing;
      if (!restore) return;
      const lines = [
        "All teams, items, accounts and files will return to this date. Campfire keeps a separate copy of the current database on the server.",
        "Everyone will need to sign in again with their credentials from that date. Access tokens, invites and password reset links will stop working.",
      ];
      if (missing.length) lines.unshift(`${plural(missing.length, "file")} cannot be recovered. The affected media IDs are ${missing.join(", ")}.`);
      if (!await openModal(ConfirmDialog, {
        title: `Restore Campfire to ${taken(s)}?`, lines, filenames: [name(s)], confirmWord: "RESTORE",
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
    closeStream();
    for (let i = 0; i < 120; i++) {
      await new Promise((resolve) => setTimeout(resolve, 1000));
      const status = await api.restoreStatus(job.id).catch(() => null);
      if (!status?.finished) continue;
      if (!status.success) {
        restoring = "";
        openStream();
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
            · Keep {plural(snapshots.keep, "complete snapshot")}
          {/if}
          <div class="muted">Folder <code>{snapshots.directory}</code></div>
        </div>
        <div class="actions">
          <input hidden type="file" accept=".zip,.db" bind:this={picker} onchange={importSnapshot} />
          <button class="btn" disabled={!!busy} onclick={() => picker.click()}>
            {busy === "import" ? "Importing and verifying…" : "Import snapshot…"}
          </button>
          <button class="btn primary" disabled={!!busy} onclick={create}>
            {busy === "create" ? "Saving…" : "Create snapshot"}
          </button>
        </div>
        <div class="muted">Import a Campfire ZIP or an older .db backup from a trusted source. You’ll confirm before replacing data.</div>
      </div>
      {#each snapshots.snapshots || [] as s (s.path)}
        {@const tooNew = s.version > snapshots.version}
        {@const checked = checks[s.path]}
        {@const missing = s.missing || checked}
        {@const blocked = tooNew || (!s.checking && !s.verified && !s.missing)}
        <div class="entry">
          <div class="snapshot">
            <div class="heading">
              <strong>{taken(s)}</strong>
              <span aria-live="polite" class="status" class:problem={blocked || missing?.length}>
                {#if tooNew}Requires a newer version of Campfire
                {:else if blocked}Can’t read this snapshot
                {:else if busy === s.path}Verifying records and files…
                {:else if missing?.length}{plural(missing.length, "file")} missing or damaged
                {:else if checked}Records and files verified
                {:else if s.checking}Checking records…
                {:else}Records checked{/if}
              </span>
            </div>
            <code class="filename">{name(s)}</code>
            <div class="muted">
              {(s.size / 1e6).toFixed(1)} MB of records
              {#if s.version} · Schema {s.version}
                {#if s.version < snapshots.version} · Upgrades to {snapshots.version} on restore{/if}
              {/if}
            </div>
          </div>
          <div class="actions">
            {#if !blocked && !missing?.length}
              <a class="btn quiet" href={api.exportSnapshot(name(s))} download>Export ZIP</a>
            {/if}
            <button class="btn quiet" disabled={blocked || !!busy} onclick={() => check(s)}>Verify files</button>
            <button class="btn" disabled={blocked || !!busy} onclick={() => check(s, true)}>Restore…</button>
            <button class="btn quiet" disabled={!!busy} onclick={() => remove(s)}>Delete</button>
          </div>
        </div>
      {:else}
        <p>No snapshots yet. Create one to save a copy of your records and files.</p>
      {/each}
    {/if}
  {/snippet}
</Section>

<style>
  .toolbar, .entry { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:12px; padding:14px 0; font-size:14px }
  .entry { border-top:1px solid var(--border) }
  .muted, .status { color:var(--muted); font-size:13px; margin-top:4px }
  .problem { color:var(--alert) }
  .snapshot { flex:1 1 370px; min-width:0 }
  .heading, .actions { display:flex; flex-wrap:wrap; align-items:baseline; gap:4px 12px }
  .actions { gap:4px }
  .status { margin:0 }
  code { font:12px var(--mono); overflow-wrap:anywhere; user-select:all }
  .filename { display:block; margin-top:5px }
</style>
