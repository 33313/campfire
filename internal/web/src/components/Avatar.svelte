<script>
  import { initials } from "../lib/format.js";
  import { app } from "../lib/state.svelte.js";

  let { name = null, size = "" } = $props();
  let cls = $derived(size ? `avatar avatar-${size}` : "avatar");
  let src = $derived(name ? app.users.find((u) => u.username === name)?.avatar : null);
</script>

{#if src}
  <img class={cls} {src} alt="" title={name} />
{:else if name}
  <span class={cls} title={name}>{initials(name)}</span>
{:else}
  <span class="{cls} empty" title="Unassigned"></span>
{/if}
