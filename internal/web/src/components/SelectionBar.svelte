<script>
  import { fade } from "svelte/transition";
  import { moveMany, editMany } from "../lib/bulk.js";
  import { assigneeOptions, priorityOptions, bucketOptions } from "../lib/options.js";

  let { ids, states, onapplied, onclear } = $props();

  let count = $state(0);
  $effect.pre(() => { if (ids.length) count = ids.length; });
  const duration = matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 120;

  const move = async (only) => (await moveMany(ids, states, only)) && onapplied();
  const edit = async (field, options) => (await editMany(ids, field, options)) && onapplied();
</script>

<div class="selection-bar" transition:fade={{ duration }}>
  <span class="count">{count} selected</span>
  <button class="btn primary small" onclick={() => move((s) => s.role !== "rejected")}>Move to…</button>
  <button class="btn small" onclick={() => move((s) => s.role === "rejected")}>Reject…</button>
  <button class="btn small" onclick={() => edit("Assignee", assigneeOptions())}>Assignee</button>
  <button class="btn small" onclick={() => edit("Priority", priorityOptions())}>Priority</button>
  <button class="btn small" onclick={async () => edit("Bucket", await bucketOptions())}>Bucket</button>
  <button class="btn quiet small" style="margin-left:auto" onclick={onclear}>Clear</button>
</div>
