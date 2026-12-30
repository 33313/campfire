<script>
  import { api } from "../../lib/api.js";
  import { app } from "../../lib/state.svelte.js";
  import { liveData } from "../../lib/live.svelte.js";
  import { openModal, failure } from "../../lib/ui.svelte.js";
  import { confirmed } from "../../lib/confirm.js";
  import { newTeam } from "../../lib/teams.js";
  import { ago, plural } from "../../lib/format.js";
  import Avatar from "../../components/Avatar.svelte";
  import TeamMark from "../../components/TeamMark.svelte";
  import Section from "../../components/Section.svelte";
  import ErrorPanel from "../../components/ErrorPanel.svelte";
  import FormDialog from "../../dialogs/FormDialog.svelte";
  import ShowOnceDialog from "../../dialogs/ShowOnceDialog.svelte";

  let { active } = $props();

  let users = $state([]);
  let teams = $state([]);
  let showDeactivated = $state(false);
  let activeUsers = $derived(users.filter((u) => !u.deactivated));
  let deactivatedCount = $derived(users.length - activeUsers.length);
  let accounts = $derived(plural(activeUsers.length, "account")
    + (deactivatedCount ? `, ${deactivatedCount} deactivated` : ""));

  const people = liveData({
    active: () => active,
    fetch: () => Promise.all([api.listUsers(), api.listTeams(true)]),
    apply: (v) => { [users, teams] = v; },
    changes: { kinds: /^(user|team)\./ },
  });

  const roleOf = (u) => (u.isAdmin ? "admin" : "member");

  async function setRole(u, select) {
    const isAdmin = select.value === "admin";
    const ok = await confirmed(isAdmin ? {
      title: `Make ${u.username} an instance administrator?`,
      lines: [`${u.username} can then manage every team, all accounts including yours, the settings, integrations and backups.`],
      reversible: true, action: "Make administrator",
    } : {
      title: `Make ${u.username} a member?`,
      lines: [`${u.username} can no longer open Administration, and manages only the teams where they are a team administrator.`],
      reversible: true, action: "Make member",
    });
    if (ok) {
      try { await api.updateUser(u.id, { isAdmin }); } catch (err) { failure(err); }
      await people.refresh();
    }
    select.value = roleOf(users.find((x) => x.id === u.id));
  }

  async function newAccount() {
    const created = await openModal(FormDialog, {
      title: "New account", action: "Create",
      fields: [
        { name: "username", label: "Username" },
        { name: "password", label: "Password", type: "password" },
        { name: "contact", label: "Contact — optional" },
        { name: "isAdmin", label: "Instance administrator", type: "checkbox", value: false },
      ],
      submit: api.createUser,
    });
    if (created) await people.refresh();
  }

  async function resetTotp(u) {
    const ok = await confirmed({
      title: `Reset 2FA for ${u.username}?`,
      lines: [`Signs ${u.username} out everywhere, turns off 2FA and ends the recovery codes. They then sign in with only the password, and can set up 2FA again.`,
        "If they forgot the password too, send a reset link after this. Earlier links stop working."],
      action: "Reset 2FA",
    });
    if (!ok) return;
    try { await api.resetTotp(u.id); await people.refresh(); } catch (err) { failure(err); }
  }

  async function setDeactivated(u, deactivated) {
    const ok = await confirmed(!deactivated ? {
      title: `Reactivate ${u.username}?`,
      lines: [`${u.username} can sign in again with the same password, and has the same teams and roles as before.`,
        "Their access tokens and links don't come back."],
      reversible: true, action: "Reactivate",
    } : {
      title: `Deactivate ${u.username}?`,
      lines: [`${u.username} is signed out everywhere and can't sign in. Their access tokens are revoked, and links they created or were sent stop working.`,
        "Their tickets, comments and history stay. They can't be assigned to anything new.",
        "Reactivating the account doesn't bring the tokens or links back."],
      reversible: true, action: "Deactivate",
    });
    if (!ok) return;
    try { await api.updateUser(u.id, { deactivated }); await people.refresh(); } catch (err) { failure(err); }
  }

  async function showLink(title, create) {
    try {
      const invitation = await create();
      await openModal(ShowOnceDialog, {
        title,
        explain: "Shown once. Expires in seven days.",
        value: `${location.origin}/invite/${invitation.token}`,
      });
    } catch (err) { failure(err); }
  }

  const resetPassword = (u) => showLink(`Reset for ${u.username}`, () => api.createPasswordReset(u.id));
</script>

{#if !active}{:else if people.error}
  <ErrorPanel error={people.error} retry={people.refresh} />
{:else if people.loaded}
  <Section title="Users" sub={accounts}>
    {#snippet children()}
      <div style="display:flex;align-items:center;gap:8px;margin:10px 0">
        <button class="btn primary small" onclick={newAccount}>New account</button>
        <button class="btn small" onclick={() => showLink("Invitation", api.createInvitation)}>Invitation link</button>
        {#if deactivatedCount}
          <span style="margin-left:auto;font-size:12px;color:var(--muted)">Show deactivated</span>
          <button class="toggle" class:on={showDeactivated} aria-label="Show deactivated" aria-pressed={showDeactivated}
                  onclick={() => (showDeactivated = !showDeactivated)}><i></i></button>
        {/if}
      </div>
      <table class="table">
        <thead>
          <tr>
            <th>Username</th>
            <th style="width:180px">Contact</th>
            <th style="width:140px">Instance role</th>
            <th style="width:200px">Teams</th>
            <th style="width:70px">2FA</th>
            <th style="width:100px">Last login</th>
            <th style="width:130px"></th>
          </tr>
        </thead>
        <tbody>
          {#each showDeactivated ? users : activeUsers as u (u.id)}
            <tr>
              <td>
                <span style="display:flex;align-items:center;gap:8px">
                  <Avatar name={u.username} /><span>{u.username}</span>
                  {#if u.deactivated}<span class="state-badge">deactivated</span>{/if}
                </span>
              </td>
              <td class="explain" style="overflow-wrap:anywhere">{u.contact || "no contact"}</td>
              <td>
                <select class="input" style="height:26px" aria-label="Role for {u.username}"
                        disabled={u.deactivated}
                        value={roleOf(u)} onchange={(e) => setRole(u, e.currentTarget)}>
                  <option value="member">Member</option>
                  <option value="admin">Administrator</option>
                </select>
              </td>
              <td class="explain">
                {(u.teams || []).length
                  ? u.teams.map((t) => `${t.shortCode} ${t.role}`).join(", ")
                  : "no teams"}
              </td>
              <td>
                {#if u.hasTotp}
                  <span style="display:flex;align-items:center;gap:6px">
                    <span class="pip final"></span><span class="explain">on</span>
                  </span>
                {:else}
                  <span class="field-label">off</span>
                {/if}
              </td>
              <td class="num" class:dash={!u.lastLoginAt}>{ago(u.lastLoginAt)}</td>
              <td>
                {#if u.deactivated}
                  <button class="btn quiet small" onclick={() => setDeactivated(u, false)}>Reactivate</button>
                {:else}
                  <button class="btn quiet small" onclick={() => resetPassword(u)}>Reset password</button>
                  {#if u.id !== app.user.id}
                    {#if u.hasTotp}
                      <button class="btn quiet small" onclick={() => resetTotp(u)}>Reset 2FA</button>
                    {/if}
                    <button class="btn quiet small" onclick={() => setDeactivated(u, true)}>Deactivate</button>
                  {/if}
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/snippet}
  </Section>
  <Section title="Teams" sub="{teams.length} teams">
    {#snippet children()}
      <button class="btn primary small" style="margin-bottom:10px"
              onclick={() => newTeam().catch(failure)}>New team</button>
      <table class="table">
        <thead>
          <tr>
            <th style="width:70px">Code</th><th>Name</th>
            <th style="width:120px">Status</th><th style="width:120px"></th>
          </tr>
        </thead>
        <tbody>
          {#each teams as t (t.id)}
            <tr>
              <td><TeamMark team={t} /></td>
              <td>{t.name}</td>
              <td class="explain">{t.archivedAt ? "archived" : "active"}</td>
              <td><a class="btn quiet small" href="/t/{t.id}/settings">Settings</a></td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/snippet}
  </Section>
{/if}
