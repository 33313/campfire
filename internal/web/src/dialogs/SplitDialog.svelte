<script>
  import { mediaWrites, offerDeletion } from "../lib/uploads.svelte.js";
  import { untrack } from "svelte";

  import Dialog from "../components/Dialog.svelte";
  import LabelEditor from "../components/LabelEditor.svelte";
  import BucketPicker from "../components/BucketPicker.svelte";
  import RelationList from "../components/RelationList.svelte";
  import ItemSearch from "../components/ItemSearch.svelte";
  import { api } from "../lib/api.js";
  import { activeUsers, unlessDeactivated } from "../lib/options.js";
  import { PRIORITY, RELATION_LABELS } from "../lib/icons.js";
  import { pictures } from "../lib/pictures.js";

  let { item, close } = $props();

  const fields = (it, relations) => ({
    title: it.title, description: it.description || "", priority: it.priority,
    assigneeId: it.assigneeId || "", bucketId: it.bucketId || 0,
    labels: [...(it.labels || [])], labelDraft: "",
    relations, relationKind: "blocks", relationDraft: "",
  });
  const held = (it) => (it.relations || []).map((r) => ({
    kind: r.kind, id: r.itemId, identifier: r.identifier, title: r.title, relationId: r.id,
  }));
  const opened = untrack(() => held(item));
  const followUp = untrack(() => [{ kind: "follows_up", id: item.id, identifier: item.identifier, title: item.title }]);

  let source = $state(untrack(() => item));
  let old = $state(untrack(() => fields(item, held(item))));
  let made = $state(untrack(() => ({ ...fields(item, []), assigneeId: unlessDeactivated(item.assigneeId) })));
  let invalid = $state(null);
  let busy = $state(false);

  const entered = (d) => JSON.stringify([d.title, d.description, +d.priority, +d.assigneeId || 0,
    d.bucketId, d.labels, d.labelDraft.trim(), d.relations, d.relationDraft.trim()]);
  const blank = { old: untrack(() => entered(old)), made: untrack(() => entered(made)) };
  let dirty = $derived(entered(old) !== blank.old || entered(made) !== blank.made);

  function addLabel(d, name) {
    const value = (name ?? d.labelDraft).trim();
    d.labelDraft = "";
    if (value && !d.labels.includes(value)) d.labels.push(value);
  }

  function addRelation(d, side, other) {
    if (invalid?.side === side && invalid.field === "relations") invalid = null;
    const shown = side === "new" ? [...followUp, ...d.relations] : d.relations;
    if (!shown.some((r) => r.id === other.id && r.kind === d.relationKind)) {
      d.relations.push({ kind: d.relationKind, id: other.id, identifier: other.identifier, title: other.title });
    }
  }

  async function relateSource() {
    const same = (a) => (b) => a.id === b.id && a.kind === b.kind;
    const had = held(await api.getItem(source.id));
    for (const r of had) {
      if (opened.some(same(r)) && !old.relations.some(same(r))) await api.removeRelation(r.relationId);
    }
    for (const r of old.relations) {
      if (!opened.some(same(r)) && !had.some(same(r))) await api.addRelation(source.id, r.id, r.kind);
    }
    source = await api.getItem(source.id);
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
      const shown = ["title", "bucketId", "relations"].includes(err.field);
      invalid = { side, field: shown ? err.field : "", message: err.message };
      return false;
    }
  }

  const unused = new Map();
  async function updateSource() {
    const body = changes(old, source);
    if (Object.keys(body).length) {
      source = await mediaWrites.updateItem(source.id, { ...body, version: source.version },
        (files) => files.forEach((f) => unused.set(f.id, f)));
      if (body.description !== undefined) old.description = source.description;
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

  function shut(value) {
    if (busy) return;
    close(value);
    offerDeletion([...unused.values()].filter((f) =>
      !source.description?.includes(f.url) && !value?.description?.includes(f.url)));
  }

  async function split() {
    addLabel(old);
    addLabel(made);
    invalid = null;
    for (const [side, d] of [["old", old], ["new", made]]) {
      if (!d.title.trim()) {
        invalid = { side, field: "title", message: "A ticket needs a title." };
        return;
      }
      if (d.relationDraft.trim()) {
        invalid = { side, field: "relations", message: "Pick the related item from the list, or clear the box." };
        return;
      }
    }
    busy = true;
    let created = null;
    const done = await step("old", async () => {
      await updateSource();
      await relateSource();
    }) && await step("new", async () => {
      created = await mediaWrites.createItem({
        kind: "ticket", teamId: source.teamId, title: made.title, description: made.description,
        priority: +made.priority, assigneeId: +made.assigneeId || 0, labels: made.labels,
        ...(made.bucketId && { bucketId: made.bucketId }),
        relations: [...followUp, ...made.relations].map((r) => ({ kind: r.kind, toId: r.id })),
      });
    });
    busy = false;
    if (done) shut(created);
  }
</script>

{#snippet complaint(side, field)}
  {#if invalid?.side === side && invalid.field === field}
    <span class="field-error" role="alert">{invalid.message}</span>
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
        {#each activeUsers(side === "old" ? item.assigneeId : 0) as u}<option value={u.id}>{u.username}</option>{/each}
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
  <div class="field">
    <span class="field-label">Relations</span>
    {#if d.relations.length || side === "new"}
      <div>
        {#if side === "new"}<RelationList relations={followUp} compact links={false} />{/if}
        <RelationList relations={d.relations} compact links={false}
                      onremove={(r) => d.relations.splice(d.relations.indexOf(r), 1)} />
      </div>
    {/if}
    <div style="display:flex;gap:6px">
      <select class="input" aria-label="Relation kind" bind:value={d.relationKind}>
        {#each Object.entries(RELATION_LABELS) as [value, label]}<option {value}>{label}</option>{/each}
      </select>
      <ItemSearch bind:text={d.relationDraft} exclude={side === "old" ? [item.id] : []}
                  placeholder="A title, or {item.teamShortCode}-42"
                  invalid={invalid?.side === side && invalid.field === "relations"}
                  onpick={(other) => addRelation(d, side, other)} />
    </div>
    {@render complaint(side, "relations")}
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
