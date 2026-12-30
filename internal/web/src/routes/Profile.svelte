<script>

  import { api } from "../lib/api.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { app, reloadContext } from "../lib/state.svelte.js";
  import { toast, failure } from "../lib/ui.svelte.js";
  import { fieldName, eventChange } from "../lib/events.svelte.js";
  import { ensure } from "../lib/catalog.svelte.js";
  import { when, ago, initials, plural } from "../lib/format.js";
  import { NAV } from "../lib/icons.js";
  import { pickPicture, AVATAR } from "../lib/picture.js";

  import Icon from "../components/Icon.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import Section from "../components/Section.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";
  import Avatar from "../components/Avatar.svelte";
  import TeamMark from "../components/TeamMark.svelte";

  let { username, teamId } = $props();

  let user = $state(null);
  let team = $state(null);
  let members = $state([]);
  let activity = $state([]);
  let error = $state(null);

  async function load() {
    try {
      if (teamId !== undefined) {
        let log;
        [team, members, log] = await Promise.all([
          api.getTeam(teamId), api.listMembers(teamId), api.getLog({ team: teamId, limit: 30 }),
        ]);
        activity = log.events || [];
      } else {
        ({ user, activity } = await api.getProfile(username));
      }
      error = null;
    } catch (err) {
      error = err;
    }
  }

  load();
  ensure("bucket");
  $effect(() => {
    if (teamId !== undefined) return onNotify(load, (n) => !n.teamId || n.teamId === teamId);
  });

  let editable = $derived(team
    ? app.user.isAdmin || app.teams.some((m) => m.teamId === teamId && m.role === "admin")
    : user?.id === app.user.id);
  let title = $derived(team ? team.name : user?.username);
  let subtitle = $derived(team ? (team.archivedAt ? "Archived team" : "Team")
    : user?.deactivated ? "Deactivated" : user?.isAdmin ? "Instance administrator" : "Member");
  let avatar = $derived((team || user)?.avatar || "");
  let description = $derived((team ? team.description : user?.bio) || "");
  const LIMIT = 1000;
  const CONTACT = 300;

  let editing = $state(false);
  let draftContact = $state("");
  let draft = $state("");

  function startEditing() {
    draftContact = user?.contact || "";
    draft = description;
    editing = true;
  }

  async function write(picture) {
    try {
      if (team) {
        await api.updateTeam(teamId, picture === undefined ? { description: draft } : { avatar: picture });
      } else {
        await api.updateProfile(draftContact, picture ?? avatar, draft);
      }
      await load();
      await reloadContext(teamId ?? app.team?.id);
      if (picture === undefined) {
        editing = false;
        toast("Saved");
      }
    } catch (err) { failure(err); }
  }

  async function choosePicture(e) {
    try {
      const avatar = await pickPicture(e);
      if (avatar) write(avatar);
    } catch (err) {
      failure(err);
    }
  }
</script>

{#if error}
  <ErrorPanel {error} retry={load} />
{:else if team || user}
  <ScreenHeader {title} sub={subtitle}>
    {#snippet right()}
      {#if editing}
        <button class="btn" onclick={() => (editing = false)}>Cancel</button>
        <button class="btn primary" disabled={draft.length > LIMIT} onclick={() => write()}>Save</button>
      {:else if team || editable}
        {#if editable}
          <button class="btn small" onclick={startEditing}>
            <Icon body={NAV.pen} size={13} /><span>Edit profile</span>
          </button>
        {/if}
        <a class="btn small" href={team ? `/t/${teamId}/settings` : "/account"}>
          <Icon body={NAV.settings} size={13} /><span>Settings</span>
        </a>
      {/if}
    {/snippet}
  </ScreenHeader>

  <div class="body profile-body"><div class="manage split profile-split">
    <div class="profile-top">
      <div class="profile-head">
        {#snippet picture()}
          {#if avatar}
            <img class="profile-picture" src={avatar} alt="" />
          {:else}
            <span class="profile-picture">{team ? team.shortCode : initials(user.username)}</span>
          {/if}
        {/snippet}
        {#if editing}
          <label class="profile-picture-pick" title="Choose a picture">
            {@render picture()}
            <span class="hint">Change</span>
            <input class="file-input" type="file" accept="image/*" aria-label="Picture"
                   onchange={choosePicture} />
          </label>
        {:else}
          {@render picture()}
        {/if}

        <div class="profile-facts">
          <h1>{title}</h1>
          {#if team}
            <div class="profile-meta">
              <span class="code-badge">{team.shortCode}</span>
              <span class="field-label">Since</span>
              <span class="ident">{when(team.createdAt)}</span>
            </div>
          {:else}
            {#if editing}
              <input class="input" aria-label="Contact" placeholder="Contact, such as an email or chat name"
                     style="max-width:320px" maxlength={CONTACT} bind:value={draftContact} />
            {:else if user.contact}
              <span class="profile-contact">{user.contact}</span>
            {:else}
              <span class="explain">No contact.</span>
            {/if}
            <div class="profile-meta">
              <span class="field-label">Last login</span>
              <span class="ident">{ago(user.lastLoginAt)}</span>
            </div>
          {/if}
          {#if editing}
            <textarea class="input" rows="3" aria-label={team ? "Description" : "Bio"} style="width:100%;max-width:62ch"
                      placeholder={team ? "What this team works on, and how to reach it."
                        : "How to reach you, what you work on — anything you like."}
                      bind:value={draft}></textarea>
            <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap">
              <span class="explain" style="flex:0 0 auto">{draft.length} / {LIMIT}</span>
              {#if avatar}
                <button class="btn quiet small" onclick={() => write("")}>Remove picture</button>
              {/if}
              <span class="explain">
                Visible to everyone signed in. Pictures are scaled to {AVATAR}px.
              </span>
            </div>
          {:else if description}
            <div class="prose profile-bio">{description}</div>
          {:else}
            <span class="explain">No {team ? "description" : "bio"}.</span>
          {/if}
        </div>
      </div>

      {#if team}
        <Section title="Members" sub={plural(members.length, "member")}>
          {#snippet children()}
            <div class="profile-teams">
              {#each members as m (m.userId)}
                <div class="relation-row">
                  <Avatar name={m.username} />
                  <a href="/users/{encodeURIComponent(m.username)}"
                     style="flex:1;font-size:12.5px;overflow:hidden;text-overflow:ellipsis">
                    {m.username}
                  </a>
                  <span class="state-badge">{m.deactivated ? "deactivated" : m.role}</span>
                </div>
              {:else}
                <div class="explain">No members.</div>
              {/each}
            </div>
          {/snippet}
        </Section>
      {:else}
        <Section title="Teams" sub={plural((user.teams || []).length, "membership")}>
          {#snippet children()}
            <div class="profile-teams">
              {#each user.teams || [] as t}
                {@const team = app.allTeams.find((x) => x.shortCode === t.shortCode)}
                <div class="relation-row">
                  <TeamMark team={team || t} />
                  {#if team}
                    <a href="/t/{team.id}/profile"
                       style="flex:1;font-size:12.5px;overflow:hidden;text-overflow:ellipsis">
                      {team.name}
                    </a>
                  {:else}
                    <span style="flex:1;font-size:12.5px">{t.shortCode}</span>
                  {/if}
                  <span class="state-badge">{t.role}</span>
                </div>
              {:else}
                <div class="explain">Not in a team.</div>
              {/each}
            </div>
          {/snippet}
        </Section>
      {/if}
    </div>

    <Section class="profile-activity" title="Recent activity"
             sub="{activity.length} newest first">
      {#snippet children()}
        <div class="profile-activity-rows">
          {#each activity as e}
            <div class="relation-row">
              <span class="ident" style="width:74px;flex:0 0 74px">
                {#if e.itemIdentifier}
                  <a href="/{e.itemIdentifier}">{e.itemIdentifier}</a>
                {:else}
                  —
                {/if}
              </span>
              {#if team}
                <span class="ident" style="width:90px;flex:0 0 90px;overflow:hidden;text-overflow:ellipsis">
                  {e.actorName}
                </span>
              {/if}
              <span class="field-label" style="width:90px;flex:0 0 90px">{fieldName(e)}</span>
              <span style="flex:1;min-width:0;font-size:12.5px;overflow-wrap:anywhere">
                {eventChange(e)}
              </span>
              <span class="ident">{when(e.at, true)}</span>
            </div>
          {:else}
            <div class="explain">Nothing yet.</div>
          {/each}
        </div>
        <p class="explain" style="margin:10px 0 0">
          <a href="/log">Open the log</a>
        </p>
      {/snippet}
    </Section>
  </div></div>
{/if}
