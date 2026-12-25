<script>
  import { transfers, retry } from "../lib/uploads.svelte.js";

  let unfinished = $derived(transfers.files.filter((j) => !j.done));
  let failed = $derived(unfinished.filter((j) => j.error));
  let count = $derived(unfinished.length - failed.length);
  function leaving(e) {
    if (unfinished.length) e.preventDefault();
  }
</script>

<svelte:window onbeforeunload={leaving} />
{#if unfinished.length}
  <section class="uploads" aria-label="Uploads">
    <div class="line">
      <strong aria-live="polite">
        {count ? `Uploading ${count} file${count === 1 ? "" : "s"}` : "Upload failed"}
      </strong>
      <button class="btn small quiet" onclick={() => transfers.hidden = !transfers.hidden}>
        {transfers.hidden ? "Show" : "Hide"}
      </button>
    </div>
    {#if !transfers.hidden}
      {#each transfers.files as job (job)}
        <div class="line">
          <span class="filename" title={job.file.name}>{job.file.name}</span>
          {#if job.done}<span class="explain">Uploaded</span>
          {:else if job.error}
            <button class="btn small" onclick={() => retry(job)}>Retry</button>
            <button class="btn small quiet" onclick={() => transfers.files = unfinished.filter((j) => j !== job)}>Dismiss</button>
          {:else}
            <span class="mono">{Math.floor(job.progress * 100)}%</span>
          {/if}
        </div>
        {#if job.error}
          <div style="color:var(--alert)">{job.error}</div>
        {:else if !job.done}
          <div class="track"><div style:width={`${job.progress * 100}%`}></div></div>
        {/if}
      {/each}
      <div class="line">
        <span class="explain">Keep this tab open to finish uploading.</span>
        {#if failed.length > 1}
          <button class="btn small" onclick={() => failed.forEach(retry)}>Retry failed</button>
        {/if}
      </div>
    {/if}
  </section>
{/if}

<style>
  .uploads { position:fixed; right:22px; bottom:22px; width:380px; max-height:50vh; overflow:auto;
    z-index:90; padding:8px 14px; background:var(--surface); border:1px solid var(--border-strong) }
  .line { display:flex; align-items:center; justify-content:space-between; gap:8px; padding:5px 0 }
  .filename { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; flex:1 }
  .track { height:4px; background:var(--border) }
  .track div { height:100%; background:var(--accent) }
</style>
