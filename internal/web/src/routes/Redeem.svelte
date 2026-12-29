<script>
  import { api } from "../lib/api.js";
  import { app } from "../lib/state.svelte.js";
  import ErrorPanel from "../components/ErrorPanel.svelte";
  import SignIn from "./SignIn.svelte";

  let { token, onsignedin } = $props();

  let tries = $state(0);
  let check = $derived((tries, api.checkLink(token)));
</script>

{#await check then link}
  <SignIn mode={link.kind} {token} {onsignedin} />
{:catch error}
  {#if error.status === 404}
    <div class="signin">
      <div class="signin-card">
        <h1>This link no longer works</h1>
        <p class="explain">
          A link works once, for seven days. A password reset link also ends when the password is
          changed. Ask an instance administrator for a new one.
        </p>
        <a href="/">{app.user ? "Back to the board" : "Sign in"}</a>
      </div>
    </div>
  {:else}
    <ErrorPanel {error} retry={() => tries++} />
  {/if}
{/await}
