<script>
  import Dialog from "../components/Dialog.svelte";

  let { text, close } = $props();
</script>

<Dialog title="Copy by hand" {close}>
  {#snippet body()}
    <p class="explain">The browser didn't allow copying. Copy the selected text yourself.</p>
    <textarea class="input" rows={text.includes("\n") ? 8 : 2} readonly aria-label="Text to copy"
              value={text} onfocus={(e) => e.currentTarget.select()}></textarea>
  {/snippet}
  {#snippet footer()}
    <div class="actions">
      <button class="btn primary" onclick={() => close(true)}>Done</button>
    </div>
  {/snippet}
</Dialog>
