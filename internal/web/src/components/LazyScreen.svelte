<script>
  import { untrack } from "svelte";
  import { loadScreen } from "../lib/lazy.js";
  import ErrorPanel from "./ErrorPanel.svelte";

  let { source } = $props();
  const loading = untrack(() => loadScreen(source));
</script>

{#await loading then Screen}
  <Screen />
{:catch error}
  <ErrorPanel {error} retry={() => location.reload()} />
{/await}
