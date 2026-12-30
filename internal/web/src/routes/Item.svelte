<script>

  import { mediaWrites } from "../lib/uploads.svelte.js";
  import { api, peek } from "../lib/api.js";
  import { app, followTeam } from "../lib/state.svelte.js";
  import { navigate } from "../lib/router.svelte.js";
  import { onNotify, touches } from "../lib/stream.svelte.js";
  import { nameTab } from "../lib/tab.svelte.js";
  import { openModal, toast, failure } from "../lib/ui.svelte.js";
  import { confirmed } from "../lib/confirm.js";
  import { copy } from "../lib/clipboard.js";
  import { FIND, assigneeOptions, priorityOptions } from "../lib/options.js";
  import { when, plural } from "../lib/format.js";
  import { fieldName, eventChange, actorName } from "../lib/events.svelte.js";
  import { ensure } from "../lib/catalog.svelte.js";
  import { pictures } from "../lib/pictures.js";
  import MediaButton from "../components/MediaButton.svelte";
  import { cloneItem } from "../lib/create.js";
  import { fetchActivity, loadOlder, older } from "../lib/activity.js";
  import { latest } from "../lib/latest.js";
  import { createPager } from "../lib/pages.js";
  import { holding } from "../lib/hold.js";
  import { NAV, PRIORITY } from "../lib/icons.js";

  import Icon from "../components/Icon.svelte";
  import Avatar from "../components/Avatar.svelte";
  import PriorityGlyph from "../components/PriorityGlyph.svelte";
  import BucketIcon from "../components/BucketIcon.svelte";
  import StatePip from "../components/StatePip.svelte";
  import StateBadge from "../components/StateBadge.svelte";
  import LabelEditor from "../components/LabelEditor.svelte";
  import Markdown from "../components/Markdown.svelte";
  import TitleField from "../components/TitleField.svelte";
  import DescriptionField from "../components/DescriptionField.svelte";
  import ErrorPanel from "../components/ErrorPanel.svelte";
  import LoadOlder from "../components/LoadOlder.svelte";
  import MoveDialog from "../dialogs/MoveDialog.svelte";
  import SplitDialog from "../dialogs/SplitDialog.svelte";
  import PickDialog from "../dialogs/PickDialog.svelte";
  import BucketDialog from "../dialogs/BucketDialog.svelte";
  import RelationList from "../components/RelationList.svelte";
  import PullRequestList from "../components/PullRequestList.svelte";
  import TeamMark from "../components/TeamMark.svelte";
  import RelationDialog from "../dialogs/RelationDialog.svelte";
  import FormDialog from "../dialogs/FormDialog.svelte";
  import IconPicker from "../components/IconPicker.svelte";

  let { identifier = null, bucketId = null } = $props();

  let item = $state(null);
  let canLinkPull = $derived(app.user?.isAdmin || app.teams.some((t) => t.teamId === item?.teamId));
  let activity = $state({
    itemId: 0, comments: { entries: [], total: 0 }, history: { entries: [], total: 0 },
  });
  let contents = $state(null);
  let error = $state(null);
  let tab = $state("comments");
  let newComment = $state("");
  let labelDraft = $state("");

  nameTab(() => (item ? `${item.identifier} ${item.title}` : identifier));

  const fetchItem = () => (bucketId ? api.getItem(bucketId) : api.lookupItem(identifier));
  const fetchRest = (it, shown) => [
    it.kind === "bucket" ? api.getBucketContents(it.id) : null, ...fetchActivity(it.id, shown)];

  function show(rest) {
    let comments, history;
    [contents, comments, history] = rest;
    activity = { itemId: item.id, comments, history };
  }

  const pager = createPager(() => load());
  const load = () => pager.during(reload);
  const ask = latest();

  async function reload() {
    const res = await ask(async (signal) => {
      const fresh = await fetchItem();
      if (signal.aborted) return;
      if (bucketId) { navigate(`/${fresh.identifier}`, true); return; }
      item = fresh;
      return Promise.all(fetchRest(item, activity));
    });
    if (res.superseded) return;
    error = res.error || null;
    if (res.value) show(res.value);
  }

  let activityPart = $state();
  const inPlace = holding(() => activityPart?.querySelector(".comment"));
  const showOlder = (name, place) => loadOlder(name, pager, () => activity, place).catch(failure);

  {
    const was = peek(fetchItem);
    const rest = was && peek(() => fetchRest(was));
    if (rest && !rest.includes(undefined)) {
      item = was;
      show(rest);
    }
  }

  load();
  ensure("bucket");
  $effect(() => followTeam(item?.teamId));
  let onPage = $derived(new Set([identifier, item?.identifier, item?.bucketIdentifier,
    ...(item?.relations || []).map((r) => r.identifier)]));
  $effect(() => onNotify(load, (n) => touches(n, onPage, item?.teamId)
    || (item?.kind === "bucket" && n.kind.startsWith("item.")),
    { reorders: (n) => n.identifier === item?.identifier && n.version > item.version }));

  let patching = Promise.resolve();
  function patch(body) {
    return (patching = patching.then(async () => {
      try {
        item = await mediaWrites.updateItem(item.id, { ...body, version: item.version });
        await load();
        return item;
      } catch (err) { failure(err); }
    }));
  }

  const guard = async (fn) => {
    try { await fn(); await load(); } catch (err) { failure(err); }
  };

  const withLabels = (fn) => guard(async () => {
    await fn();
    app.labels = (await api.listLabels()) || [];
  });

  let team = $derived(app.allTeams.find((t) => t.id === item?.teamId));
  let isBucket = $derived(item?.kind === "bucket");
  let progress = $derived(item?.progress || { done: 0, total: 0 });
  let percent = $derived(progress.total ? Math.round((progress.done / progress.total) * 100) : 0);
  let started = $derived(progress.total
    ? Math.round(((progress.accepted || 0) / progress.total) * 100) : 0);

  async function clone() {
    try { await cloneItem(item, load); } catch (err) { failure(err); }
  }

  async function split() {
    const created = await openModal(SplitDialog, { item });
    if (created) toast(`${created.identifier} created`);
    await load();
  }

  async function moveTo(only) {
    const states = await api.listWorkStates(item.teamId);
    const res = await openModal(MoveDialog, {
      states: only ? states.filter(only) : states, count: 1, identifiers: item.identifier,
    });
    if (!res) return;
    guard(() => api.moveItem(item.id, res.stateId, res.reason, res.note));
  }

  async function removeBucket() {
    const impact = await api.getItemImpact(item.id);
    const ok = await confirmed({
      title: `Delete ${item.identifier}, ${item.title}?`,
      lines: ["The bucket is deleted with its comments. Its tickets stay, without a bucket.",
        "The identifier is never reissued."],
      counts: [{ value: impact.items, label: "tickets" }, { value: impact.teams, label: "teams" }],
      confirmWord: item.identifier,
    });
    if (!ok) return;
    try {
      await api.deleteItem(item.id);
      toast("Deleted");
      navigate("/buckets");
    } catch (err) { failure(err); }
  }

  async function removeContent(it) {
    const ok = await confirmed({
      title: `Remove ${it.identifier} from ${item.title}?`,
      lines: ["The ticket itself stays. Anyone who can edit it can put it back."],
      reversible: true, action: "Remove",
    });
    if (ok) guard(() => mediaWrites.updateItem(it.id, { bucketId: 0 }));
  }

  async function addRelation() {
    const res = await openModal(RelationDialog, { item });
    if (res) guard(() => api.addRelation(item.id, res.other.id, res.kind));
  }

  async function addPullRequest() {
    const linked = await openModal(FormDialog, {
      title: "Link a pull request", action: "Link",
      fields: [{ name: "url", label: "Pull request URL", type: "url", placeholder: "https://github.com/owner/repo/pull/12" }],
      submit: ({ url }) => api.addManualPull(item.id, url),
    });
    if (linked) await load();
  }

  async function pickAssignee() {
    const picked = await openModal(PickDialog, {
      title: isBucket ? "Owner" : "Assignee", options: assigneeOptions(), find: FIND.Assignee,
    });
    if (picked !== undefined) patch({ assigneeId: picked });
  }

  async function pickBucket() {
    const picked = await openModal(BucketDialog, { value: item.bucketId || 0 });
    if (picked !== undefined) patch({ bucketId: picked });
  }

  async function pickPriority() {
    const picked = await openModal(PickDialog, { title: "Priority", options: priorityOptions() });
    if (picked !== undefined) patch({ priority: picked });
  }

  async function editComment(c) {
    const res = await openModal(FormDialog, {
      title: "Edit your comment",
      submit: ({ body }) => mediaWrites.updateComment(c.id, body),
      fields: [{ name: "body", label: "Comment", type: "textarea", value: c.body, pictures: true }],
    });
    if (res) await load();
  }

  let posting = $state(false);
  async function addComment() {
    if (!newComment.trim() || posting) return;
    const body = newComment;
    posting = true;
    await guard(async () => {
      await mediaWrites.addComment(item.id, body);
      if (newComment === body) newComment = "";
    });
    posting = false;
  }

  async function deleteComment(c) {
    const who = c.authorId === app.user.id ? "your" : `${c.authorName}'s`;
    if (await confirmed({ title: `Delete ${who} comment?`, lines: ["It disappears for everyone."] })) {
      await guard(() => mediaWrites.deleteComment(c.id));
    }
  }

</script>

{#if error}
  <ErrorPanel {error} retry={load} />
{:else if item}
  <header class="screen-header">
    <nav class="crumbs">
      {#if team}
        <a href="/t/{team.id}/board">{team.name}</a>
        <span>/</span>
      {/if}
      <a href={isBucket ? "/buckets" : team ? `/t/${team.id}/board` : "/"}>
        {isBucket ? "Buckets" : "Board"}
      </a>
      <span>/</span>
      <span class="here">{item.identifier}</span>
    </nav>
  </header>

  <div class="body">
    <div class="detail">
      <div class="detail-main">
        <h1>
          {#if isBucket}<span><BucketIcon name={item.icon} size={18} color={item.color} /></span>{/if}
          <div><TitleField {item} save={patch} /></div>
          {#if isBucket}<span class="state-badge">bucket</span>{/if}
        </h1>

        <div class="byline">
          <span title="Created {when(item.createdAt, true)}. Updated {when(item.updatedAt, true)}.">
            Created {when(item.createdAt)}, updated {when(item.updatedAt)}
          </span>
          <div class="item-actions">
            <button class="btn quiet small"
                    onclick={() => copy(`${location.origin}/${item.identifier}`, "Link copied")}>
              <Icon body={NAV.link} size={13} /><span>Copy link</span>
            </button>
            <MediaButton {item} quiet />
            {#if !isBucket}
              <button class="btn quiet small" onclick={clone}>
                <Icon body={NAV.clone} size={13} /><span>Clone</span>
              </button>
              <button class="btn quiet small" onclick={split}>
                <Icon body={NAV.split} size={13} /><span>Split</span>
              </button>
            {/if}
            <button class="btn quiet small" onclick={() => moveTo((s) => s.role === "rejected")}>
              <Icon body={NAV.close} size={13} /><span>Reject</span>
            </button>
            {#if isBucket && app.user.isAdmin}
              <button class="btn quiet small warn" onclick={removeBucket}>
                <Icon body={NAV.trash} size={13} /><span>Delete</span>
              </button>
            {/if}
          </div>
        </div>

        <DescriptionField {item} save={patch} />

        {#if isBucket}
          <section class="part">
            <div class="part-head">
              <h2>Tickets</h2>
              {#if progress.total}
                <span>{progress.done} of {progress.total} done, {progress.accepted || 0} accepted</span>
              {/if}
            </div>
            {#if progress.total}
              <div class="progress">
                <i style="width:{percent}%"></i>
                <i class="accepted" style="width:{started}%"></i>
              </div>
            {/if}
            {#each contents || [] as g}
              <div class="team-group">
                <TeamMark team={g.team} />
                <span>{g.team.name}</span>
                {#if contents.length > 1}
                  <span class="ident">
                    {g.items.filter((i) => i.stateRole === "final" || i.stateRole === "rejected").length}
                    / {g.items.length} done
                  </span>
                {/if}
              </div>
              {#each g.items as it}
                <div class="relation-row">
                  <PriorityGlyph level={it.priority} />
                  <a class="ident" style="width:84px;flex:0 0 84px" href="/{it.identifier}">
                    {it.identifier}
                  </a>
                  <span class="relation-title">{it.title}</span>
                  <StateBadge name={it.stateName} role={it.stateRole} />
                  <Avatar name={it.assigneeName} />
                  <button class="btn quiet small" title="Remove from this bucket"
                          aria-label="Remove {it.identifier} from this bucket" onclick={() => removeContent(it)}>
                    <Icon body={NAV.close} size={11} />
                  </button>
                </div>
              {/each}
            {:else}
              <div class="part-empty">No tickets.</div>
            {/each}
          </section>
        {/if}

        <section class="part">
          <div class="part-head">
            <h2>Relations</h2>
            <button class="btn quiet small" aria-label="Add relation" onclick={addRelation}>
              <Icon body={NAV.plus} size={11} /><span>Add</span>
            </button>
          </div>
          <RelationList relations={item.relations} onremove={(r) => guard(() => api.removeRelation(r.id))} />

          {#if item.pullRequests?.length || canLinkPull}
            <div class="part-head">
              <h2>Pull requests</h2>
              {#if canLinkPull}
                <button class="btn quiet small" aria-label="Link pull request" onclick={addPullRequest}>
                  <Icon body={NAV.plus} size={11} /><span>Link</span>
                </button>
              {/if}
            </div>
            <PullRequestList pullRequests={item.pullRequests || []}
                             onremove={canLinkPull ? (p) => guard(() => api.removeManualPull(item.id, p.id)) : null} />
          {/if}
        </section>

        <section class="part" bind:this={activityPart}>
          <div class="tabs">
            <button class="tab" class:on={tab === "comments"} aria-pressed={tab === "comments"} onclick={() => (tab = "comments")}>
              <span>Comments</span><span class="count">{activity.comments.total}</span>
            </button>
            <button class="tab" class:on={tab === "history"} aria-pressed={tab === "history"} onclick={() => (tab = "history")}>
              <span>History</span><span class="count">{activity.history.total}</span>
            </button>
          </div>

          {#if tab === "comments"}
            {#if older(activity.comments) > 0}
              <LoadOlder label="Load {older(activity.comments)} older" onclick={() => showOlder("comments", inPlace)} />
            {/if}
            {#each activity.comments.entries as c (c.id)}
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
                        <button class="btn quiet small" aria-label="Edit comment" onclick={() => editComment(c)}>
                          <Icon body={NAV.pen} size={12} /><span>Edit</span>
                        </button>
                      {/if}
                      <button class="btn quiet small" aria-label="Delete comment" onclick={() => deleteComment(c)}>
                        <Icon body={NAV.trash} size={12} /><span>Delete</span>
                      </button>
                    </div>
                  {/if}
                </div>
              </div>
            {:else}
              <div class="part-empty">No comments yet.</div>
            {/each}
            <div class="composer">
              <Avatar name={app.user.username} size="comment" />
              <div>
                <textarea rows="2" placeholder="Write a comment…" aria-label="Comment"
                          bind:value={newComment} use:pictures></textarea>
                <div class="composer-foot">
                  <button class="btn small {newComment.trim() ? 'primary' : 'quiet'}"
                          disabled={posting || !newComment.trim()} onclick={addComment}>Comment</button>
                </div>
              </div>
            </div>
          {:else}
            {#each activity.history.entries as e (e.seq)}
              <div class="change">
                {#if e.oldValue || e.newValue}<b>{fieldName(e)}</b> {eventChange(e)}
                {:else}<b>{eventChange(e)}</b>{/if}
                <small>
                  {actorName(e)}, {when(e.at, true)}{#if e.agentName}, <span>agent: {e.agentName}</span>{/if}
                </small>
              </div>
            {:else}
              <div class="part-empty">No history.</div>
            {/each}
            {#if older(activity.history) > 0}
              <LoadOlder label="Load {older(activity.history)} older" onclick={() => showOlder("history")} />
            {/if}
          {/if}
        </section>
      </div>

      <aside class="detail-side">
        <dl class="props">
          <dt>State</dt>
          <dd>
            <button class="aside-control" onclick={() => moveTo(null)}>
              <StatePip role={item.stateRole} />
              <span>{item.stateName}</span>
              <Icon body={NAV.chevron} size={11} color="var(--faint)" />
            </button>
          </dd>
          {#if item.rejectReason}
            <dt>Rejected as</dt>
            <dd>
              <div class="reason">
                <span>{item.rejectReason}</span>
                {#if item.rejectNote}<span class="none">{item.rejectNote}</span>{/if}
              </div>
            </dd>
          {/if}
          <dt>Priority</dt>
          <dd>
            <button class="aside-control" onclick={pickPriority}>
              <PriorityGlyph level={item.priority} />
              <span>{PRIORITY[item.priority].name}</span>
              <Icon body={NAV.chevron} size={11} color="var(--faint)" />
            </button>
          </dd>
          <dt>{isBucket ? "Owner" : "Assignee"}</dt>
          <dd>
            <button class="aside-control" onclick={pickAssignee}>
              <Avatar name={item.assigneeName} />
              <span>{item.assigneeName || "Unassigned"}</span>
              <Icon body={NAV.chevron} size={11} color="var(--faint)" />
            </button>
          </dd>
          <dt>Reporter</dt>
          <dd>
            <Avatar name={item.reporterName} />
            <a href="/users/{encodeURIComponent(item.reporterName)}">{item.reporterName}</a>
          </dd>
          {#if isBucket}
            <dt>Team</dt>
            <dd>
              <TeamMark team={team || { shortCode: item.teamShortCode }} size={20} />
              <span>{team ? team.name : item.teamShortCode}</span>
            </dd>
            <dt>Icon</dt>
            <dd><IconPicker icon={item.icon} color={item.color} onpick={patch} /></dd>
          {:else}
            <dt>Bucket</dt>
            <dd>
              {#if item.bucketIdentifier}
                <a class="aside-control" href="/{item.bucketIdentifier}" title="{item.bucketIdentifier} {item.bucketTitle}">
                  <BucketIcon name={item.bucketIcon} size={14} color={item.bucketColor} />
                  <span>{item.bucketTitle}</span>
                </a>
                <button class="btn quiet" aria-label="Change bucket" title="Change bucket" onclick={pickBucket}>
                  <Icon body={NAV.chevron} size={11} color="var(--faint)" />
                </button>
              {:else}
                <button class="aside-control" onclick={pickBucket}>
                  <span class="none">No bucket</span>
                  <Icon body={NAV.chevron} size={11} color="var(--faint)" />
                </button>
              {/if}
            </dd>
          {/if}
          <dt>Labels</dt>
          <dd>
            <LabelEditor labels={item.labels || []} bind:draft={labelDraft}
                         onadd={(name) => withLabels(() => api.addLabel(item.id, name))}
                         onremove={(name) => withLabels(() => api.removeLabel(item.id, name))} />
          </dd>
          <dt>Planned end</dt>
          <dd>
            <input class="bare" class:none={!item.plannedEnd} type="date" aria-label="Planned end" value={item.plannedEnd || ""}
                   onchange={(e) => patch({ plannedEnd: e.currentTarget.value })} />
          </dd>
          <dt>Actual start</dt>
          <dd>
            {#if item.actualStart}<span>{when(item.actualStart)}</span>
            {:else}<span class="none">None</span>{/if}
          </dd>
          {#if item.actualEnd}
            <dt>Actual end</dt>
            <dd><span>{when(item.actualEnd)}</span></dd>
          {/if}
        </dl>
      </aside>
    </div>
  </div>
{/if}
