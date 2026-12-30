<script>
  import Dialog from "../components/Dialog.svelte";
  import QrCode from "../components/QrCode.svelte";

  let { setup, close } = $props();
  let code = $state("");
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
  {/snippet}
  {#snippet footer()}
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>Cancel</button>
      <button class="btn primary" onclick={() => close(code)}>Enable</button>
    </div>
  {/snippet}
</Dialog>
