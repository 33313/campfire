<script>
  import { api } from "../lib/api.js";
  import { liveData } from "../lib/live.svelte.js";
  import { failure } from "../lib/ui.svelte.js";
  import { when } from "../lib/format.js";
  import SettingsRail from "../components/SettingsRail.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import InstanceTab from "./admin/InstanceTab.svelte";
  import PeopleTab from "./admin/PeopleTab.svelte";
  import AppearanceTab from "./admin/AppearanceTab.svelte";
  import BackupTab from "./admin/BackupTab.svelte";
  import IntegrationsTab from "./admin/IntegrationsTab.svelte";

  const SECTIONS = [
    { id: "instance", label: "Instance" },
    { id: "people", label: "People" },
    { id: "appearance", label: "Appearance" },
    { id: "backup", label: "Backup and restore" },
    { id: "integrations", label: "Integrations" },
  ];
  const MOVED = { users: "people", teams: "people", updates: "instance", preferences: "instance" };

  const query = new URLSearchParams(location.search);
  let tab = $state(MOVED[query.get("tab")] || query.get("tab") || "instance");
  if (query.size) history.replaceState(history.state, "", location.pathname);

  let restoring = $state("");
  let updates = $state(null);
  let uploadErrors = $state([]);

  const releases = liveData({
    paused: () => !!restoring,
    fetch: api.getUpdates,
    apply: (v) => { updates = v; },
    changes: { fields: ["automatic_updates", "updates"] },
  });
  const uploads = liveData({
    paused: () => !!restoring,
    fetch: api.uploadErrors,
    apply: (v) => { uploadErrors = v; },
    changes: { fields: ["uploads"] },
  });

  async function dismiss(issue) {
    try { await api.dismissUploadError(issue.id); await uploads.refresh(); } catch (err) { failure(err); }
  }

  function pick(id) {
    if (!restoring) tab = id;
  }
</script>

<ScreenHeader title="Administration" sub={location.host} badge="Instance administrator" />
{#if uploadErrors?.length}
  <div style="max-height:160px;overflow:auto">
    {#each uploadErrors as issue}
      <div class="banner">
        <span class="grow">Upload error U-{issue.id} · {issue.user} · {when(issue.at, true)} · {issue.message}</span>
        <button class="btn small" onclick={() => dismiss(issue)}>Dismiss</button>
      </div>
    {/each}
  </div>
{/if}
{#if updates?.newer}
  <div class="banner">
    <span class="grow">Campfire {updates.latest.version} is out. This instance runs {updates.current}.</span>
    <a class="btn small" href={updates.latest.url} target="_blank" rel="noopener">Release notes</a>
  </div>
{/if}

<div class="body">
  <SettingsRail sections={SECTIONS} active={tab} onpick={pick} manage>
    {#snippet children()}
      <InstanceTab active={tab === "instance"} ready={releases.settled} bind:updates onpick={pick} />
      <PeopleTab active={tab === "people"} />
      <AppearanceTab active={tab === "appearance"} />
      <BackupTab active={tab === "backup"} bind:restoring />
      <IntegrationsTab active={tab === "integrations"} />
    {/snippet}
  </SettingsRail>
</div>
