<script>
  import Dialog from "../components/Dialog.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import { api } from "../lib/api.js";
  import { app } from "../lib/state.svelte.js";
  import { failure, openModal, toast } from "../lib/ui.svelte.js";
  import { when } from "../lib/format.js";
  import { onNotify } from "../lib/stream.svelte.js";
  import { acceptedName, insert, queue, transfers } from "../lib/uploads.svelte.js";

  let { item, editor, initialURL = "", close } = $props();
  let files = $state([]);
  let picked = $state(null);
  let unused = $state(false);
  let canUpload = $state(false);
  let loaded = $state(false);
  let input = $state();
  let replacement = $state();
  let request = 0;
  const free = (file) => !file.references.length;
  let visible = $derived(unused ? files.filter(free) : files);
  let file = $derived(visible.find((f) => picked === null
    ? f.url === initialURL || initialURL === `/api/images/${f.id}`
    : f.id === picked) || visible[0]);
  let references = $derived([...new Set(file?.references.map((ref) => ref.identifier))]);
  let recovery = $derived(Boolean(file?.contentType));
  let replacementTypes = $derived(recovery ? file.contentType : /\.(mp4|webm)$/i.test(file?.name || "")
    ? "video/mp4,video/webm" : "image/png,image/jpeg,image/gif,image/webp");
  const size = (n) => n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.ceil(n / 1024)} KB`;
  const markdown = (f) => `![${f.name}](${f.url})`;
  function downloadName(f) {
    const ext = f.contentType.split("/")[1];
    if (!ext || (ext === "jpeg" && f.name.endsWith(".jpg"))) return f.name;
    return f.name.replace(/\.[^.]+$/, `.${ext}`);
  }

  async function load() {
    const mine = ++request;
    try {
      const list = [];
      for (;;) {
        const page = await api.gallery(item?.id, list.at(-1)?.id);
        if (mine !== request) return;
        canUpload = page.canUpload;
        list.push(...page.files);
        if (!page.files.length || list.length >= page.count) break;
      }
      files = list;
      loaded = true;
    } catch (err) { loaded = true; failure(err); }
  }
  $effect(() => {
    transfers.revision;
    load();
    return onNotify(load, (n) => /^(item|comment)\./.test(n.kind));
  });

  function upload() {
    for (const f of input.files) if (acceptedName(f)) queue(f, null, item.id);
    input.value = "";
    unused = false;
  }
  function recover(f) {
    const source = replacement.files[0];
    if (source && acceptedName(source)) queue(source, { id: f.id, url: f.url, replace: true });
    replacement.value = "";
  }
  async function remove(f) {
    const used = f.references.length;
    const ok = await openModal(ConfirmDialog, {
      title: "Delete file?", filenames: [f.name],
      lines: used ? [`${used} reference${used === 1 ? "" : "s"} will show missing media. The text will be kept.`] : [],
      consequence: "Deletion is permanent.",
    });
    if (!ok) return;
    try {
      await api.deleteMedia([f.id], !!used);
      transfers.revision++;
    } catch (err) { failure(err); }
  }
  async function copy(text) {
    try { await navigator.clipboard.writeText(text); toast("Copied"); }
    catch { window.prompt("Copy this text", text); }
  }
</script>

<Dialog title={item ? `Gallery · ${item.identifier}` : "Unassigned media"} width="880px" {close}>
  {#snippet body()}
    <div class="tools">
      <button class="btn small" aria-pressed={!unused} onclick={() => unused = false}>All {files.length}</button>
      <button class="btn small" aria-pressed={unused} onclick={() => unused = true}>Unused {files.filter(free).length}</button>
      {#if canUpload}
        <input hidden type="file" multiple bind:this={input} onchange={upload} accept="image/png,image/jpeg,image/gif,image/webp,video/mp4,video/webm" />
        <button class="btn primary" style="margin-left:auto" onclick={() => input.click()}>Upload</button>
      {/if}
    </div>
    {#if file}
      <div class="gallery">
        <div class="files">
          {#each visible as f (f.id)}
            <button class="entry" aria-pressed={file.id === f.id} onclick={() => picked = f.id}>
              {#if f.status === "ready" && f.url && f.contentType.startsWith("image/")}
                <img src={f.url} alt="" loading="lazy" />
              {:else}
                <span class="symbol">{f.status === "ready" ? "▶" : "—"}</span>
              {/if}
              <span class="clip" title={f.name}>{f.name}<br />
                <span class="explain">{size(f.size)} · {f.uploader}{free(f) ? " · Unused" : ""}</span>
              </span>
            </button>
          {/each}
        </div>
        <div class="viewer">
          <div class="preview">
            {#key file.id}
              {#if file.status !== "ready" || !file.url}
                {file.status === "pending" ? "Upload incomplete" : "Media unavailable"}
              {:else if file.contentType.startsWith("video/")}
                <video src={file.url} controls preload="metadata"><track kind="captions" /></video>
              {:else}
                <img src={file.url} alt={file.name} />
              {/if}
            {/key}
          </div>
          <strong>{file.name}</strong>
          <div class="explain">{file.contentType} · {size(file.size)} · {file.uploader} · {when(file.createdAt, true)}</div>
          <div class="refs explain">
            {#if references.length}
              Referenced in:
              {#each references as identifier, i}
                <a href="/{identifier}" onclick={() => close()}>{identifier}</a>{i < references.length - 1 ? ", " : ""}
              {/each}
            {:else}
              No references
            {/if}
          </div>
          <div class="tools">
            {#if file.status !== "ready" && file.url && app.user.id === file.uploaderId}
              <input hidden type="file" accept={replacementTypes} bind:this={replacement} onchange={() => recover(file)} />
              <button class="btn small" onclick={() => replacement.click()}>{recovery ? "Recover original file" : "Choose a replacement file"}</button>
            {/if}
            {#if file.url && file.status === "ready"}
              <a class="btn small" download={downloadName(file)} href={file.url} target="_blank" rel="noopener">Download</a>
              <button class="btn small" onclick={() => copy(location.origin + file.url)}>Copy link</button>
              <button class="btn small" onclick={() => copy(markdown(file))}>Copy Markdown</button>
              {#if editor?.isConnected}
                <button class="btn small" onclick={() => { insert(editor, markdown(file)); close(); }}>Insert</button>
              {/if}
            {/if}
            {#if app.user.isAdmin || app.user.id === file.uploaderId}
              <button class="btn small" style="margin-left:auto;color:var(--alert)" onclick={() => remove(file)}>Delete</button>
            {/if}
          </div>
        </div>
      </div>
    {:else}
      <div class="empty-note">{!loaded ? "Loading…" : unused ? "No unused files." : "No media yet."}</div>
    {/if}
  {/snippet}
</Dialog>

<style>
  .tools { display:flex; align-items:center; gap:6px; flex-wrap:wrap }
  [aria-pressed=true] { border-color:var(--accent); color:var(--accent); background:var(--accent-tint-weak) }
  .gallery { display:grid; grid-template-columns:34% 1fr; gap:16px; margin-top:14px }
  .files { max-height:54vh; overflow:auto; border:1px solid var(--border) }
  .entry { display:flex; width:100%; gap:10px; align-items:center; padding:10px; text-align:left;
    background:transparent; color:inherit; border:0; border-bottom:1px solid var(--border); cursor:pointer }
  .entry[aria-pressed=true] { background:var(--accent-tint-weak); box-shadow:inset 2px 0 var(--accent) }
  .entry:hover { background:var(--bar) }
  .entry img,.symbol { width:64px; height:46px; flex-shrink:0; object-fit:contain; background:var(--sunk) }
  .symbol { display:grid; place-items:center }
  .clip { overflow:hidden; white-space:nowrap; text-overflow:ellipsis }
  .viewer { min-width:0; overflow-wrap:anywhere }
  .preview { margin-bottom:12px; height:min(34vh,300px); display:grid; place-items:center; background:var(--sunk) }
  .preview img,.preview video { max-width:100%; max-height:min(34vh,300px) }
  .refs { max-height:80px; overflow:auto; margin:10px 0 }
</style>
