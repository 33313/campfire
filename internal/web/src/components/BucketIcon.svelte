<script>
  import Icon from "./Icon.svelte";
  import { BUCKET_ICONS, colourOf } from "../lib/icons.js";
  import { app } from "../lib/state.svelte.js";

  let { name, size = 11, color = null } = $props();
  let custom = $derived(BUCKET_ICONS[name] ? null : app.customIcons[name]);
  let body = $derived(custom?.body || BUCKET_ICONS[name] || BUCKET_ICONS.bookmark);
  let viewBox = $derived(custom?.viewBox || "0 0 16 16");
  let stroke = $derived(1.5 * Number(viewBox.split(" ")[2]) / 16);
  let colour = $derived(colourOf(color) || "var(--muted-soft)");
</script>

<Icon {body} {size} {stroke} {viewBox} color={colour} />
