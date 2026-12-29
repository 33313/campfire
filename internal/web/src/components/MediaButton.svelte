<script>
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";
  import { activeEditor } from "../lib/uploads.svelte.js";
  import { openModal } from "../lib/ui.svelte.js";
  import Gallery from "../dialogs/Gallery.svelte";

  let { item = null, quiet = false } = $props();
</script>

<button class="btn small" class:quiet onclick={() => openModal(Gallery, { item, editor: item && activeEditor() })}>
  <Icon body={NAV.picture} size={13} />
  <span>{item ? "Gallery" : "Unassigned media"}</span>
</button>
