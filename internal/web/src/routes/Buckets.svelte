<script>

  import { untrack } from "svelte";

  import { pref, setPref } from "../lib/prefs.js";
  import { api } from "../lib/api.js";
  import { conjoin, quote } from "../lib/csql.js";
  import { latest } from "../lib/latest.js";
  import { createPager } from "../lib/pages.js";
  import { app } from "../lib/state.svelte.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { openModal, failure } from "../lib/ui.svelte.js";
  import { createItem } from "../lib/create.js";
  import { FIND, ownerFilterOptions } from "../lib/options.js";
  import { whenDay } from "../lib/format.js";
  import { NAV } from "../lib/icons.js";

  import Icon from "../components/Icon.svelte";
  import Avatar from "../components/Avatar.svelte";
  import BucketIcon from "../components/BucketIcon.svelte";
  import StateBadge from "../components/StateBadge.svelte";
  import SearchBox from "../components/SearchBox.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";
  import LoadOlder from "../components/LoadOlder.svelte";
  import CardMenu from "../components/CardMenu.svelte";
  import PickDialog from "../dialogs/PickDialog.svelte";

  let team = $derived(app.team);
  let page = $state(null);
  let error = $state(null);
  let scope = $state(pref("bucketScope", "participation"));
  let all = $state(pref("bucketsAll", false));

  let stateName = $state("");
  let ownerId = $state(0);
  let text = $state("");
  let teamId = $derived(app.team?.id || 0);
  let index = $derived({ teamId, scope, all });
  let query = $derived({ ...index, text, csql: conjoin("",
    stateName && `state = ${quote(stateName)}`,
    ownerId && `assignee = ${ownerId === -1 ? "none" : `#${ownerId}`}`).query });
  let stale = $state(false);
  let paged = $state(false);
  let menu = $state(null);
  const askMenu = latest();

  async function openMenu(item, e) {
    e.preventDefault();
    const { clientX: x, clientY: y } = e;
    menu = null;
    const res = await askMenu(() => api.listWorkStates(item.teamId));
    if (res.superseded) return;
    if (res.error) { failure(res.error); return; }
    menu = { item, states: res.value, x, y };
  }

  let SCOPES = $derived([
    { id: "participation", label: "Taking part" },
    { id: "owned", label: team ? `Owned by ${team.name}` : "Owned" },
    { id: "instance", label: "Whole instance" },
  ]);

  const ask = latest();
  let answered = null;
  const pager = createPager(() => load());
  const load = () => pager.during(async () => {
    const asked = query;
    const res = await ask((signal) => api.listBuckets(asked, "", signal));
    if (res.superseded) return;
    if (res.error) {
      if (answered === asked) failure(res.error); else error = res.error;
      return;
    }
    answered = asked;
    page = res.value;
    paged = false;
    stale = false;
    error = null;
  });

  async function loadMore() {
    try {
      const next = await pager.next(() => page.cursor && api.listBuckets(query, page.cursor));
      if (!next) return;
      page = { buckets: page.buckets.concat(next.buckets), cursor: next.cursor };
      paged = true;
    } catch (err) { failure(err); }
  }

  $effect(() => { if (query) untrack(load); });
  $effect(() => onNotify(() => (paged ? (stale = true) : load()), changesBuckets));

  function changesBuckets(n) {
    if (/^(team|work_state)\.(updated|deleted)$/.test(n.kind)) return true;
    if (n.kind === "item.deleted" || n.field === "bucket") return true;
    if (!n.bucket) return false;
    if (n.bucket === n.identifier) return /^item\.(created|updated|state_changed)$/.test(n.kind);
    if (n.kind === "item.created" || n.field === "team") return true;
    return n.kind === "item.state_changed"
      && (answered !== query || buckets.some((b) => b.identifier === n.bucket));
  }

  function setScope(id) {
    scope = id;
    setPref("bucketScope", id);
  }

  function setAll(on) {
    all = on;
    setPref("bucketsAll", on);
  }

  let buckets = $derived(page?.buckets || []);

  let more = $derived(!!page?.cursor);
  let description = $derived(scope === "participation"
    ? `${buckets.length}${more ? "+" : ""} that ${team ? team.name : "this team"} takes part in`
    : scope === "owned"
      ? `${buckets.length}${more ? "+" : ""} owned by ${team ? team.name : "this team"}`
      : `${buckets.length}${more ? "+" : ""} in the instance`);

  let ownerLabel = $derived(ownerId === -1 ? "Unowned"
    : ownerId ? app.users.find((u) => u.id === ownerId)?.username || `user ${ownerId}`
    : "Owner");

  async function pickState() {
    if (stateName) { stateName = ""; return; }
    try {
      const states = await api.listBucketStates(index);
      const picked = await openModal(PickDialog, {
        title: "State",
        options: states.map((s) => ({ value: s.name, label: s.name, icon: { pip: s.role } })),
      });
      if (picked) stateName = picked;
    } catch (err) { failure(err); }
  }

  async function pickOwner() {
    if (ownerId) { ownerId = 0; return; }
    const picked = await openModal(PickDialog,
      { title: "Owner", options: ownerFilterOptions(), find: FIND.Assignee });
    if (picked) ownerId = picked;
  }

  async function create() {
    const states = await api.listWorkStates(team.id);
    await createItem({ team, states, kind: "bucket", reload: load });
  }
</script>

{#if error}
  <ErrorPanel {error} retry={load} />
{:else if page}
  <ScreenHeader title="Buckets" sub={description}>
    {#snippet right()}
      <SearchBox value={text} onsearch={(t) => (text = t)} />
      {#if team}
        <button class="btn primary" onclick={create}>
          <Icon body={NAV.plus} size={13} /><span>Create</span>
        </button>
      {/if}
    {/snippet}
  </ScreenHeader>

  <div class="filter-bar">
    <span class="eyebrow">Scope</span>
    {#each SCOPES as s}
      <button class="chip" class:on={scope === s.id} onclick={() => setScope(s.id)}>{s.label}</button>
    {/each}
    <div class="right">
      <span style="font-size:12px;color:var(--muted)"
            title="Rejected, or done for more than three days">Show finished</span>
      <button class="toggle" class:on={all} aria-label="Show finished"
              onclick={() => setAll(!all)}><i></i></button>
      <span class="rule-v"></span>
      <button class="chip" class:on={!!stateName} onclick={pickState}>
        <span>{stateName || "State"}</span>
        <Icon body={stateName ? NAV.close : NAV.chevron} size={10} />
      </button>
      <button class="chip" class:on={!!ownerId} onclick={pickOwner}>
        <span>{ownerLabel}</span>
        <Icon body={ownerId ? NAV.close : NAV.chevron} size={10} />
      </button>
    </div>
  </div>

  <div class="body">
    {#if stale}
      <LoadOlder label="New activity — refresh" onclick={load} />
    {/if}
    {#if buckets.length}
      <div class="bucket-grid">
        {#each buckets as b (b.id)}
          {@const percent = b.progress.total
            ? Math.round((b.progress.done / b.progress.total) * 100) : 0}
          {@const started = b.progress.total
            ? Math.round((b.progress.accepted / b.progress.total) * 100) : 0}
          <a class="bucket-card" href="/{b.identifier}" oncontextmenu={(e) => openMenu(b, e)}>
            <div style="display:flex;align-items:center;gap:8px">
              <BucketIcon name={b.icon} size={13} color={b.color} />
              <span class="ident">{b.identifier}</span>
              <span class="column-count" style="margin-left:auto">{b.teamShortCode}</span>
            </div>
            <div class="title">{b.title}</div>
            <div style="display:flex;align-items:baseline;gap:6px">
              <span class="big">{b.progress.done}</span>
              <span class="of">/ {b.progress.total}</span>
              <span class="ident" style="margin-left:auto">{percent}%</span>
            </div>
            <div class="progress">
              <i style="width:{percent}%"></i>
              <i class="accepted" style="width:{started}%"></i>
            </div>
            <div style="display:flex;align-items:center;gap:8px">
              <StateBadge name={b.stateName} role={b.stateRole} />
              <span class="ident">{b.plannedEnd ? whenDay(b.plannedEnd) : "no date"}</span>
              <span style="margin-left:auto"><Avatar name={b.assigneeName} /></span>
            </div>
          </a>
        {/each}
      </div>
    {:else}
      <div class="empty-note">No buckets match.</div>
    {/if}
    {#if more}
      <LoadOlder label="Load more" onclick={loadMore} />
    {/if}
  </div>

  {#if menu}
    <CardMenu ids={[menu.item.id]} item={menu.item} states={menu.states} x={menu.x} y={menu.y}
              onclose={() => (menu = null)} onapplied={load} />
  {/if}
{/if}
