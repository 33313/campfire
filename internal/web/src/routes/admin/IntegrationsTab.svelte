<script>
  import { api } from "../../lib/api.js";
  import { liveData } from "../../lib/live.svelte.js";
  import { openModal, failure } from "../../lib/ui.svelte.js";
  import { confirmed, confirmRevoke } from "../../lib/confirm.js";
  import { copy } from "../../lib/clipboard.js";
  import { when, ago, plural } from "../../lib/format.js";
  import { NAV } from "../../lib/icons.js";
  import Icon from "../../components/Icon.svelte";
  import Avatar from "../../components/Avatar.svelte";
  import Section from "../../components/Section.svelte";
  import FormDialog from "../../dialogs/FormDialog.svelte";
  import ShowOnceDialog from "../../dialogs/ShowOnceDialog.svelte";

  let { active } = $props();

  let forges = $state(null);
  let tokens = $state([]);
  let users = $state([]);

  const connections = liveData({
    active: () => active,
    fetch: api.listForges,
    apply: (v) => { forges = v; firstSync(); },
    changes: { fields: ["forge", "forge_token", "forges"] },
  });
  const access = liveData({
    active: () => active,
    fetch: () => Promise.all([api.listAgentTokens(0), api.listUsers()]),
    apply: (v) => { [tokens, users] = v; },
    changes: { kinds: /^user\.updated$/, fields: ["agent_token_issued", "agent_token_revoked"] },
  });

  const change = (source) => async (fn) => {
    try { await fn(); await source.refresh(); } catch (err) { failure(err); }
  };
  const changeForge = change(connections);
  const changeToken = change(access);

  const FORGES = {
    github: { name: "GitHub", token: "Token scope: pull requests read (classic: repo).",
      hook: "Add the webhook to an organisation or repository (Settings → Webhooks), with Pull requests events. Personal GitHub accounts have no webhooks; use polling." },
    forgejo: { name: "Forgejo", token: "Token scopes: read:repository, read:user.",
      hook: "Add the webhook under Settings → Webhooks on your profile, an organisation or a repository, with Pull request events." },
    gitlab: { name: "GitLab", token: "Token scope: read_api.",
      hook: "Add the webhook to a project or group (Settings → Webhooks), with Merge request events." },
  };
  const CHOICES = [
    { id: "github", kind: "github", name: "GitHub", hosted: true },
    { id: "gitlab", kind: "gitlab", name: "GitLab", hosted: true },
    { id: "codeberg", kind: "forgejo", name: "Codeberg", hosted: true },
    { id: "forgejo", kind: "forgejo", name: "Forgejo or Gitea" },
    { id: "gitlab-own", kind: "gitlab", name: "GitLab, self-hosted" },
    { id: "github-own", kind: "github", name: "GitHub Enterprise" },
  ];
  const pollable = (kind) => kind !== "forgejo";
  let choice = $state(CHOICES[0]);
  let forgeURL = $state("");
  let forgeToken = $state("");
  let mode = $state("poll");
  let pollMinutes = $state(5);
  const hookOf = (f) => `${location.origin}/api/forges/${f.id}/webhook`;

  let syncing = $state({});
  const autoSynced = new Set();
  function firstSync() {
    for (const f of forges || []) {
      if (!f.syncedAt && !autoSynced.has(f.id)) { autoSynced.add(f.id); sync(f); }
    }
  }

  async function sync(f) {
    syncing[f.id] = true;
    await changeForge(() => api.syncForge(f.id));
    delete syncing[f.id];
  }

  async function addForge(e) {
    e.preventDefault();
    try {
      const how = pollable(choice.kind) ? mode : "webhook";
      const f = await api.addForge({ kind: choice.kind, mode: how, url: choice.hosted ? "" : forgeURL,
        token: forgeToken, pollMinutes: how === "poll" ? pollMinutes : 0 });
      forgeToken = "";
      await connections.refresh();
      if (f.webhookSecret) showSecret(f, f.webhookSecret);
    } catch (err) { failure(err); }
  }

  function showSecret(f, secret) {
    return openModal(ShowOnceDialog, {
      title: "Webhook secret",
      explain: `Shown once. Use it with ${hookOf(f)}.`,
      value: secret,
    });
  }

  async function rotate(f) {
    const ok = await confirmed({
      title: `Rotate the webhook secret for ${f.url}?`,
      lines: ["The current secret stops working. Deliveries fail until you put the new one in the forge's webhook."],
      action: "Rotate",
    });
    if (!ok) return;
    try { showSecret(f, (await api.rotateForgeSecret(f.id)).webhookSecret); } catch (err) { failure(err); }
  }

  async function newToken(f) {
    const done = await openModal(FormDialog, {
      title: `New token for ${f.url}`, action: "Replace",
      fields: [{ name: "token", label: "Access token", type: "password", explain: FORGES[f.kind].token }],
      submit: ({ token }) => api.setForgeToken(f.id, token),
    });
    if (done) await connections.refresh();
  }

  async function removeForge(f) {
    const ok = await confirmed({
      title: `Remove ${f.url}?`,
      lines: ["New pull requests stop arriving; listed ones stay. Adding it again needs a token and makes a new webhook.",
        "Delete its webhook and revoke the token on the forge."],
      action: "Remove",
    });
    if (ok) changeForge(() => api.deleteForge(f.id));
  }

  async function revoke(token) {
    if (await confirmRevoke(token)) changeToken(() => api.revokeAgentToken(token.id));
  }

  const usernameOf = (id) => users.find((u) => u.id === id)?.username || `user ${id}`;
</script>

{#if active && connections.settled && access.settled}
  <Section title="Pull requests" sub={forges?.length ? plural(forges.length, "forge") : "off"}>
    {#snippet children()}
      {#if connections.error}
        <p class="explain">Forges are unavailable.</p>
      {:else}
        <p class="explain">
          A pull request links to a ticket when its title starts or ends with the identifier, as in
          <code>DEV-12: fix it</code>.
        </p>

        {#each forges || [] as f (f.id)}
          <div style="display:flex;align-items:center;gap:8px;margin:18px 0 6px">
            <a href={f.url} target="_blank" rel="noopener">{f.url}</a>
            <span class="explain" title={f.syncError || ""}>
              {FORGES[f.kind].name} · as {f.account} · {f.mode === "poll" ? `polled every ${f.pollMinutes} min` : "webhook"} ·
              {syncing[f.id] ? "syncing…" : f.syncError ? `sync failed: ${f.syncError}` : f.syncedAt ? `synced ${ago(f.syncedAt)}` : "not synced yet"}
            </span>
            <span style="margin-left:auto"></span>
            <button class="btn quiet small" disabled={syncing[f.id]} onclick={() => sync(f)}>Sync</button>
            <button class="btn quiet small" onclick={() => newToken(f)}>New token</button>
            <button class="btn quiet small" onclick={() => removeForge(f)}>Remove</button>
          </div>
          {#if f.mode === "webhook"}
            <table class="table">
              <tbody>
                <tr>
                  <td class="explain" style="width:120px">Webhook</td>
                  <td><code>{hookOf(f)}</code></td>
                  <td style="width:80px"><button class="btn quiet small" onclick={() => copy(hookOf(f))}>Copy</button></td>
                </tr>
                <tr>
                  <td class="explain">Secret</td>
                  <td class="explain">shown once</td>
                  <td><button class="btn quiet small" onclick={() => rotate(f)}>Rotate</button></td>
                </tr>
              </tbody>
            </table>
            <p class="explain" style="margin-top:6px">{FORGES[f.kind].hook}</p>
          {/if}
        {/each}

        <form style="margin-top:22px" onsubmit={addForge}>
          <span class="field-label">{forges?.length ? "Add another forge" : "Add a forge"}</span>
          <div style="display:flex;gap:12px;align-items:center;margin-top:8px;flex-wrap:wrap">
            <select class="input" style="width:200px" aria-label="Kind of forge"
                    value={choice.id} onchange={(e) => (choice = CHOICES.find((c) => c.id === e.currentTarget.value))}>
              <optgroup label="Hosted">
                {#each CHOICES.filter((c) => c.hosted) as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
              </optgroup>
              <optgroup label="Self-hosted">
                {#each CHOICES.filter((c) => !c.hosted) as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
              </optgroup>
            </select>
            {#if !choice.hosted}
              <input class="input" style="width:240px" aria-label="Address" placeholder="https://git.example.com"
                     bind:value={forgeURL} />
            {/if}
            <input class="input" style="width:240px" type="password" aria-label="Access token"
                   placeholder="Access token" autocomplete="off" bind:value={forgeToken} />
            <button class="btn primary small" disabled={!(choice.hosted || forgeURL) || !forgeToken}>Add</button>
          </div>
          {#if pollable(choice.kind)}
            <div class="explain" style="display:flex;gap:6px;align-items:center;margin-top:8px">
              Updates by
              <select class="input" style="width:120px" aria-label="How it updates" bind:value={mode}>
                <option value="poll">Polling</option>
                <option value="webhook">Webhook</option>
              </select>
              {#if mode === "poll"}
                every
                <input class="input" style="width:64px" type="number" min="1" max="1440"
                       aria-label="Minutes between checks" bind:value={pollMinutes} />
                minutes
              {:else if choice.kind === "github"}
                — for organisations and repositories; personal GitHub accounts have no webhooks.
              {/if}
            </div>
          {/if}
          <p class="explain" style="margin-top:8px">{FORGES[choice.kind].token}</p>
        </form>
      {/if}
    {/snippet}
  </Section>

  <Section title="Access tokens" sub={access.error ? null : `${tokens.length} active`}>
    {#snippet children()}
      <p class="explain">
        For agents and scripts. A token has its user's current permissions. Revoking takes effect
        immediately.
      </p>
      {#if access.error}
        <p class="explain">Access tokens are unavailable.</p>
      {:else}
        <table class="table">
          <thead>
            <tr>
              <th>Token</th><th style="width:180px">Acts as</th>
              <th style="width:160px">Last used</th><th style="width:100px"></th>
            </tr>
          </thead>
          <tbody>
            {#each tokens as t (t.id)}
              <tr>
                <td>
                  <span style="display:flex;align-items:center;gap:8px">
                    <Icon body={NAV.agent} size={13} color="var(--accent)" />
                    <span>{t.name}</span>
                  </span>
                </td>
                <td>
                  <span style="display:flex;align-items:center;gap:8px">
                    <Avatar name={usernameOf(t.userId)} /><span>{usernameOf(t.userId)}</span>
                  </span>
                </td>
                <td class="explain">{t.lastUsedAt ? when(t.lastUsedAt, true) : "never"}</td>
                <td>
                  <button class="btn quiet small" onclick={() => revoke(t)}>Revoke</button>
                </td>
              </tr>
            {:else}
              <tr>
                <td colspan="4"><div class="empty-note">No access tokens have been issued.</div></td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    {/snippet}
  </Section>
{/if}
