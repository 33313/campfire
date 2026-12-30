<script>
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";
  import { activeEditor } from "../lib/uploads.svelte.js";
  import { openGallery, prepareGallery } from "../lib/lazy.js";

  let { item = null, quiet = false } = $props();
  prepareGallery();
</script>

<button class="btn small" class:quiet onclick={() => openGallery({ item, editor: item && activeEditor() })}>
  <Icon body={NAV.picture} size={13} />
  <span>{item ? "Gallery" : "Unassigned media"}</span>
</button>
