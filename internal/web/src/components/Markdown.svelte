<script>
  import { markdown } from "../lib/markdown.js";
  import { api } from "../lib/api.js";
  import { failure, openModal } from "../lib/ui.svelte.js";
  import { activeEditor, transfers } from "../lib/uploads.svelte.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import Gallery from "../dialogs/Gallery.svelte";

  let { text, item = null, anchors = false, class: cls = "", ...rest } = $props();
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
      const target = e.target.closest("[data-gallery-file]") || e.target;
      const path = target.dataset.galleryFile || target.dataset.mediaPath;
      const warning = document.createElement(path ? "button" : "span");
      warning.className = "media-warning";
      warning.textContent = `Media unavailable: ${label || "file"}`;
      if (path) {
        warning.type = "button";
        warning.dataset.galleryFile = path;
        warning.title = "Open gallery";
      }
      target.replaceWith(warning);
    };
    const showFile = async (e) => {
      const url = e.target.closest("[data-gallery-file]")?.dataset.galleryFile;
      if (!url) return;
      e.preventDefault();
      const owner = url.split("/")[1];
      const editor = activeEditor();
      try {
        const galleryItem = owner === "api" || owner === item?.identifier ? item : await api.lookupItem(owner);
        if (el.isConnected) openModal(Gallery, { item: galleryItem, editor, initialURL: url });
      } catch (err) { failure(err); }
    };
    el.addEventListener("error", missing, true);
    el.addEventListener("click", showFile);
    return { destroy: () => {
      el.removeEventListener("error", missing, true);
      el.removeEventListener("click", showFile);
    } };
  }
</script>

<div class="markdown {cls}" use:watch {...rest}>
  {#key media ? `${version}:${transfers.revision}` : ""}
    {@html markdown(text, anchors)}
  {/key}
</div>

<style>
  .markdown :global(video) { display:block; max-width:100%; max-height:65vh; margin:8px 0 }
  .markdown :global(.media-image) {
    display:inline-block; max-width:100%; padding:0; border:0; background:none; cursor:pointer;
  }
  .markdown :global(.media-warning) {
    display:inline-block; max-width:100%; padding:4px 8px; border:1px solid var(--alert);
    background:var(--alert-tint); color:var(--text); font:500 12px/1.5 var(--sans);
    overflow-wrap:anywhere; text-align:left;
  }
  .markdown :global(button.media-warning) { cursor:pointer }
  .markdown :global(button.media-warning:hover) { color:var(--alert) }
</style>
