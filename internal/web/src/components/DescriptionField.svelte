<script>
  import Icon from "./Icon.svelte";
  import Markdown from "./Markdown.svelte";
  import { NAV } from "../lib/icons.js";
  import { pictures } from "../lib/pictures.js";
  import { draft } from "../lib/draft.svelte.js";

  let { item, save, style = "" } = $props();

  const description = draft(() => [item.id, item.description || ""]);
  let writing = $state(false);
  let saving = $state(false);
  async function submit() {
    if (saving) return;
    saving = true;
    const sent = description.value;
    try {
      const saved = await save({ description: sent });
      if (saved && description.value === sent) description.value = saved.description;
    } finally { saving = false; }
  }

  function focusIf(el, on) {
    if (on) { el.focus(); el.selectionStart = el.value.length; }
  }
</script>

<div>
  {#if description.base && !writing && !description.changed}
    <Markdown class="prose bare-read" {style} {item} text={description.base}
              tabindex="0" aria-label="Description" title="Click to edit"
              onclick={(e) => !e.target.closest("a, button, video") && (writing = true)}
              onkeydown={(e) => e.target === e.currentTarget && e.key === "Enter" && (e.preventDefault(), (writing = true))} />
  {:else}
    <textarea class="bare prose" rows="1" {style} aria-label="Description"
              placeholder="No description." bind:value={description.value} readonly={saving}
              use:focusIf={writing} use:pictures onblur={() => (writing = false)}
              onkeydown={(e) => e.key === "Escape" && description.discard()}
    ></textarea>
  {/if}
  {#if description.changed}
    <div class="field-actions">
      <button class="btn" title="Save description" aria-label="Save description" disabled={saving}
              onclick={submit}>
        <Icon body={NAV.save} size={12} />
      </button>
      <button class="btn" title="Discard" aria-label="Discard description"
              onclick={description.discard}>
        <Icon body={NAV.close} size={11} />
      </button>
    </div>
  {/if}
</div>
