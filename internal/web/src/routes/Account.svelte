<script>
  import MediaButton from "../components/MediaButton.svelte";

  import { api } from "../lib/api.js";
  import { app } from "../lib/state.svelte.js";
  import { openModal, toast, failure } from "../lib/ui.svelte.js";
  import { when, plural } from "../lib/format.js";

  import Section from "../components/Section.svelte";
  import ThemeSettings from "../components/ThemeSettings.svelte";
  import ScreenHeader from "../components/ScreenHeader.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";
  import FormDialog from "../dialogs/FormDialog.svelte";
  import ShowOnceDialog from "../dialogs/ShowOnceDialog.svelte";
  import TotpDialog from "../dialogs/TotpDialog.svelte";

  let tokens = $state([]);
  let me = $state(null);
  let codesLeft = $state(0);
  let error = $state(null);
  let current = $state("");
  let next = $state("");

  async function load() {
    try {
      const [ts, users, codes] = await Promise.all([
        api.listAgentTokens(app.user.id).catch(() => []),
        api.listUsers(),
        api.countRecoveryCodes(),
      ]);
      tokens = ts;
      codesLeft = codes.left;
      me = users.find((u) => u.id === app.user.id) || app.user;
      error = null;
    } catch (err) {
      error = err;
    }
  }

  load();

  const guard = async (fn) => {
    try { await fn(); await load(); } catch (err) { failure(err); }
  };

  async function changePassword() {
    guard(async () => {
      await api.changePassword(current, next);
      current = next = "";
      toast("Password changed. Other sessions were signed out.");
    });
  }

  async function issueToken() {
    const res = await openModal(FormDialog, {
      title: "Issue an access token", action: "Issue",
      fields: [{ name: "name", label: "Name", placeholder: "laptop" }],
      explain: "Changes made with the token are logged under this name.",
    });
    if (!res) return;
    guard(async () => {
      const issued = await api.issueAgentToken(res.name);
      await openModal(ShowOnceDialog, {
        title: "Your new token",
        explain: "Shown once. Only its hash is stored.",
        value: issued.token,
        copyLabel: "Copy token",
        install: `claude mcp add --scope user --transport http campfire ${location.origin}/mcp` +
          ` --header "Authorization: Bearer ${issued.token}"`,
      });
    });
  }

  async function enableTotp() {
    try {
      const setup = await api.setupTotp();
      const code = await openModal(TotpDialog, { setup });
      if (!code) return;
      const { recoveryCodes } = await api.enableTotp(setup.secret, code);
      toast("2FA on");
      await load();
      await showRecoveryCodes(recoveryCodes);
    } catch (err) { failure(err); }
  }

  function showRecoveryCodes(codes) {
    return openModal(ShowOnceDialog, {
      title: "Your recovery codes",
      explain: "Shown once. Each one signs you in once without your authenticator app. " +
        "Keep them somewhere you can reach without that device.",
      value: codes.join("\n"),
      copyLabel: "Copy codes",
    });
  }

  async function createRecoveryCodes() {
    let codes;
    const res = await openModal(FormDialog, {
      title: "New recovery codes", action: "Create",
      fields: [{ name: "password", label: "Password", type: "password" }],
      explain: codesLeft ? "The recovery codes you have now stop working." : "Enter your password to confirm.",
      submit: async ({ password }) => { codes = (await api.createRecoveryCodes(password)).recoveryCodes; },
    });
    if (!res) return;
    load();
    await showRecoveryCodes(codes);
  }

  async function disableTotp() {
    const res = await openModal(FormDialog, {
      title: "Turn off 2FA",
      destructive: true, action: "Turn off",
      fields: [{ name: "password", label: "Password", type: "password" }],
      explain: "Enter your password to confirm.",
    });
    if (res) guard(() => api.disableTotp(res.password));
  }
</script>

{#if error}
  <ErrorPanel {error} retry={load} />
{:else if me}
  <ScreenHeader title="Account"
                sub="{app.user.username} · {app.user.isAdmin ? 'instance administrator' : 'member'}">
    {#snippet right()}
      <MediaButton />
      <a class="btn small" href="/users/{app.user.username}">Your profile</a>
    {/snippet}
  </ScreenHeader>

  <div class="body"><div class="manage split">
    <Section title="Access tokens" sub="{tokens.length} active">
      {#snippet children()}
        <p class="explain">
          For agents and scripts. A token acts as you, with your current permissions. It cannot
          create accounts, change teams, delete tickets or comments, or issue tokens.
        </p>
        <button class="btn small" style="margin:10px 0" onclick={issueToken}>Issue a token</button>
        <table class="table">
          <thead>
            <tr><th>Name</th><th style="width:180px">Last used</th><th style="width:100px"></th></tr>
          </thead>
          <tbody>
            {#each tokens as t (t.id)}
              <tr>
                <td>{t.name}</td>
                <td class="explain">{t.lastUsedAt ? when(t.lastUsedAt, true) : "never"}</td>
                <td>
                  <button class="btn quiet small"
                          onclick={() => guard(() => api.revokeAgentToken(t.id))}>Revoke</button>
                </td>
              </tr>
            {:else}
              <tr><td colspan="3"><div class="empty-note">No tokens yet.</div></td></tr>
            {/each}
          </tbody>
        </table>
      {/snippet}
    </Section>

    <div>
      <ThemeSettings />
      <Section title="Password">
        {#snippet children()}
          <label class="field">
            <span class="field-label">Current</span>
            <input class="input" type="password" bind:value={current} />
          </label>
          <label class="field">
            <span class="field-label">New</span>
            <input class="input" type="password" bind:value={next} />
          </label>
          <button class="btn primary" style="margin-top:10px;align-self:flex-start"
                  onclick={changePassword}>Change password</button>
        {/snippet}
      </Section>

      <Section title="2FA" sub={me.hasTotp ? "on" : "off"}>
        {#snippet children()}
          {#if me.hasTotp}
            <p class="explain">
              {#if codesLeft}
                {plural(codesLeft, "recovery code")} left. Each one signs you in once without your
                authenticator app.
              {:else}
                You have no recovery codes. Create a set, so you can still sign in if you lose your
                authenticator app.
              {/if}
            </p>
            <div style="display:flex;gap:8px;margin-top:10px">
              <button class="btn small" onclick={createRecoveryCodes}>New recovery codes</button>
              <button class="btn destructive small" onclick={disableTotp}>Turn off</button>
            </div>
          {:else}
            <button class="btn small" onclick={enableTotp}>Set up an authenticator app</button>
          {/if}
        {/snippet}
      </Section>
    </div>
  </div></div>
{/if}
