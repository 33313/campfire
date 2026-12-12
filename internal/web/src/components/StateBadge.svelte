<script>
  import StatePip from "./StatePip.svelte";

  let { name, role = null } = $props();
</script>

<span class="state-badge {role === 'final' ? 'final' : role === 'rejected' ? 'rejected' : ''}">
  {#if role === "final" || role === "rejected"}<StatePip {role} />{/if}
  <span>{name}</span>
</span>
