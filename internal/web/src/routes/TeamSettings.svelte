<script>

  import { tick } from "svelte";

  import { api } from "../lib/api.js";
  import { rememberFocus } from "../lib/focus.js";
  import { REORDER_KEYS, onReorderKey, positionOf } from "../lib/reorder.js";
  import { app, reloadContext } from "../lib/state.svelte.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { announce, openModal, failure } from "../lib/ui.svelte.js";
  import { confirmed } from "../lib/confirm.js";
  import { FIND, userOptions } from "../lib/options.js";
  import { gapAt } from "../lib/drag.svelte.js";
  import { NAV } from "../lib/icons.js";

  import Icon from "../components/Icon.svelte";
  import Avatar from "../components/Avatar.svelte";
  import StatePip from "../components/StatePip.svelte";
  import RoleBadge from "../components/RoleBadge.svelte";
  import Section from "../components/Section.svelte";
  import SettingsRail from "../components/SettingsRail.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";
  import PickDialog from "../dialogs/PickDialog.svelte";
  import FormDialog from "../dialogs/FormDialog.svelte";

  const SECTIONS = [
    { id: "states", label: "Work states" },
    { id: "members", label: "Members" },
    { id: "identity", label: "Identity" },
    { id: "archive", label: "Archive" },
  ];
  const ROLES = ["", "default", "accepted", "final", "rejected"];

  let { teamId } = $props();

  let team = $state(null);
  let states = $state([]);
  let members = $state([]);
  let error = $state(null);
  let tab = $state("states");
  let teamName = $state("");
  let loadedName = "";
  let dragged = null;
  let gap = $state(null);
  let stateRows = $state(null);

  async function load() {
    try {
      [team, states, members] = await Promise.all([
        api.getTeam(teamId), api.listWorkStates(teamId), api.listMembers(teamId),
      ]);
      if (teamName === loadedName) teamName = team.name;
      loadedName = team.name;
      error = null;
    } catch (err) {
      error = err;
    }
  }

  load();
  $effect(() => onNotify(load, (n) => !n.teamId || n.teamId === teamId));

  const guard = async (fn) => {
    try { await fn(); await load(); } catch (err) { failure(err); }
  };

  let mine = $derived(members.find((m) => m.userId === app.user.id));
  let acting = $derived(app.user.isAdmin || mine?.role === "admin");
  let board = $derived(states.filter((s) => s.role !== "default" && s.role !== "rejected"));
  let defaultName = $derived(states.find((s) => s.role === "default")?.name || "—");
  let rejectedName = $derived(states.find((s) => s.role === "rejected")?.name || "—");

  function appearsIn(s) {
    if (s.role === "default") return "Backlog view";
    if (s.role === "rejected") return "Hidden; find by filter or link";
    return `Board column ${board.indexOf(s) + 1}`;
  }

  function aim(e) {
    if (!dragged) return;
    e.preventDefault();
    const { after, edge } = gapAt(stateRows.querySelectorAll("tr[data-id]"), [dragged.id], e.clientY);
    if (edge === null) return;
    const rest = states.filter((s) => s.id !== dragged.id);
    gap = { position: rest.findIndex((s) => s.id === after) + 2,
            top: edge - stateRows.getBoundingClientRect().top - 1 };
  }

  function drop(e) {
    if (!dragged) return;
    e.preventDefault();
    aim(e);
    const state = dragged;
    const position = gap?.position;
    letGo();
    if (position && states[position - 1].id !== state.id) placeState(state, position);
  }

  const placeState = ({ id, role }, position) => guard(() => api.updateWorkState(id, { role, position }));

  function letGo() {
    dragged = null;
    gap = null;
  }

  const reorder = onReorderKey(async (state, by) => {
    const ids = () => states.map((s) => s.id);
    const position = ids().indexOf(state.id) + 1 + by;
    if (states[position - 1]) {
      const refocus = rememberFocus();
      await placeState(state, position);
      await tick();
      refocus();
    }
    announce(positionOf(state.name, ids(), [state.id], states.length));
  });

  async function editState(existing) {
    const done = await openModal(FormDialog, {
      title: existing ? `Edit ${existing.name}` : "Add a work state",
      fields: [
        { name: "name", label: "Name", value: existing?.name || "" },
        { name: "role", label: "Role", type: "select", value: existing?.role || "",
          options: ROLES.map((r) => ({ value: r, label: r || "intermediate" })) },
      ],
      explain: "Each role belongs to exactly one state. Assigning it here takes it from the state that has it now.",
      submit: ({ name, role }) => existing
        ? api.updateWorkState(existing.id, { name, role, position: 0 })
        : api.createWorkState(teamId, name, role),
    });
    if (done) load();
  }

  async function addMember() {
    const others = userOptions().filter((o) => !members.some((m) => m.userId === o.value));
    const picked = await openModal(PickDialog, { title: "Add a member", options: others, find: FIND.Assignee });
    if (!picked) return;
    const name = others.find((o) => o.value === picked).label;
    const ok = await confirmed({
      title: `Add ${name} to ${team.name}?`,
      lines: [`${name} can then create and edit this team's tickets, buckets and views.`],
      reversible: true, action: "Add",
    });
    if (ok) guard(() => api.setMember(teamId, picked, "member"));
  }

  async function setRole(m, select) {
    const role = select.value;
    const manage = "the team's members, name, picture, description and work states";
    const ok = await confirmed(role === "admin" ? {
      title: `Make ${m.username} an administrator of ${team.name}?`,
      lines: [`${m.username} can then change ${manage}.`],
      reversible: true, action: "Make administrator",
    } : {
      title: `Make ${m.username} a member of ${team.name}?`,
      lines: [`${m.username} can no longer change ${manage}, but can still create and edit its tickets, buckets and views.`,
        ...unlessInstanceAdmin(m)],
      reversible: true, action: "Make member",
    });
    if (ok) await guard(() => api.setMember(teamId, m.userId, role));
    select.value = members.find((x) => x.userId === m.userId)?.role;
  }

  async function removeMember(m) {
    const ok = await confirmed({
      title: `Remove ${m.username} from ${team.name}?`,
      lines: [`${m.username} can no longer create or edit this team's tickets, buckets and views. Tickets assigned to them stay assigned.`,
        ...unlessInstanceAdmin(m)],
      reversible: true, action: "Remove",
    });
    if (ok) guard(() => api.removeMember(teamId, m.userId));
  }

  const unlessInstanceAdmin = (m) => (app.users.find((u) => u.id === m.userId)?.isAdmin
    ? ["As an instance administrator, they can still do all of this."] : []);

  async function deleteState(s) {
    const ok = await confirmed({
      title: `Delete ${s.name}?`,
      lines: ["Its column leaves the board. A state that still has tickets or buckets can't be deleted."],
    });
    if (ok) guard(() => api.deleteWorkState(s.id));
  }

  async function toggleArchive() {
    if (!team.archivedAt) {
      const ok = await confirmed({
        title: `Archive ${team.name}?`,
        lines: ["The team leaves the team switcher and accepts no new tickets or buckets. Existing ones stay and can be edited.",
          "Its short code can't be used by another team."],
        reversible: true, action: "Archive",
      });
      if (!ok) return;
    }
    guard(async () => {
      await api.archiveTeam(teamId, !team.archivedAt);
      await reloadContext();
    });
  }
</script>

{#snippet readOnly()}
  <p class="explain" style="margin-top:12px">Only team administrators can change this.</p>
{/snippet}

{#if error}
  <ErrorPanel {error} retry={load} />
{:else if team}
  <ScreenHeader title="Team settings" tab="Team settings · {team.name}" sub="{team.name} · {team.shortCode}"
                badge={acting ? "Acting as team administrator" : null} />

  <div class="body">
    <SettingsRail sections={SECTIONS} active={tab} onpick={(t) => (tab = t)} manage>
      {#snippet children()}
        {#if tab === "states"}
          <div style="display:flex;align-items:flex-start">
            <div style="flex:1;min-width:0">
              <Section title="Work states"
                       sub="{states.length} states{acting ? ' · drag, or press Alt+↑ or ↓, to reorder' : ''}">
                {#snippet children()}
                  <div class="state-rows" role="presentation" bind:this={stateRows}
                       ondragover={aim} ondrop={drop}
                       ondragleave={(e) => { if (!stateRows.contains(e.relatedTarget)) gap = null; }}>
                  {#if gap}<i class="drop-line" style:top="{gap.top}px"></i>{/if}
                  <table class="table">
                    <thead>
                      <tr>
                        {#if acting}<th style="width:30px"></th>{/if}
                        <th>State</th>
                        <th style="width:130px">Role</th>
                        <th style="width:180px">Appears in</th>
                        {#if acting}<th style="width:90px"></th>{/if}
                      </tr>
                    </thead>
                    <tbody>
                      {#each states as s (s.id)}
                        <tr draggable={acting} data-id={s.id} tabindex={acting ? 0 : null}
                            aria-keyshortcuts={acting ? REORDER_KEYS : null}
                            onkeydown={acting ? (e) => reorder(e, s) : null}
                            ondragstart={(e) => { dragged = s; e.dataTransfer.effectAllowed = "move"; }}
                            ondragend={letGo}>
                          {#if acting}<td style="width:30px;cursor:grab;color:var(--ghost)">≡</td>{/if}
                          <td>
                            <span style="display:flex;align-items:center;gap:8px">
                              <StatePip role={s.role} /><span>{s.name}</span>
                            </span>
                          </td>
                          <td><RoleBadge role={s.role} /></td>
                          <td class="explain">{appearsIn(s)}</td>
                          {#if acting}
                            <td>
                              <div style="display:flex;gap:4px;justify-content:flex-end">
                                <button class="btn quiet small" title="Edit" onclick={() => editState(s)}>
                                  <Icon body={NAV.pen} size={13} />
                                </button>
                                {#if !s.role}
                                  <button class="btn quiet small" title="Delete"
                                          onclick={() => deleteState(s)}>
                                    <Icon body={NAV.close} size={11} />
                                  </button>
                                {/if}
                              </div>
                            </td>
                          {/if}
                        </tr>
                      {/each}
                    </tbody>
                  </table>
                  </div>
                  {#if acting}
                    <button class="btn small" style="margin-top:10px" onclick={() => editState(null)}>
                      <Icon body={NAV.plus} size={11} /><span>Add state</span>
                    </button>
                  {:else}
                    {@render readOnly()}
                  {/if}
                {/snippet}
              </Section>
            </div>

            <aside style="width:280px;flex:0 0 280px;margin:18px 20px 0 0;border:1px solid var(--border);background:var(--surface);padding:14px;display:flex;flex-direction:column;gap:12px">
              <span class="eyebrow">Result</span>
              <div style="display:flex;flex-direction:column;gap:6px">
                <span class="field-label">Board</span>
                <div style="display:flex;gap:6px;flex-wrap:wrap">
                  {#each board as s}<span class="chip">{s.name}</span>{/each}
                </div>
              </div>
              <div style="display:flex;flex-direction:column;gap:6px">
                <span class="field-label">Backlog</span>
                <div><span class="chip">{defaultName}</span></div>
              </div>
              <div style="display:flex;flex-direction:column;gap:6px">
                <span class="field-label">Off the board</span>
                <div>
                  <span class="chip" style="border-style:dashed">
                    {rejectedName} — hidden; find by filter or link
                  </span>
                </div>
              </div>
            </aside>
          </div>

        {:else if tab === "members"}
          <Section title="Members" sub="{members.length} in this team">
            {#snippet children()}
              <table class="table">
                <thead>
                  <tr>
                    <th>Member</th><th style="width:140px">Role</th>
                    {#if acting}<th style="width:160px"></th>{/if}
                  </tr>
                </thead>
                <tbody>
                  {#each members as m (m.userId)}
                    <tr>
                      <td>
                        <span style="display:flex;align-items:center;gap:8px">
                          <Avatar name={m.username} /><span>{m.username}</span>
                          {#if m.deactivated}<span class="state-badge">deactivated</span>{/if}
                        </span>
                      </td>
                      {#if acting}
                        <td>
                          <select class="input" style="height:26px" aria-label="Role for {m.username}"
                                  disabled={m.deactivated}
                                  onchange={(e) => setRole(m, e.currentTarget)}>
                            {#each ["member", "admin"] as r}
                              <option value={r} selected={m.role === r}>{r}</option>
                            {/each}
                          </select>
                        </td>
                        <td>
                          <button class="btn quiet small" onclick={() => removeMember(m)}>Remove</button>
                        </td>
                      {:else}
                        <td>{m.role}</td>
                      {/if}
                    </tr>
                  {/each}
                </tbody>
              </table>
              {#if acting}
                <button class="btn small" style="margin-top:10px" onclick={addMember}>Add a member</button>
              {:else}
                {@render readOnly()}
              {/if}
            {/snippet}
          </Section>

        {:else if tab === "identity"}
          <Section title="Identity">
            {#snippet children()}
              {#if acting}
                <label class="field">
                  <span class="field-label">Name</span>
                  <input class="input" bind:value={teamName} />
                </label>
              {:else}
                <div class="field" style="margin-bottom:12px">
                  <span class="field-label">Name</span>
                  <span>{team.name}</span>
                </div>
              {/if}
              <div class="field">
                <span class="field-label">Short code</span>
                <div style="display:flex;align-items:center;gap:8px">
                  <span class="code-badge">{team.shortCode}</span>
                  <span class="explain">
                    The identifier prefix. It cannot be changed or reused.
                  </span>
                </div>
              </div>
              {#if acting}
                <button class="btn primary" style="margin-top:12px;align-self:flex-start"
                        onclick={() => guard(async () => {
                          await api.updateTeam(teamId, { name: teamName });
                          await reloadContext(teamId);
                        })}>Save</button>
              {:else}
                {@render readOnly()}
              {/if}
            {/snippet}
          </Section>

        {:else}
          <Section title="Archive">
            {#snippet children()}
              <p class="explain">
                Archiving hides the team from the switcher. Its items are kept, and new ones are refused.
              </p>
              {#if app.user.isAdmin}
                <button class="btn" class:destructive={!team.archivedAt} onclick={toggleArchive}>
                  {team.archivedAt ? "Restore this team" : "Archive this team"}
                </button>
              {:else}
                <p class="explain">Only an instance administrator can archive a team.</p>
              {/if}
            {/snippet}
          </Section>
        {/if}
      {/snippet}
    </SettingsRail>
  </div>
{/if}
