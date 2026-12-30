<script>
  import { api } from "../../lib/api.js";
  import { liveData } from "../../lib/live.svelte.js";
  import { failure, toast } from "../../lib/ui.svelte.js";
  import { confirmed } from "../../lib/confirm.js";
  import { when, ago, plural } from "../../lib/format.js";
  import Section from "../../components/Section.svelte";

  let { active, ready, updates = $bindable(), onpick } = $props();

  let status = $state(null);
  let data = $state(null);

  const counts = liveData({
    active: () => active,
    fetch: api.getInstanceStatus,
    apply: (v) => { status = v; },
    changes: {
      kinds: /^(user|team)\.created$/,
      fields: ["agent_token_issued", "agent_token_revoked", "forge", "snapshots"],
    },
  });
  const place = liveData({
    active: () => active,
    fetch: api.getData,
    apply: (v) => { data = v; },
  });

  const micros = (t) => Date.parse(t) * 1000;

  let rows = $derived(status ? [
    { label: "Snapshots", on: status.snapshotsEnabled, tab: "backup",
      note: !status.snapshotsEnabled ? "off" : `every ${status.snapshotInterval}`
        + (status.lastSnapshot ? ` · last ${ago(micros(status.lastSnapshot))}` : "") },
    { label: "Point-in-time recovery", on: status.replica, tab: "backup",
      note: status.replica ? "on" : "off" },
    { label: "Access tokens", on: status.agentTokens > 0, tab: "integrations",
      note: `${status.agentTokens} active` },
    { label: "Pull requests", on: status.forges > 0, tab: "integrations",
      note: status.forges ? plural(status.forges, "forge") : "no forge" },
    { label: "Accounts", on: true, tab: "people",
      note: `${status.accounts} · ${plural(status.teams, "team")}` },
  ] : []);

  let updating = $state(false);
  async function installUpdate() {
    const current = updates.current;
    const version = updates.latest.version;
    const ok = await confirmed({
      title: `Update Campfire to ${version}?`,
      lines: ["Downloads and verifies the release, then restarts Campfire. Everyone is disconnected during the restart."],
      consequence: "Restarts Campfire", action: "Update",
    });
    if (!ok) return;
    updating = true;
    try {
      await api.installUpdate();
      for (let i = 0; i < 120; i++) {
        await new Promise((r) => setTimeout(r, 1000));
        const now = await api.getUpdates().catch(() => null);
        if (now?.current && now.current !== current) {
          location.reload();
          return;
        }
      }
      failure("The new version did not start. Check the server log.");
    } catch (err) { failure(err); }
    finally { updating = false; }
  }

  let checking = $state(false);
  async function checkNow() {
    checking = true;
    try {
      updates = await api.checkUpdates();
      if (!updates.error) toast(updates.newer ? `Campfire ${updates.latest.version} is out` : "Campfire is up to date");
    } catch (err) { failure(err); }
    finally { checking = false; }
  }

  async function setAutomatic(on) {
    try { updates = await api.setAutomaticUpdates(on); } catch (err) { failure(err); }
  }

  let moveTo = $state("");
  let moving = $state(false);
  async function moveData(e) {
    e.preventDefault();
    const to = moveTo.trim();
    const ok = await confirmed({
      title: `Move the data to ${to}?`,
      lines: [`Moves the database${data.movesSnapshots ? " and its snapshots" : ""}, then restarts Campfire. Everyone is disconnected during the restart.`,
        `The old files in ${data.directory} are kept. Delete them once everything works.`],
      consequence: "Restarts Campfire", action: "Move",
    });
    if (!ok) return;
    const was = data.directory;
    try { await api.moveData(to); } catch (err) { failure(err); return; }
    moving = true;
    for (let i = 0; i < 120; i++) {
      await new Promise((r) => setTimeout(r, 1000));
      const now = await api.getData().catch(() => null);
      if (!now) continue;
      moving = false;
      await Promise.all([place.refresh(), counts.refresh()]);
      if (now.directory === was) failure("The data was not moved. See the server log.");
      else { moveTo = ""; toast(`Data moved to ${now.directory}`); }
      return;
    }
    moving = false;
    failure("The server has not come back. Check its log.");
  }
</script>

{#if active && ready && counts.settled && place.settled}
  <div class="split">
    <div>
      <Section title="Version" sub={updates?.check ? "checking every 3 hours" : "not checking"}>
        {#snippet children()}
          <dl class="facts">
              <dt class="field-label">Current</dt><dd>{updates?.current || "unknown"}</dd>
            {#if updates?.latest}
              <dt class="field-label">Latest</dt>
              <dd>{updates.latest.version}{updates.newer ? "" : " · up to date"}</dd>
              <dt class="field-label">Last checked</dt>
              <dd>{when(micros(updates.latest.checked), true)}</dd>
            {/if}
              <dt class="field-label">Automatic updates</dt>
              <dd>
                <button class="toggle" class:on={updates?.automatic} aria-label="Automatic updates"
                        aria-pressed={!!updates?.automatic} disabled={!updates?.automatic && (!updates?.check || !!updates.unavailable)}
                        onclick={() => setAutomatic(!updates.automatic)}><i></i></button>
              </dd>
          </dl>
          {#if !updates?.check}
            <p class="explain">
              Set <code>updates.check</code> to true and restart to check every 3 hours.
            </p>
          {/if}
          {#if updates?.error}
            <p class="explain">Check failed: {updates.error}.</p>
          {:else if updates?.check && !updates.latest}
            <p class="explain">Checking GitHub…</p>
          {/if}
          <div style="display:flex;flex-wrap:wrap;gap:6px;margin-top:10px">
            <button class="btn small" disabled={checking} onclick={checkNow}>
              {checking ? "Checking…" : "Check now"}
            </button>
            {#if updates?.newer}
              <a class="btn small" href={updates.latest.url}
                 target="_blank" rel="noopener">Release notes for {updates.latest.version}</a>
              {#if !updates.unavailable && !updates.error}
                <button class="btn primary small" disabled={updating} onclick={installUpdate}>
                  {updating ? "Updating…" : "Update now"}
                </button>
              {/if}
            {/if}
          </div>
          {#if updates?.unavailable}
            <p class="explain">{updates.unavailable}.</p>
          {/if}
        {/snippet}
      </Section>

      <Section title="Data directory">
        {#snippet children()}
          {#if !data}
            <p class="explain">The data directory is unavailable.</p>
          {:else}
            <dl class="facts">
              <dt class="field-label">Directory</dt><dd>{data.directory}</dd>
              {#if !data.movesSnapshots}
                <dt class="field-label">Snapshots</dt><dd>{data.snapshots}</dd>
              {/if}
              <dt class="field-label">Configuration</dt><dd>{data.config}</dd>
            </dl>
            {#if data.fixed}
              <p class="explain">
                In the container image the data is in the volume mounted at <code>/data</code>.
                To move it, mount a different volume.
              </p>
            {:else}
              <form style="display:flex;gap:8px;align-items:center" onsubmit={moveData}>
                <input class="input" style="flex:1" aria-label="New data directory" placeholder="/path/to/directory"
                       disabled={moving} bind:value={moveTo} />
                <button class="btn primary small" disabled={moving || !moveTo.trim()}>
                  {moving ? "Moving…" : "Move"}
                </button>
              </form>
              <p class="explain" style="margin-top:8px">
                Moves the database{data.movesSnapshots ? " and its snapshots" : ""} and restarts the
                server. A full path on a local disk: network shares and synced folders (Dropbox,
                iCloud Drive, OneDrive) corrupt the database.
              </p>
            {/if}
          {/if}
        {/snippet}
      </Section>
    </div>

    <Section title="Status">
      {#snippet children()}
        {#each rows as s (s.label)}
          <button class="status-row" onclick={() => onpick(s.tab)}>
            <span class="pip" class:final={s.on}></span>
            <span style="flex:1">{s.label}</span>
            <span class="ident">{s.note}</span>
          </button>
        {:else}
          <p class="explain">The status is unavailable.</p>
        {/each}
      {/snippet}
    </Section>
  </div>
{/if}
