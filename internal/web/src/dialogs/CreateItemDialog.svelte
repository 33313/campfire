<script>
  import { untrack } from "svelte";

  import Dialog from "../components/Dialog.svelte";
  import IconPicker from "../components/IconPicker.svelte";
  import Icon from "../components/Icon.svelte";
  import LabelEditor from "../components/LabelEditor.svelte";
  import BucketPicker from "../components/BucketPicker.svelte";
  import RelationList from "../components/RelationList.svelte";
  import ItemSearch from "../components/ItemSearch.svelte";
  import { mediaWrites } from "../lib/uploads.svelte.js";
  import { app } from "../lib/state.svelte.js";
  import { activeUsers, unlessDeactivated } from "../lib/options.js";
  import { PRIORITY, NAV, RELATION_LABELS } from "../lib/icons.js";
  import { pictures } from "../lib/pictures.js";

  let { team, states, kind = "ticket", from = null, close } = $props();

  let chosen = $state(untrack(() => kind));
  let icon = $state("bookmark");
  let color = $state("");
  let title = $state("");
  let description = $state("");
  let priority = $state(untrack(() => from?.priority ?? 3));
  let assigneeId = $state(untrack(() => unlessDeactivated(from?.assigneeId)));
  let bucketId = $state(untrack(() => from?.bucketId || 0));
  let plannedEnd = $state("");
  let labels = $state(untrack(() => [...(from?.labels || [])]));
  let labelDraft = $state("");
  let accepted = $state(false);
  let relations = $state([]);
  let relationKind = $state("blocks");
  let relationDraft = $state("");
  let acceptedState = $derived(states.find((s) => s.role === "accepted"));

  const entered = () => JSON.stringify([title, description, +priority, +assigneeId || 0, bucketId,
    plannedEnd, labels, labelDraft.trim(), relations, relationDraft.trim(), accepted, icon, color]);
  const blank = untrack(entered);
  let dirty = $derived(entered() !== blank);

  function addLabel(name) {
    const value = (name ?? labelDraft).trim();
    labelDraft = "";
    if (value && !labels.includes(value)) labels.push(value);
  }

  let invalid = $state(null);

  const clearIf = (field) => () => {
    if (invalid?.field === field) invalid = null;
  };

  function addRelation(other) {
    invalid = null;
    if (!relations.some((r) => r.id === other.id && r.kind === relationKind)) {
      relations.push({ kind: relationKind, id: other.id, identifier: other.identifier, title: other.title });
    }
  }

  let saving = $state(false);
  async function create() {
    if (saving) return;
    addLabel();
    invalid = null;
    if (relationDraft.trim()) {
      invalid = { field: "relations", message: "Pick the related item from the list, or clear the box." };
      return;
    }
    if (!title.trim()) {
      invalid = { field: "title", message: "An item needs a title." };
      return;
    }
    const body = {
      kind: chosen, teamId: team.id, title, description,
      priority: +priority, plannedEnd: plannedEnd || "", accepted,
      assigneeId: +assigneeId || 0, labels,
      relations: relations.map((r) => ({ kind: r.kind, toId: r.id })),
    };
    if (chosen === "bucket") { body.icon = icon; body.color = color; }
    else if (bucketId) body.bucketId = bucketId;
    saving = true;
    try {
      close(await mediaWrites.createItem(body));
    } catch (err) {
      invalid = { field: err.field === "media" ? "" : err.field || "", message: err.message };
    } finally {
      saving = false;
    }
  }
</script>

{#snippet complaint(field)}
  {#if invalid?.field === field}<span class="field-error" role="alert">{invalid.message}</span>{/if}
{/snippet}

<Dialog title={from ? `Clone ${from.identifier}` : `New item in ${team.name}`} {dirty} {close}>
  {#snippet body()}
    {#if !from}
      <div style="display:flex;gap:6px">
        {#each ["ticket", "bucket"] as k}
          <button class="chip" class:on={chosen === k} aria-pressed={chosen === k} onclick={() => (chosen = k)}>
            {k === "ticket" ? "Ticket" : "Bucket"}
          </button>
        {/each}
      </div>
    {/if}
    <label class="field">
      <span class="field-label">Title</span>
      <input class="input" class:error={invalid?.field === "title"} placeholder="What needs doing?"
             bind:value={title} oninput={clearIf("title")} />
      {@render complaint("title")}
    </label>
    <label class="field">
      <span class="field-label">Description</span>
      <textarea class="input" rows="4" placeholder="Markdown. Paste or drop pictures or videos."
                bind:value={description} use:pictures></textarea>
    </label>
    <div style="display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px">
      <label class="field">
        <span class="field-label">Priority</span>
        <select class="input" class:error={invalid?.field === "priority"} bind:value={priority}
                onchange={clearIf("priority")}>
          {#each [1, 2, 3, 4] as p}<option value={p}>{PRIORITY[p].name}</option>{/each}
        </select>
        {@render complaint("priority")}
      </label>
      <label class="field">
        <span class="field-label">Planned end</span>
        <input class="input" class:error={invalid?.field === "plannedEnd"} type="date"
               bind:value={plannedEnd} oninput={clearIf("plannedEnd")} />
        {@render complaint("plannedEnd")}
      </label>
      <div class="field">
        <span class="field-label">
          {chosen === "bucket" ? "Owner" : "Assignee"}
          <button type="button" class="pick-me" onclick={() => (assigneeId = app.user.id)}>(Me!)</button>
        </span>
        <select class="input" aria-label={chosen === "bucket" ? "Owner" : "Assignee"} bind:value={assigneeId}>
          <option value="">Unassigned</option>
          {#each activeUsers() as u}<option value={u.id}>{u.username}</option>{/each}
        </select>
      </div>
    </div>
    {#if chosen === "bucket"}
      <div class="field">
        <span class="field-label">Icon &amp; colour</span>
        <IconPicker {icon} {color} boxed onpick={(p) => { if ("icon" in p) icon = p.icon; else color = p.color; }} />
        {@render complaint("icon")}
        {@render complaint("color")}
      </div>
    {:else}
      <div class="field">
        <span class="field-label">Bucket</span>
        <BucketPicker value={bucketId} invalid={invalid?.field === "bucketId"}
                      onpick={(id) => { bucketId = id; clearIf("bucketId")(); }} />
        {@render complaint("bucketId")}
      </div>
    {/if}
    <div class="field">
      <span class="field-label">Labels</span>
      <LabelEditor {labels} bind:draft={labelDraft} onadd={addLabel}
                   onremove={(name) => labels.splice(labels.indexOf(name), 1)} />
    </div>
    <div class="field">
      <span class="field-label">Relations</span>
      {#if relations.length}
        <div>
          <RelationList {relations} compact links={false}
                        onremove={(r) => relations.splice(relations.indexOf(r), 1)} />
        </div>
      {/if}
      <div style="display:flex;gap:6px">
        <select class="input" aria-label="Relation kind" bind:value={relationKind}>
          {#each Object.entries(RELATION_LABELS) as [value, label]}<option {value}>{label}</option>{/each}
        </select>
        <ItemSearch bind:text={relationDraft} placeholder="A title, or {team.shortCode}-42"
                    invalid={invalid?.field === "relations"} onpick={addRelation} />
      </div>
      {@render complaint("relations")}
    </div>
    {@render complaint("")}
  {/snippet}
  {#snippet footer()}
    <label style="display:flex;gap:8px;align-items:center">
      <input class="check" type="checkbox" bind:checked={accepted} />
      <span>Mark as accepted</span>
      {#if acceptedState}<span class="eyebrow">→ {acceptedState.name}</span>{/if}
    </label>
    <div class="actions">
      <button class="btn" onclick={() => close(undefined)}>Cancel</button>
      <button class="btn primary" disabled={saving} onclick={create}>Create</button>
    </div>
  {/snippet}
</Dialog>
