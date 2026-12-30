<script>
  import Dialog from "../components/Dialog.svelte";
  import QrCode from "../components/QrCode.svelte";
  import { api } from "../lib/api.js";

  let { setup, close } = $props();
  let code = $state("");
  let busy = $state(false);
  let error = $state("");

  async function enable() {
    busy = true;
    error = "";
    try { close(await api.enableTotp(setup.secret, code)); }
    catch (err) { error = err.message; }
    finally { busy = false; }
  }
</script>

<Dialog title="Set up 2FA" {close}>
  {#snippet body()}
    <p class="explain">
      Scan the QR code with your authenticator app, or type in the secret. Then enter the 2FA code
      the app shows.
    </p>
    <QrCode text={setup.uri} label="QR code for your authenticator app" />
    <label class="field">
      <span class="field-label">Secret</span>
      <input class="input" value={setup.secret} readonly onclick={(e) => e.currentTarget.select()} />
    </label>
    <label class="field">
      <span class="field-label">2FA code</span>
      <input class="input" inputmode="numeric" maxlength="6" placeholder="000000" bind:value={code} />
    </label>
    {#if error}<p class="field-error" role="alert">{error}</p>{/if}
  {/snippet}
  {#snippet footer()}
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>Cancel</button>
      <button class="btn primary" disabled={busy || !code.trim()} onclick={enable}>Enable</button>
    </div>
  {/snippet}
</Dialog>
