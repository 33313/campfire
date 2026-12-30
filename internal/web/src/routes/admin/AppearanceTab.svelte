<script>
  import { api } from "../../lib/api.js";
  import { draft } from "../../lib/draft.svelte.js";
  import { liveData } from "../../lib/live.svelte.js";
  import { openModal, failure } from "../../lib/ui.svelte.js";
  import { plural } from "../../lib/format.js";
  import { BUCKET_ICON_GROUPS, BUCKET_ICONS, BUCKET_COLOURS } from "../../lib/icons.js";
  import { app, setIconSets } from "../../lib/state.svelte.js";
  import { MARK_ICON } from "../../lib/tab.svelte.js";
  import { setThemes } from "../../lib/themes.svelte.js";
  import BucketIcon from "../../components/BucketIcon.svelte";
  import Section from "../../components/Section.svelte";
  import ThemeSettings from "../../components/ThemeSettings.svelte";
  import ConfirmDialog from "../../dialogs/ConfirmDialog.svelte";

  let { active } = $props();

  const looks = liveData({
    active: () => active,
    fetch: () => Promise.all([api.getInstance(), api.getThemes()]),
    apply: ([instance, themes]) => {
      app.appearance = instance.appearance;
      setIconSets(instance.iconSets);
      setThemes(themes);
    },
    changes: { fields: ["appearance", "title", "icon", "icon_set", "icon_set_hidden", "theme", "themes"] },
  });

  const GROUP_NAMES = { planning: "Planning", signals: "Signals", work: "Work", places: "Places" };
  const MODES = [
    ["palette", "Palette", "The 16 palette colours, minus any hidden below."],
    ["hex", "Palette and hex", "Also any #rrggbb, with a warning when it is hard to read."],
    ["off", "Off", "No colours offered. Buckets keep theirs."],
  ];
  const offered = $derived(Object.entries(BUCKET_ICON_GROUPS)
    .filter(([g]) => !app.appearance.hiddenGroups.includes(g))
    .reduce((n, [, set]) => n + Object.keys(set).length, 0));
  const flip = (list, key) => (list.includes(key) ? list.filter((k) => k !== key) : [...list, key]);
  async function setLooks(body) {
    try { app.appearance = await api.setAppearance(body); } catch (err) { failure(err); }
  }

  const tabTitle = draft(() => ["title", app.appearance.title]);
  async function saveTabTitle(e) {
    e.preventDefault();
    try {
      app.appearance = await api.setAppearance({ title: tabTitle.value });
      tabTitle.value = app.appearance.title;
    } catch (err) { failure(err); }
  }
  async function uploadTabIcon(e) {
    const input = e.currentTarget;
    if (!input.files[0]) return;
    try { app.appearance = await api.setTabIcon(input.files[0]); } catch (err) { failure(err); }
    input.value = "";
  }
  async function removeTabIcon() {
    try { app.appearance = await api.removeTabIcon(); } catch (err) { failure(err); }
  }

  let setName = $state("");
  let setPrefix = $state("");
  let setFiles = $state([]);
  let fileInput = $state(null);
  let skipped = $state([]);
  async function addSet(e) {
    e.preventDefault();
    try {
      const files = await Promise.all(setFiles.map(async (f) => ({ name: f.name, svg: await f.text() })));
      const res = await api.createIconSet({ name: setName, prefix: setPrefix, files });
      skipped = res.skipped;
      setName = setPrefix = "";
      setFiles = [];
      fileInput.value = "";
      await looks.refresh();
    } catch (err) { failure(err); }
  }
  async function hideSet(set) {
    try { await api.updateIconSet(set.id, { hidden: !set.hidden }); await looks.refresh(); } catch (err) { failure(err); }
  }
  async function deleteSet(set) {
    const ok = await openModal(ConfirmDialog, {
      title: `Delete ${set.name}`,
      lines: [`Buckets using its ${set.icons.length} icons show the default icon until a set with the prefix ${set.prefix} is added again.`],
      consequence: "Removed from every picker", action: "Delete",
    });
    if (ok) try { await api.deleteIconSet(set.id); await looks.refresh(); } catch (err) { failure(err); }
  }
</script>

{#if active}
  <Section title="Browser tab" sub={app.appearance.title || "Campfire"}>
    {#snippet children()}
      <p class="explain">The icon of every tab on this instance, and the title after the page's name.</p>
      <form class="icon-set-form" onsubmit={saveTabTitle}>
        <label class="field"><span class="field-label">Title</span>
          <input class="input" bind:value={tabTitle.value} placeholder="Campfire" /></label>
        <button class="btn primary small" disabled={tabTitle.value.trim() === app.appearance.title}>Save</button>
      </form>
      <div class="icon-set-form">
        <div class="field"><span class="field-label">Icon</span>
          <span class="tab-icon">
            <img src={app.appearance.icon || MARK_ICON} width="16" height="16" alt="" />
            <label class="btn small">
              <span>Upload</span>
              <input class="file-input" type="file" onchange={uploadTabIcon}
                     accept=".png,.ico,.svg,.gif,.webp,.jpg,.jpeg,image/png,image/x-icon,image/svg+xml,image/gif,image/webp,image/jpeg" />
            </label>
            {#if app.appearance.icon}
              <button class="btn quiet small" onclick={removeTabIcon}>Reset icon</button>
            {/if}
          </span></div>
      </div>
      <p class="explain" style="margin-top:6px">PNG, ICO, SVG, GIF, WebP or JPEG, at most 512KB.</p>
    {/snippet}
  </Section>
  <ThemeSettings scope="instance" />
  <Section title="Bucket icons" sub="{offered} of {Object.keys(BUCKET_ICONS).length} offered">
    {#snippet children()}
      <p class="explain">Hidden groups leave the pickers. Buckets keep their icons.</p>
      <table class="table" style="margin-top:8px">
        <tbody>
          {#each Object.entries(BUCKET_ICON_GROUPS) as [group, set] (group)}
            {@const on = !app.appearance.hiddenGroups.includes(group)}
            <tr>
              <td style="width:46px">
                <button class="toggle" class:on aria-label="Offer {GROUP_NAMES[group]}" aria-pressed={on}
                        onclick={() => setLooks({ hiddenGroups: flip(app.appearance.hiddenGroups, group) })}><i></i></button>
              </td>
              <td style="width:110px">{GROUP_NAMES[group]}</td>
              <td>
                <span style="display:flex;gap:8px;flex-wrap:wrap;opacity:{on ? 1 : 0.35}">
                  {#each Object.keys(set) as name (name)}<BucketIcon {name} size={14} />{/each}
                </span>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/snippet}
  </Section>
  <Section title="Icon sets" sub="{app.iconSets.length} custom sets">
    {#snippet children()}
      <p class="explain">
        SVG icons under a prefix, keyed <code>prefix.name</code> by file name.
        Only stroked shapes are kept; other files are skipped.
      </p>
      {#if app.iconSets.length}
        <table class="table" style="margin-top:8px">
          <tbody>
            {#each app.iconSets as set (set.id)}
              <tr>
                <td style="width:46px">
                  <button class="toggle" class:on={!set.hidden} aria-label="Offer {set.name}"
                          aria-pressed={!set.hidden} onclick={() => hideSet(set)}><i></i></button>
                </td>
                <td style="width:110px">{set.name}</td>
                <td style="width:110px"><span class="code-badge">{set.prefix}.*</span></td>
                <td>
                  <span style="display:flex;gap:8px;flex-wrap:wrap;opacity:{set.hidden ? 0.35 : 1}">
                    {#each set.icons as i (i.key)}<span title={i.key}><BucketIcon name={i.key} size={14} /></span>{/each}
                  </span>
                </td>
                <td style="width:80px"><button class="btn quiet small" onclick={() => deleteSet(set)}>Delete</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
      <form class="icon-set-form" onsubmit={addSet}>
        <label class="field"><span class="field-label">Name</span>
          <input class="input" bind:value={setName} placeholder="Ops" /></label>
        <label class="field"><span class="field-label">Prefix</span>
          <input class="input" bind:value={setPrefix} placeholder="ops" spellcheck="false" /></label>
        <div class="field"><span class="field-label">SVG files, at most 100</span>
          <label class="btn small">
            <span>{setFiles.length ? plural(setFiles.length, "file") : "Choose files"}</span>
            <input class="file-input" type="file" multiple accept=".svg,image/svg+xml" bind:this={fileInput}
                   onchange={(e) => (setFiles = [...e.currentTarget.files])} />
          </label></div>
        <button class="btn primary small" disabled={!setName.trim() || !setPrefix.trim() || !setFiles.length}>Add set</button>
      </form>
      {#if skipped.length}
        <p class="explain" style="margin-top:8px">Skipped {skipped.length}:</p>
        <ul class="explain icon-set-skipped">
          {#each skipped as s (s.file)}<li><code>{s.file}</code>: {s.reason}</li>{/each}
        </ul>
      {/if}
    {/snippet}
  </Section>
  <Section title="Bucket colours" sub={MODES.find(([m]) => m === app.appearance.colourMode)?.[1]}>
    {#snippet children()}
      <div style="display:flex;gap:6px;flex-wrap:wrap">
        {#each MODES as [mode, label] (mode)}
          <button class="chip" class:on={app.appearance.colourMode === mode}
                  onclick={() => setLooks({ colourMode: mode })}>{label}</button>
        {/each}
      </div>
      <p class="explain" style="margin-top:6px">{MODES.find(([m]) => m === app.appearance.colourMode)?.[2]}</p>
      {#if app.appearance.colourMode !== "off"}
        <div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:14px">
          {#each Object.entries(BUCKET_COLOURS) as [name, value] (name)}
            {@const on = !app.appearance.hiddenColours.includes(name)}
            <button class="swatch" aria-pressed={on} title="{on ? '' : 'Hidden: '}{name}"
                    aria-label="Offer {name}" style="background:{value};border-color:{value};opacity:{on ? 1 : 0.25}"
                    onclick={() => setLooks({ hiddenColours: flip(app.appearance.hiddenColours, name) })}></button>
          {/each}
        </div>
        <p class="explain" style="margin-top:6px">Click to hide or show a colour.</p>
      {/if}
    {/snippet}
  </Section>
{/if}
