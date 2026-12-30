<script>

  import { api } from "../lib/api.js";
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
  import TeamMark from "../components/TeamMark.svelte";

  let { username } = $props();

  let profile = $state(null);
  let error = $state(null);

  async function load() {
    try {
      profile = await api.getProfile(username);
      error = null;
    } catch (err) {
      error = err;
    }
  }

  load();
  ensure("bucket");

  let user = $derived(profile?.user);
  let isMe = $derived(user && user.id === app.user.id);

  const BIO = 1000;
  const CONTACT = 300;

  let editing = $state(false);
  let draftContact = $state("");
  let draftBio = $state("");

  function startEditing() {
    draftContact = user.contact || "";
    draftBio = user.bio || "";
    editing = true;
  }

  async function write(avatar) {
    const contact = editing ? draftContact : user.contact || "";
    const bio = editing ? draftBio : user.bio || "";
    try {
      await api.updateProfile(contact, avatar, bio);
      await load();
      await reloadContext(app.team?.id);
      return true;
    } catch (err) {
      failure(err);
      return false;
    }
  }

  async function save() {
    if (await write(user.avatar || "")) {
      editing = false;
      toast("Saved");
    }
  }

  async function choosePicture(e) {
    try {
      const picture = await pickPicture(e);
      if (picture) write(picture);
    } catch (err) {
      failure(err);
    }
  }
</script>

{#if error}
  <ErrorPanel {error} retry={load} />
{:else if user}
  <ScreenHeader title={user.username}
                sub={user.deactivated ? "Deactivated" : user.isAdmin ? "Instance administrator" : "Member"}>
    {#snippet right()}
      {#if isMe && editing}
        <button class="btn" onclick={() => (editing = false)}>Cancel</button>
        <button class="btn primary" disabled={draftBio.length > BIO} onclick={save}>Save</button>
      {:else if isMe}
        <button class="btn small" onclick={startEditing}>
          <Icon body={NAV.pen} size={13} /><span>Edit profile</span>
        </button>
        <a class="btn small" href="/account">
          <Icon body={NAV.settings} size={13} /><span>Settings</span>
        </a>
      {/if}
    {/snippet}
  </ScreenHeader>

  <div class="body profile-body"><div class="manage split profile-split">
    <div class="profile-top">
      <div class="profile-head">
        {#snippet picture()}
          {#if user.avatar}
            <img class="profile-picture" src={user.avatar} alt="" />
          {:else}
            <span class="profile-picture">{initials(user.username)}</span>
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
          <h1>{user.username}</h1>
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
          {#if editing}
            <textarea class="input" rows="3" aria-label="Bio" style="width:100%;max-width:62ch"
                      placeholder="How to reach you, what you work on — anything you like."
                      bind:value={draftBio}></textarea>
            <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap">
              <span class="explain" style="flex:0 0 auto">{draftBio.length} / {BIO}</span>
              {#if user.avatar}
                <button class="btn quiet small" onclick={() => write("")}>Remove picture</button>
              {/if}
              <span class="explain">
                Visible to everyone signed in. Pictures are scaled to {AVATAR}px.
              </span>
            </div>
          {:else if user.bio}
            <div class="prose profile-bio">{user.bio}</div>
          {:else}
            <span class="explain">No bio.</span>
          {/if}
        </div>
      </div>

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
    </div>

    <Section class="profile-activity" title="Recent activity"
             sub="{profile.activity.length} newest first">
      {#snippet children()}
        <div class="profile-activity-rows">
          {#each profile.activity as e}
            <div class="relation-row">
              <span class="ident" style="width:74px;flex:0 0 74px">
                {#if e.itemIdentifier}
                  <a href="/{e.itemIdentifier}">{e.itemIdentifier}</a>
                {:else}
                  —
                {/if}
              </span>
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
