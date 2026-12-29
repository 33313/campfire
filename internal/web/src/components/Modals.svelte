<script>
  import { modals, closeModal } from "../lib/ui.svelte.js";
</script>

{#each modals as entry, i (entry.id)}
  {@const Body = entry.component}
  <div style="display:contents" inert={i < modals.length - 1}>
    <Body {...entry.props} close={(v) => closeModal(entry, v)} />
  </div>
{/each}
