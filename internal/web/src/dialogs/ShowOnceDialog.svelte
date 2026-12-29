<script>
  import Dialog from "../components/Dialog.svelte";
  import { toast } from "../lib/ui.svelte.js";

  let { title, explain, value, copyLabel = "Copy", install = "", close } = $props();

  const copy = (text) => { navigator.clipboard?.writeText(text); toast("Copied"); };
</script>

<Dialog {title} {close}>
  {#snippet body()}
    <p class="explain">{explain}</p>
    {#if value.includes("\n")}
      <textarea class="input" {value} rows={value.split("\n").length} readonly
                onclick={(e) => e.currentTarget.select()}></textarea>
    {:else}
      <input class="input" {value} readonly onclick={(e) => e.currentTarget.select()} />
    {/if}
    {#if install}
      <p class="explain" style="margin-top:14px">
        Or add it to Claude Code:
      </p>
      <input class="input" value={install} readonly onclick={(e) => e.currentTarget.select()} />
    {/if}
  {/snippet}
  {#snippet footer()}
    <div class="actions">
      {#if install}
        <button class="btn" onclick={() => copy(install)}>Copy command</button>
      {/if}
      <button class="btn" onclick={() => copy(value)}>{copyLabel}</button>
      <button class="btn primary" onclick={() => close(true)}>Done</button>
    </div>
  {/snippet}
</Dialog>
