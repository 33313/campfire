<script>
  import { markdown } from "../lib/markdown.js";
  import { transfers } from "../lib/uploads.svelte.js";
  import { onNotify } from "../lib/stream.svelte.js";

  let { text, anchors = false, class: cls = "", ...rest } = $props();
  let version = $state(0);
  let media = $derived(/\/media\/|\/api\/images\//.test(text));
  $effect(() => {
    if (!media) return;
    return onNotify(() => version++, (n) => n.kind.startsWith("item.media_") &&
      (text.includes(`/${n.identifier}/media/`) || text.includes("/api/images/")));
  });
  function watch(el) {
    const missing = (e) => {
      if (!e.target.matches("img,video")) return;
      const label = e.target.alt || e.target.getAttribute("aria-label");
      e.target.replaceWith(document.createTextNode(`Media unavailable: ${label || "file"}`));
    };
    el.addEventListener("error", missing, true);
    return { destroy: () => el.removeEventListener("error", missing, true) };
  }
</script>

<div class="markdown {cls}" use:watch {...rest}>
  {#key media ? `${version}:${transfers.revision}` : ""}
    {@html markdown(text, anchors)}
  {/key}
</div>

<style>
  .markdown :global(video) { display:block; max-width:100%; max-height:65vh; margin:8px 0 }
</style>
