<script>

  import { untrack } from "svelte";
  import { editView, deleteView } from "../lib/views.js";

  let { view, x, y, onclose } = $props();

  const target = untrack(() => view);
  let el = $state(null);

  $effect(() => {
    el.querySelector("button").focus();
    const away = (e) => { if (!el?.contains(e.target)) onclose(); };
    const key = (e) => e.key === "Escape" && onclose();
    addEventListener("pointerdown", away, true);
    addEventListener("keydown", key);
    return () => {
      removeEventListener("pointerdown", away, true);
      removeEventListener("keydown", key);
    };
  });

  const top = $derived(Math.min(y, innerHeight - 110));

  function run(fn) {
    onclose();
    fn(target);
  }
</script>

<div class="card-menu" role="menu" bind:this={el} style="left:{x}px;top:{top}px">
  <span class="menu-head">{target.name}</span>
  <button class="team-option" role="menuitem" onclick={() => run(editView)}>Edit…</button>
  <span class="menu-rule"></span>
  <button class="team-option" role="menuitem" style="color:var(--alert)" onclick={() => run(deleteView)}>Delete…</button>
</div>
