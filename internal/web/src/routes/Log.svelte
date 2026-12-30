<script>

  import { untrack } from "svelte";

  import { api } from "../lib/api.js";
  import { app } from "../lib/state.svelte.js";
  import { latest } from "../lib/latest.js";
  import { createPager } from "../lib/pages.js";
  import { everyRow, saveFile } from "../lib/log-export.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { openModal, failure, toast } from "../lib/ui.svelte.js";
  import { copy } from "../lib/clipboard.js";
  import { FIND, everyUserOption } from "../lib/options.js";
  import { fieldName, eventChange, actorName } from "../lib/events.svelte.js";
  import { ensure } from "../lib/catalog.svelte.js";
  import { plural, stamp } from "../lib/format.js";
  import { NAV } from "../lib/icons.js";

  import Icon from "../components/Icon.svelte";
  import Avatar from "../components/Avatar.svelte";
  import LiveIndicator from "../components/LiveIndicator.svelte";
  import LoadOlder from "../components/LoadOlder.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";
  import PickDialog from "../dialogs/PickDialog.svelte";
  import FormDialog from "../dialogs/FormDialog.svelte";

  const FIELDS = ["state", "assignee", "priority", "bucket", "label",
    "title", "description", "plannedEnd", "member", "name"];

  let team = $derived(app.team);
  let scope = $state("team");
  let agentOnly = $state(false);
  let actorId = $state(0);
  let fieldFilter = $state("");
  let itemFilter = $state(null);
  let events = $state([]);
  let cursor = $state(0);
  let error = $state(null);
  let stale = $state(false);
  let paged = $state(false);

  const LIMIT = 60;
  const EXPORT_LIMIT = 200;
  const MOST_COPIED = 5000;

  let teamId = $derived((scope === "team" && app.team?.id) || 0);
  let filters = $derived({
    ...(teamId && { team: teamId }),
    ...(agentOnly && { agent: 1 }),
    ...(actorId && { actor: actorId }),
    ...(fieldFilter && { field: fieldFilter }),
    ...(itemFilter && { item: itemFilter.id }),
  });

  const ask = latest();
  let answered = null;
  const pager = createPager(() => load());
  const load = () => pager.during(async () => {
    const asked = filters;
    const res = await ask((signal) => api.getLog({ ...asked, limit: LIMIT, before: 0 }, signal));
    if (res.superseded) return;
    if (res.error) {
      if (answered === asked) failure(res.error); else error = res.error;
      return;
    }
    answered = asked;
    events = res.value.events;
    cursor = res.value.cursor || 0;
    paged = false;
    stale = false;
    error = null;
  });

  async function loadOlder() {
    try {
      const page = await pager.next(() => cursor && api.getLog({ ...filters, limit: LIMIT, before: cursor }));
      if (!page) return;
      events = events.concat(page.events);
      cursor = page.cursor || 0;
      paged = true;
    } catch (err) { failure(err); }
  }

  $effect(() => { if (filters) untrack(load); });
  ensure("bucket");
  $effect(() => onNotify(() => (paged ? (stale = true) : load()), (n) => !!n.seq
    && (!teamId || n.teamId === teamId)
    && (!fieldFilter || n.field === fieldFilter)
    && (!itemFilter || n.identifier === itemFilter.identifier)));

  async function pickActor() {
    if (actorId) { actorId = 0; return; }
    const picked = await openModal(PickDialog,
      { title: "Actor", options: everyUserOption(), find: FIND.Assignee });
    if (picked) actorId = picked;
  }

  async function pickField() {
    if (fieldFilter) { fieldFilter = ""; return; }
    const picked = await openModal(PickDialog, {
      title: "Field", options: FIELDS.map((f) => ({ value: f, label: f })),
    });
    if (picked) fieldFilter = picked;
  }

  async function pickItem() {
    if (itemFilter) { itemFilter = null; return; }
    const found = await openModal(FormDialog, {
      title: "Item", action: "Filter",
      fields: [{ name: "identifier", label: "Item", placeholder: "SOL-42" }],
      submit: async ({ identifier }) => {
        if (!identifier.trim()) throw new Error("Enter an identifier, such as SOL-42.");
        return api.lookupItem(identifier.trim());
      },
    });
    if (found) itemFilter = { id: found.id, identifier: found.identifier };
  }

  let exporting = $state(false);
  let exported = $state(0);
  const leaving = new AbortController();
  $effect(() => () => leaving.abort());

  async function exportRows() {
    const asked = filters;
    exporting = true;
    exported = 0;
    try {
      const rows = await everyRow(
        (before) => api.getLog({ ...asked, limit: EXPORT_LIMIT, before }, leaving.signal),
        (count) => { exported = count; });
      const count = plural(rows.length, "row");
      if (rows.length <= MOST_COPIED) await copy(rows.join("\n"), `${count} copied`);
      else {
        saveFile("campfire-log.tsv", rows);
        toast(`${count} saved as campfire-log.tsv`);
      }
    } catch (err) {
      if (!leaving.signal.aborted) failure(`The export stopped, so nothing was copied or saved: ${err.message}`);
    } finally { exporting = false; }
  }

</script>

{#if error}
  <ErrorPanel {error} retry={load} />
{:else}
  <ScreenHeader title="Log" sub="newest first">
    {#snippet right()}
      <button class="btn small" disabled={exporting} onclick={exportRows}
              title="Copies every row that matches the filters, or saves a file when there are more than {MOST_COPIED.toLocaleString()}">
        <Icon body={NAV.export} size={13} />
        <span>{exporting ? `Exporting… ${exported.toLocaleString()}` : "Export"}</span>
      </button>
    {/snippet}
  </ScreenHeader>

  <div class="filter-bar">
    <span class="eyebrow">Scope</span>
    {#if team}
      <button class="chip" class:on={scope === "team"}
              onclick={() => (scope = "team")}>Current team</button>
    {/if}
    {#if app.user.isAdmin}
      <button class="chip" class:on={scope === "instance"}
              onclick={() => (scope = "instance")}>All teams</button>
    {/if}
    <span class="rule-v"></span>
    <button class="chip" class:on={!!actorId} onclick={pickActor}>
      <span>{actorId ? app.users.find((u) => u.id === actorId)?.username || `user ${actorId}` : "Actor"}</span>
      <Icon body={actorId ? NAV.close : NAV.chevron} size={10} />
    </button>
    <button class="chip" class:on={!!fieldFilter} onclick={pickField}>
      <span>{fieldFilter || "Field"}</span>
      <Icon body={fieldFilter ? NAV.close : NAV.chevron} size={10} />
    </button>
    <button class="chip" class:on={!!itemFilter} onclick={pickItem}>
      <span>{itemFilter ? itemFilter.identifier : "Item"}</span>
      <Icon body={itemFilter ? NAV.close : NAV.chevron} size={10} />
    </button>
    <button class="chip" class:on={agentOnly} onclick={() => (agentOnly = !agentOnly)}>
      <Icon body={NAV.agent} size={11} /><span>Agent</span>
    </button>
    <div class="right"><LiveIndicator /></div>
  </div>

  <div class="body">
    {#if stale}
      <LoadOlder label="New activity — refresh" onclick={load} />
    {/if}
    <table class="table">
      <thead>
        <tr>
          <th style="width:110px">When</th>
          <th style="width:160px">Actor</th>
          <th style="width:90px">Item</th>
          <th style="width:110px">Field</th>
          <th>Change</th>
        </tr>
      </thead>
      <tbody>
        {#each events as e (e.seq)}
          <tr>
            <td class="num">{stamp(e.at)}</td>
            <td>
              <span style="display:flex;align-items:center;gap:6px">
                <Avatar name={e.actorName} />
                {#if e.actorName}
                  <a href="/users/{encodeURIComponent(e.actorName)}" style="font-size:12.5px">{e.actorName}</a>
                {:else}
                  <span style="font-size:12.5px">{actorName(e)}</span>
                {/if}
                {#if e.agentName}
                  <span title="agent: {e.agentName}" style="color:var(--accent);display:flex">
                    <Icon body={NAV.agent} size={11} />
                  </span>
                {/if}
              </span>
            </td>
            <td>
              {#if e.itemIdentifier}
                <a class="ident" href="/{e.itemIdentifier}">{e.itemIdentifier}</a>
              {:else}
                <span class="dash">—</span>
              {/if}
            </td>
            <td class="field-label">{fieldName(e)}</td>
            <td style="font-size:12.5px">{eventChange(e)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if cursor}
      <LoadOlder label="Load older" onclick={loadOlder} />
    {:else}
      <div style="padding:14px 20px"><span class="explain">End of the log.</span></div>
    {/if}
  </div>
{/if}
