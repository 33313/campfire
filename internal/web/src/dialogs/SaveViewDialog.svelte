<script>
  import { untrack } from "svelte";
  import Dialog from "../components/Dialog.svelte";
  import FilterEditor from "../components/FilterEditor.svelte";
  import { failure } from "../lib/ui.svelte.js";

  let { view = null, query: start = "", save, close } = $props();

  const from = untrack(() => view);
  let name = $state(from?.name ?? "");
  const opened = from ? from.query : untrack(() => start);
  let query = $state(opened);
  let draft = $state(opened);
  let pinBoard = $state(from ? from.pinBoard : true);
  let pinBacklog = $state(from ? from.pinBacklog : false);
  let error = $state(null);
  let busy = $state(false);

  async function submit() {
    busy = true;
    try {
      close(await save({ name: name.trim(), query: draft, pinBoard, pinBacklog }));
    } catch (err) {
      if (err.field === "query") error = { message: err.message, span: err.span, query: draft };
      else failure(err);
    } finally {
      busy = false;
    }
  }
</script>

<Dialog title={view ? "Edit view" : "Save as view"} dirty={draft !== opened} {close} wide>
  {#snippet body()}
    <p class="explain">
      {view ? "Changes apply to everyone."
        : "Anyone can turn it on; anyone in this team can edit or delete it."}
      Active views are combined with AND.
    </p>
    <label class="field">
      <span class="field-label">Name</span>
      <input class="input" placeholder="My open work" bind:value={name} />
    </label>
    <div class="field">
      <span class="field-label">Filter</span>
      <div class="filter-row">
        <FilterEditor value={query} bind:draft error={error?.query === draft ? error : null} onapply={(q) => { query = q; error = null; return { ok: true }; }} />
      </div>
    </div>
    {#if view?.missing?.length}
      <p class="explain" style="color:var(--alert)">
        Refers to something deleted, so it matches nothing: {view.missing.join(", ")}.
      </p>
    {/if}
    <label style="display:flex;gap:8px;align-items:center">
      <input class="check" type="checkbox" bind:checked={pinBoard} />
      <span>Pin to the board</span>
    </label>
    <label style="display:flex;gap:8px;align-items:center">
      <input class="check" type="checkbox" bind:checked={pinBacklog} />
      <span>Pin to the backlog</span>
    </label>
  {/snippet}
  {#snippet footer()}
    <span class="consequence">Stored as CSQL</span>
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>Cancel</button>
      <button class="btn primary" disabled={!name.trim() || busy} onclick={submit}>Save</button>
    </div>
  {/snippet}
</Dialog>
