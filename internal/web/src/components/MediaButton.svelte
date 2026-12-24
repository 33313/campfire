<script>
  import { api } from "../lib/api.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { activeEditor, transfers } from "../lib/uploads.svelte.js";
  import { openModal } from "../lib/ui.svelte.js";
  import Gallery from "../dialogs/Gallery.svelte";

  let { item = null } = $props();
  let count = $state(0);
  let version = 0;
  async function load() {
    const request = ++version;
    try {
      const result = await api.gallery(item?.id, 0, true);
      if (request === version) count = result.count;
    } catch { count = 0; }
  }
  $effect(() => {
    transfers.revision;
    item?.id;
    load();
    return onNotify(load, (n) => n.kind.startsWith("item.media_") && (!item || n.identifier === item.identifier));
  });
</script>

<button class="btn small" onclick={() => openModal(Gallery, { item, editor: item && activeEditor() })}>
  {item ? "Media" : "Unassigned media"} · {count}
</button>
