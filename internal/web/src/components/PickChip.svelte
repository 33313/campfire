<script>
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";

  let { title, value, onclick } = $props();
</script>

<button class="chip" class:on={!!value} aria-label={value ? `Clear ${title.toLowerCase()}: ${value}` : null}
        aria-haspopup={value ? null : "dialog"} {onclick}>
  <span>{value || title}</span>
  <Icon body={value ? NAV.close : NAV.chevron} size={10} />
</button>
