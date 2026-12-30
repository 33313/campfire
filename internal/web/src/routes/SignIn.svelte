<script>
  import { untrack } from "svelte";
  import { api } from "../lib/api.js";
  import { app } from "../lib/state.svelte.js";
  import { nameTab } from "../lib/tab.svelte.js";
  import { toast } from "../lib/ui.svelte.js";
  import Mark from "../components/Mark.svelte";
  import Wordmark from "../components/Wordmark.svelte";

  let { mode = "signin", token = "", resuming = "", onsignedin } = $props();

  let username = $state(untrack(() => resuming));
  let password = $state("");
  let code = $state("");
  let needsCode = $state(false);
  let error = $state("");

  const signedInAs = app.user?.username;
  const TITLES = {
    signin: "Sign in",
    bootstrap: "Create the first account",
    invite: "Create your account",
    reset: "Set a new password",
  };
  nameTab(() => TITLES[mode]);

  async function submit(e) {
    e.preventDefault();
    error = "";
    try {
      if (mode === "bootstrap") await api.bootstrap(username, password);
      const res = token
        ? await api.redeemLink(token, username, password, code)
        : await api.signIn(username, password, code);
      if (res.totpRequired) {
        needsCode = true;
        return;
      }
      await onsignedin();
      if (res.recoveryCodesLeft !== undefined) {
        toast(res.recoveryCodesLeft
          ? `Recovery code used. ${res.recoveryCodesLeft} left.`
          : "That was your last recovery code. Create new ones in Settings.");
      }
    } catch (err) {
      error = err.message;
    }
  }
</script>

<div class="signin welcome">
  <div class="brand stacked">
    <Mark size={56} burning />
    <Wordmark height={24} />
  </div>
  <form class="signin-card" onsubmit={submit}>
    <h1>{TITLES[mode]}</h1>

    {#if mode === "bootstrap"}
      <p class="explain">
        The first account is the instance administrator.
      </p>
    {:else if resuming}
      <p class="explain">Your session has ended. Sign in to carry on where you were.</p>
    {:else if signedInAs}
      <p class="explain">
        You are signed in as {signedInAs}. Once you finish, this browser switches to the account the
        link is for.
      </p>
    {/if}

    {#if mode !== "reset"}
      <label class="field">
        <span class="field-label">Username</span>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="input" name="username" autocomplete="username" autofocus={!resuming} bind:value={username} />
      </label>
    {/if}

    <label class="field">
      <span class="field-label">{mode === "reset" ? "New password" : "Password"}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" class:error={error && mode === "signin"} type="password"
             autocomplete={mode === "signin" ? "current-password" : "new-password"}
             autofocus={mode === "reset" || !!resuming} bind:value={password} />
      {#if mode !== "signin"}<span class="explain">At least ten characters.</span>{/if}
    </label>

    {#if needsCode}
      <label class="field">
        <span class="field-label">2FA code</span>
        <input class="input" autocomplete="one-time-code" placeholder="000000" bind:value={code} />
        <span class="explain">
          Six digits from your authenticator app, or a recovery code. If you have lost both, ask an
          instance administrator to reset your 2FA{mode === "reset" ? " and send a new link" : ""}.
        </span>
      </label>
    {/if}

    {#if error}<div class="explain" style="color:var(--alert)">{error}</div>{/if}

    <button class="btn primary" type="submit">
      {mode === "signin" ? "Sign in" : mode === "reset" ? "Set password" : "Create account"}
    </button>
  </form>
  <p class="explain">
    Campfire is free software under the AGPL-3.0.
    <a href="https://github.com/33313/campfire" target="_blank" rel="noopener">Source code</a>
  </p>
</div>
