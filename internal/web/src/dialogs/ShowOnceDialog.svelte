<script>
  import Dialog from "../components/Dialog.svelte";
  import { toast } from "../lib/ui.svelte.js";
  import { writeClipboard } from "../lib/clipboard.js";

  let { title, explain, value, copyLabel = "Copy", install = "", close } = $props();
  let valueField = $state();
  let installField = $state();

  async function copy(field) {
    if (await writeClipboard(field.value)) return toast("Copied");
    field.select();
    toast("The browser didn't allow copying. Copy the selected text yourself.", "alert");
  }
</script>

<Dialog {title} {close}>
  {#snippet body()}
    <p class="explain">{explain}</p>
    {#if value.includes("\n")}
      <textarea class="input" {value} rows={value.split("\n").length} readonly bind:this={valueField}
                onclick={(e) => e.currentTarget.select()}></textarea>
    {:else}
      <input class="input" {value} readonly bind:this={valueField} onclick={(e) => e.currentTarget.select()} />
    {/if}
    {#if install}
      <p class="explain" style="margin-top:14px">
        Or add it to Claude Code:
      </p>
      <input class="input" value={install} readonly bind:this={installField} onclick={(e) => e.currentTarget.select()} />
    {/if}
  {/snippet}
  {#snippet footer()}
    <div class="actions">
      {#if install}
        <button class="btn" onclick={() => copy(installField)}>Copy command</button>
      {/if}
      <button class="btn" onclick={() => copy(valueField)}>{copyLabel}</button>
      <button class="btn primary" onclick={() => close(true)}>Done</button>
    </div>
  {/snippet}
</Dialog>
