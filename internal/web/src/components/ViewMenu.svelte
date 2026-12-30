<script>

  import { untrack, tick } from "svelte";
  import { editView, deleteView } from "../lib/views.js";
  import { openMenu } from "../lib/dismiss.js";

  let { view, x, y, onclose } = $props();

  const target = untrack(() => view);
  let el = $state(null);

  $effect(() => {
    return openMenu(el, onclose);
  });

  const top = $derived(Math.min(y, innerHeight - 110));

  async function run(fn) {
    onclose();
    await tick();
    fn(target);
  }
</script>

<div class="card-menu" role="menu" aria-label={target.name} bind:this={el} style="left:{x}px;top:{top}px">
  <span class="menu-head">{target.name}</span>
  <button class="team-option" role="menuitem" onclick={() => run(editView)}>Edit…</button>
  <span class="menu-rule"></span>
  <button class="team-option" role="menuitem" style="color:var(--alert)" onclick={() => run(deleteView)}>Delete…</button>
</div>
