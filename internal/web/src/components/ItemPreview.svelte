<script module>
  import { mediaWrites } from "../lib/uploads.svelte.js";
  import { api } from "../lib/api.js";
  import { fetchActivity, older } from "../lib/activity.js";

  export async function fetchPreview(id, shown) {
    const [item, comments, history] = await Promise.all([api.getItem(id), ...fetchActivity(id, shown)]);
    return { item, activity: { itemId: id, comments, history } };
  }
</script>

<script>

  import Icon from "./Icon.svelte";
  import Avatar from "./Avatar.svelte";
  import BucketIcon from "./BucketIcon.svelte";
  import PriorityGlyph from "./PriorityGlyph.svelte";
  import Markdown from "./Markdown.svelte";
  import TitleField from "./TitleField.svelte";
  import DescriptionField from "./DescriptionField.svelte";
  import MediaButton from "./MediaButton.svelte";
  import { openModal, failure } from "../lib/ui.svelte.js";
  import { FIND, assigneeOptions, priorityOptions } from "../lib/options.js";
  import { fieldName, eventChange, actorName } from "../lib/events.svelte.js";
  import { ensure } from "../lib/catalog.svelte.js";
  import { pictures } from "../lib/pictures.js";
  import { when } from "../lib/format.js";
  import { NAV, PRIORITY } from "../lib/icons.js";
  import PickDialog from "../dialogs/PickDialog.svelte";
  import BucketDialog from "../dialogs/BucketDialog.svelte";
  import RelationList from "./RelationList.svelte";
  import PullRequestList from "./PullRequestList.svelte";
  import MoveDialog from "../dialogs/MoveDialog.svelte";
  import LoadOlder from "./LoadOlder.svelte";
  import { holding } from "../lib/hold.js";

  let { item: it, activity, onclose, onchange, onolder } = $props();

  let commentList = $state();
  const inPlace = holding(() => commentList?.querySelector(".aside-comment"));

  let tab = $state("comments");
  let newComment = $state("");
  let posting = $state(false);
  ensure("bucket");

  async function addComment() {
    if (!newComment.trim() || posting) return;
    const body = newComment;
    posting = true;
    try {
      await mediaWrites.addComment(it.id, body);
      if (newComment === body) newComment = "";
      await onchange();
    } catch (err) { failure(err); }
    finally { posting = false; }
  }

  async function patch(body) {
    try {
      const saved = await mediaWrites.updateItem(it.id, { ...body, version: it.version });
      await onchange();
      return saved;
    } catch (err) { failure(err); }
  }

  async function pick(title, options, then) {
    const picked = await openModal(PickDialog, { title, options: await options, find: FIND[title] });
    if (picked !== undefined) patch(then(picked));
  }

  async function pickBucket() {
    const picked = await openModal(BucketDialog, { value: it.bucketId || 0 });
    if (picked !== undefined) patch({ bucketId: picked });
  }

  async function move() {
    try {
      const states = await api.listWorkStates(it.teamId);
      const res = await openModal(MoveDialog, { states, identifiers: it.identifier });
      if (!res) return;
      await api.moveItem(it.id, res.stateId, res.reason, res.note);
      await onchange();
    } catch (err) { failure(err); }
  }
</script>

<aside class="detail-aside">
  <div style="display:flex;align-items:center;gap:8px">
    <PriorityGlyph level={it.priority} />
    <a class="ident" style="color:var(--accent)" href="/{it.identifier}">{it.identifier}</a>
    <MediaButton item={it} />
    <button class="btn quiet small" style="margin-left:auto" aria-label="Close" onclick={onclose}>
      <Icon body={NAV.close} size={11} />
    </button>
  </div>
  <TitleField item={it} save={patch}
              style="font-size:17px;font-weight:600;letter-spacing:-0.008em;color:var(--bright)" />
  <DescriptionField item={it} save={patch} style="font-size:14px" />
  <div class="aside-rule"></div>
  <div class="aside-field">
    <span class="field-label">State</span>
    <button class="aside-control" onclick={move}>
      <span>{it.stateName}</span>
      <Icon body={NAV.chevron} size={11} color="var(--faint)" />
    </button>
  </div>
  <div class="aside-pair">
    <div class="aside-field">
      <span class="field-label">Assignee</span>
      <button class="aside-control"
              onclick={() => pick("Assignee", assigneeOptions(), (v) => ({ assigneeId: v }))}>
        <Avatar name={it.assigneeName} />
        <span>{it.assigneeName || "Unassigned"}</span>
      </button>
    </div>
    <div class="aside-field">
      <span class="field-label">Priority</span>
      <button class="aside-control"
              onclick={() => pick("Priority", priorityOptions(), (v) => ({ priority: v }))}>
        <PriorityGlyph level={it.priority} />
        <span>{PRIORITY[it.priority].name}</span>
      </button>
    </div>
  </div>
  <div class="aside-pair">
    <div class="aside-field">
      <span class="field-label">Reporter</span>
      <div class="aside-value"><Avatar name={it.reporterName} /><span>{it.reporterName}</span></div>
    </div>
    <div class="aside-field">
      <span class="field-label">Planned end</span>
      <div class="aside-value">
        <input class="bare" style="height:34px" type="date" aria-label="Planned end"
               value={it.plannedEnd || ""}
               onchange={(e) => patch({ plannedEnd: e.currentTarget.value })} />
      </div>
    </div>
  </div>
  {#if it.kind !== "bucket"}
    <div class="aside-field">
      <span class="field-label">Bucket</span>
      <div style="display:flex;gap:6px">
        {#if it.bucketIdentifier}
          <a class="aside-control" href="/{it.bucketIdentifier}">
            <BucketIcon name={it.bucketIcon} size={13} color={it.bucketColor} />
            <span>{it.bucketTitle}</span>
            <span class="note">{it.bucketIdentifier}</span>
          </a>
          <button class="btn quiet" style="height:34px" aria-label="Change bucket"
                  title="Change bucket" onclick={pickBucket}>
            <Icon body={NAV.pen} size={13} />
          </button>
        {:else}
          <button class="aside-control" onclick={pickBucket}>
            <span>No bucket</span>
            <Icon body={NAV.chevron} size={11} color="var(--faint)" />
          </button>
        {/if}
      </div>
    </div>
  {/if}
  {#if it.labels?.length}
    <div class="aside-rule"></div>
    <div style="display:flex;gap:6px;flex-wrap:wrap">
      {#each it.labels as name}<span class="label-chip">{name}</span>{/each}
    </div>
  {/if}
  {#if it.relations?.length}
    <div class="aside-field">
      <span class="field-label">Relations</span>
      <div><RelationList relations={it.relations} compact /></div>
    </div>
  {/if}
  {#if it.pullRequests?.length}
    <div class="aside-field">
      <span class="field-label">Pull requests</span>
      <div><PullRequestList pullRequests={it.pullRequests} compact /></div>
    </div>
  {/if}

  <div class="tabs aside-tabs">
    <button class="tab" class:on={tab === "comments"} aria-pressed={tab === "comments"} onclick={() => (tab = "comments")}>
      <span>Comments</span><span class="count">{activity.comments.total}</span>
    </button>
    <button class="tab" class:on={tab === "history"} aria-pressed={tab === "history"} onclick={() => (tab = "history")}>
      <span>History</span><span class="count">{activity.history.total}</span>
    </button>
  </div>

  {#if tab === "comments"}
    <div class="aside-activity" bind:this={commentList}>
      {#if older(activity.comments) > 0}
        <LoadOlder label="Load {older(activity.comments)} older" onclick={() => onolder("comments", inPlace)} />
      {/if}
      {#each activity.comments.entries as c (c.id)}
        <div class="aside-comment">
          <div class="comment-meta">
            <Avatar name={c.authorName} />
            <b><a href="/users/{c.authorName}">{c.authorName}</a></b>
            <time>{when(c.createdAt)}</time>
          </div>
          <Markdown class="comment-body" item={it} text={c.body} />
        </div>
      {:else}
        <div class="explain">No comments yet.</div>
      {/each}
    </div>
    <div>
      <textarea class="input" rows="2" placeholder="Write a comment…" aria-label="Comment"
                style="width:100%" bind:value={newComment} use:pictures></textarea>
      <button class="btn primary" disabled={posting} style="margin-top:6px" onclick={addComment}>Comment</button>
    </div>
  {:else}
    <div class="aside-activity">
      {#each activity.history.entries as e (e.seq)}
        <div class="aside-event">
          <span class="field-label">{fieldName(e)}</span>
          <span class="aside-event-value">
            {eventChange(e)}
          </span>
          <span class="ident">{actorName(e)} · {when(e.at)}</span>
        </div>
      {:else}
        <div class="explain">No history.</div>
      {/each}
      {#if older(activity.history) > 0}
        <LoadOlder label="Load {older(activity.history)} older" onclick={() => onolder("history")} />
      {/if}
    </div>
  {/if}
</aside>
