<script>
  import { app } from "../lib/state.svelte.js";
  import { mediaWrites } from "../lib/uploads.svelte.js";
  import { openModal, failure } from "../lib/ui.svelte.js";
  import { confirmed } from "../lib/confirm.js";
  import { older } from "../lib/activity.js";
  import { holding } from "../lib/hold.js";
  import { pictures } from "../lib/pictures.js";
  import { when } from "../lib/format.js";
  import { NAV } from "../lib/icons.js";
  import Avatar from "./Avatar.svelte";
  import Icon from "./Icon.svelte";
  import LoadOlder from "./LoadOlder.svelte";
  import Markdown from "./Markdown.svelte";
  import FormDialog from "../dialogs/FormDialog.svelte";

  let { item, comments, draft = $bindable(""), compact = false, onolder, onchange } = $props();

  let list = $state();
  const inPlace = holding(() => list?.querySelector(".comment"));

  const guard = async (fn) => {
    try { await fn(); await onchange(); } catch (err) { failure(err); }
  };

  let posting = $state(false);
  async function add() {
    if (!draft.trim() || posting) return;
    const body = draft;
    posting = true;
    await guard(async () => {
      await mediaWrites.addComment(item.id, body);
      if (draft === body) draft = "";
    });
    posting = false;
  }

  async function edit(c) {
    const saved = await openModal(FormDialog, {
      title: "Edit your comment",
      submit: ({ body }) => mediaWrites.updateComment(c.id, body),
      fields: [{ name: "body", label: "Comment", type: "textarea", value: c.body, pictures: true }],
    });
    if (saved) await onchange();
  }

  async function remove(c) {
    const who = c.authorId === app.user.id ? "your" : `${c.authorName}'s`;
    if (await confirmed({ title: `Delete ${who} comment?`, lines: ["It disappears for everyone."] })) {
      await guard(() => mediaWrites.deleteComment(c.id));
    }
  }
</script>

<div class:aside-activity={compact} bind:this={list}>
  {#if older(comments) > 0}
    <LoadOlder label="Load {older(comments)} older" onclick={() => onolder("comments", inPlace)} />
  {/if}
  {#each comments.entries as c (c.id)}
    <div class="comment">
      <Avatar name={c.authorName} size="comment" />
      <div>
        <div class="comment-meta">
          <b><a href="/users/{c.authorName}">{c.authorName}</a></b>
          <time>{when(c.createdAt, true)}</time>
          {#if c.updatedAt > c.createdAt}<span>edited</span>{/if}
        </div>
        <Markdown class="comment-body" {item} text={c.body} />
        {#if c.authorId === app.user.id || app.user.isAdmin}
          <div class="comment-tools">
            {#if c.authorId === app.user.id}
              <button class="btn quiet small" aria-label="Edit comment" onclick={() => edit(c)}>
                <Icon body={NAV.pen} size={12} /><span>Edit</span>
              </button>
            {/if}
            <button class="btn quiet small" aria-label="Delete comment" onclick={() => remove(c)}>
              <Icon body={NAV.trash} size={12} /><span>Delete</span>
            </button>
          </div>
        {/if}
      </div>
    </div>
  {:else}
    <div class="part-empty">No comments yet.</div>
  {/each}
</div>
<div class="composer">
  <Avatar name={app.user.username} size="comment" />
  <div>
    <textarea rows="2" placeholder="Write a comment…" aria-label="Comment"
              bind:value={draft} use:pictures></textarea>
    <div class="composer-foot">
      <button class="btn small {draft.trim() ? 'primary' : 'quiet'}"
              disabled={posting || !draft.trim()} onclick={add}>Comment</button>
    </div>
  </div>
</div>
