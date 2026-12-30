<script>
  import Dialog from "../components/Dialog.svelte";

  let { title, lines = [], counts = null, confirmWord = null, filenames = [], cancel = "Cancel",
        reversible = false, consequence = reversible ? "Can be undone" : "Can't be undone",
        action = "Delete", close } = $props();

  let typed = $state("");
  let wrong = $state(false);

  function confirm() {
    if (confirmWord && typed.trim() !== confirmWord) { wrong = true; return; }
    close(true);
  }
</script>

<Dialog {title} destructive {close}>
  {#snippet body()}
    {#each lines as line}<p class="explain">{line}</p>{/each}
    {#if filenames.length}
      <div style="max-height:200px;overflow:auto">
        {#each filenames as name}
          <div title={name} style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{name}</div>
        {/each}
      </div>
    {/if}
    {#if counts}
      <div class="count-block">
        {#each counts as c}<b>{c.value}</b><span>{c.label}</span>{/each}
      </div>
    {/if}
    {#if confirmWord}
      <label class="field">
        <span class="field-label">Type {confirmWord} to confirm</span>
        <input class="input" class:error={wrong} placeholder={confirmWord} bind:value={typed} />
      </label>
    {/if}
  {/snippet}
  {#snippet footer()}
    <span class="consequence">{consequence}</span>
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>{cancel}</button>
      <button class="btn destructive" onclick={confirm}>{action}</button>
    </div>
  {/snippet}
</Dialog>
