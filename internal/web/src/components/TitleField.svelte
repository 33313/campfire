<script>
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";
  import { draft } from "../lib/draft.svelte.js";

  let { item, save, style = "" } = $props();

  const title = draft(() => [item.id, item.title]);

  function commit() {
    title.value = title.value.replace(/\s*\n\s*/g, " ");
    if (!title.value.trim()) title.discard();
    else if (title.changed) save({ title: title.value });
  }
</script>

<div>
  <textarea class="bare" rows="1" aria-label="Title" bind:value={title.value} {style}
            onkeydown={(e) => {
              if (e.key === "Enter") { e.preventDefault(); commit(); }
              else if (e.key === "Escape") title.discard();
            }}></textarea>
  {#if title.changed}
    <div class="field-actions">
      <button class="btn" title="Save title" aria-label="Save title" onclick={commit}>
        <Icon body={NAV.save} size={12} />
      </button>
      <button class="btn" title="Discard" aria-label="Discard title" onclick={title.discard}>
        <Icon body={NAV.close} size={11} />
      </button>
    </div>
  {/if}
</div>
