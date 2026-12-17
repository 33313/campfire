<script>
  import { untrack } from "svelte";

  import Dialog from "../components/Dialog.svelte";
  import LabelEditor from "../components/LabelEditor.svelte";
  import BucketPicker from "../components/BucketPicker.svelte";
  import { api } from "../lib/api.js";
  import { app } from "../lib/state.svelte.js";
  import { PRIORITY } from "../lib/icons.js";
  import { pictures } from "../lib/pictures.js";

  let { item, close } = $props();

  const fields = (it) => ({
    title: it.title, description: it.description || "", priority: it.priority,
    assigneeId: it.assigneeId || "", bucketId: it.bucketId || 0,
    labels: [...(it.labels || [])], labelDraft: "",
  });

  let source = $state(untrack(() => item));
  let old = $state(untrack(() => fields(item)));
  let made = $state(untrack(() => fields(item)));
  let invalid = $state(null);
  let busy = $state(false);

  const entered = (d) => JSON.stringify([d.title, d.description, +d.priority, +d.assigneeId || 0,
    d.bucketId, d.labels, d.labelDraft.trim()]);
  const blank = untrack(() => entered(fields(item)));
  let dirty = $derived(entered(old) !== blank || entered(made) !== blank);

  function addLabel(d, name) {
    const value = (name ?? d.labelDraft).trim();
    d.labelDraft = "";
    if (value && !d.labels.includes(value)) d.labels.push(value);
  }

  function changes(d, it) {
    const body = {};
    if (d.title !== it.title) body.title = d.title;
    if (d.description !== (it.description || "")) body.description = d.description;
    if (+d.priority !== it.priority) body.priority = +d.priority;
    if ((+d.assigneeId || 0) !== (it.assigneeId || 0)) body.assigneeId = +d.assigneeId || 0;
    if (d.bucketId !== (it.bucketId || 0)) body.bucketId = d.bucketId;
    return body;
  }

  async function step(side, fn) {
    try {
      await fn();
      return true;
    } catch (err) {
      invalid = { side, field: err.field || "", message: err.message };
      return false;
    }
  }

  async function updateSource() {
    const body = changes(old, source);
    if (Object.keys(body).length) {
      source = await api.updateItem(source.id, { ...body, version: source.version });
    }
    const had = source.labels || [];
    const added = old.labels.filter((n) => !had.includes(n));
    const removed = had.filter((n) => !old.labels.includes(n));
    for (const name of added) {
      await api.addLabel(source.id, name);
      source.labels = [...(source.labels || []), name];
    }
    for (const name of removed) {
      await api.removeLabel(source.id, name);
      source.labels = source.labels.filter((n) => n !== name);
    }
    if (added.length || removed.length) source = await api.getItem(source.id);
  }

  const shut = (value) => busy || close(value);

  async function split() {
    addLabel(old);
    addLabel(made);
    invalid = null;
    for (const [side, d] of [["old", old], ["new", made]]) {
      if (!d.title.trim()) {
        invalid = { side, field: "title", message: "A ticket needs a title." };
        return;
      }
    }
    busy = true;
    let created = null;
    const done = await step("old", updateSource) && await step("new", async () => {
      created = await api.createItem({
        kind: "ticket", teamId: source.teamId, title: made.title, description: made.description,
        priority: +made.priority, assigneeId: +made.assigneeId || 0, labels: made.labels,
        ...(made.bucketId && { bucketId: made.bucketId }),
        relations: [{ kind: "follows_up", toId: source.id }],
      });
    });
    busy = false;
    if (done) close(created);
  }
</script>

{#snippet complaint(side, field)}
  {#if invalid?.side === side && invalid.field === field}
    <span class="field-error">{invalid.message}</span>
  {/if}
{/snippet}

{#snippet form(d, side)}
  <label class="field">
    <span class="field-label">Title</span>
    <input class="input" class:error={invalid?.side === side && invalid.field === "title"}
           bind:value={d.title} />
    {@render complaint(side, "title")}
  </label>
  <label class="field">
    <span class="field-label">Description</span>
    <textarea class="input" rows="8" placeholder="Markdown. Paste or drop pictures."
              bind:value={d.description} use:pictures></textarea>
  </label>
  <div style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px">
    <label class="field">
      <span class="field-label">Priority</span>
      <select class="input" bind:value={d.priority}>
        {#each [1, 2, 3, 4] as p}<option value={p}>{PRIORITY[p].name}</option>{/each}
      </select>
    </label>
    <label class="field">
      <span class="field-label">Assignee</span>
      <select class="input" bind:value={d.assigneeId}>
        <option value="">Unassigned</option>
        {#each app.users as u}<option value={u.id}>{u.username}</option>{/each}
      </select>
    </label>
  </div>
  <div class="field">
    <span class="field-label">Bucket</span>
    <BucketPicker value={d.bucketId} invalid={invalid?.side === side && invalid.field === "bucketId"}
                  onpick={(id) => (d.bucketId = id)} />
  </div>
  <div class="field">
    <span class="field-label">Labels</span>
    <LabelEditor labels={d.labels} bind:draft={d.labelDraft} onadd={(name) => addLabel(d, name)}
                 onremove={(name) => d.labels.splice(d.labels.indexOf(name), 1)} />
  </div>
  {@render complaint(side, "")}
{/snippet}

<Dialog title="Split {item.identifier}" width="920px" {dirty} close={shut}>
  {#snippet body()}
    <div class="split-panes">
      <section aria-label={item.identifier}>
        <span class="eyebrow">{item.identifier}</span>
        {@render form(old, "old")}
      </section>
      <section aria-label="New ticket">
        <span class="eyebrow">New ticket</span>
        {@render form(made, "new")}
      </section>
    </div>
  {/snippet}
  {#snippet footer()}
    <div class="actions">
      <button class="btn" disabled={busy} onclick={() => shut(undefined)}>Cancel</button>
      <button class="btn primary" disabled={busy} onclick={split}>Split</button>
    </div>
  {/snippet}
</Dialog>
