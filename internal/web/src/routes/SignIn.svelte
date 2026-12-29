<script>
  import { api } from "../lib/api.js";
  import { toast } from "../lib/ui.svelte.js";
  import Mark from "../components/Mark.svelte";
  import Wordmark from "../components/Wordmark.svelte";

  let { mode = "signin", token = "", onsignedin } = $props();

  let username = $state("");
  let password = $state("");
  let code = $state("");
  let needsCode = $state(false);
  let error = $state("");

  const TITLES = {
    signin: "Sign in",
    bootstrap: "Create the first account",
    redeem: "Redeem your link",
  };

  async function submit(e) {
    e.preventDefault();
    error = "";
    try {
      if (mode === "bootstrap") await api.bootstrap(username, password);
      if (mode === "redeem") username = (await api.redeemLink(token, username, password)).username;
      const res = await api.signIn(username, password, code);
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
    {:else if mode === "redeem"}
      <p class="explain">
        An invitation creates your account. For a password reset, leave the username as is; it isn't used.
      </p>
    {/if}

    <label class="field">
      <span class="field-label">Username</span>
      <input class="input" name="username" autocomplete="username" autofocus bind:value={username} />
    </label>

    <label class="field">
      <span class="field-label">Password</span>
      <input class="input" class:error={error && mode === "signin"} type="password"
             autocomplete={mode === "signin" ? "current-password" : "new-password"}
             bind:value={password} />
      {#if mode === "bootstrap"}<span class="explain">At least ten characters.</span>{/if}
    </label>

    {#if needsCode}
      <label class="field">
        <span class="field-label">2FA code</span>
        <input class="input" autocomplete="one-time-code" placeholder="000000" bind:value={code} />
        <span class="explain">
          Six digits from your authenticator app, or a recovery code. If you have lost both, ask an
          instance administrator to reset your 2FA.
        </span>
      </label>
    {/if}

    {#if error}<div class="explain" style="color:var(--alert)">{error}</div>{/if}

    <button class="btn primary" type="submit">
      {mode === "signin" ? "Sign in" : mode === "bootstrap" ? "Create account" : "Continue"}
    </button>
  </form>
  <p class="explain">
    Campfire is free software under the AGPL-3.0.
    <a href="https://github.com/33313/campfire" target="_blank" rel="noopener">Source code</a>
  </p>
</div>
