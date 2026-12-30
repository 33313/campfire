<script>
  import { untrack } from "svelte";
  import FilterChip from "./FilterChip.svelte";
  import DayChip from "./DayChip.svelte";
  import QueryBox from "./QueryBox.svelte";
  import CsqlHelp from "./CsqlHelp.svelte";
  import { FIELD, parse, toBasic, fromBasic } from "../lib/csql.js";
  import { staleAll } from "../lib/catalog.svelte.js";
  import { dismiss, under } from "../lib/dismiss.js";

  let { value = "", onapply, draft = $bindable(""), error: given = null } = $props();

  const SHOWN = ["assignee", "state", "label", "bucket", "priority"];
  const MORE = ["reporter", "team", "kind", "created", "started", "completed", "due"];
  const TITLES = { assignee: "Assignee", reporter: "Reporter", label: "Label", bucket: "Bucket",
    priority: "Priority", state: "State", team: "Team", kind: "Kind", created: "Created", started: "Started",
    completed: "Completed", due: "Due" };

  const chipsOf = (q) => { try { return toBasic(parse(q)); } catch { return null; } };

  let basic = $derived(chipsOf(value));
  let mode = $state(untrack(() => (chipsOf(value) ? "chips" : "raw")));
  let refused = $state(null);
  let notice = $state("");
  let pending = false;
  let added = $state([]);
  let error = $derived(refused && (mode === "chips" || refused.query === draft) ? refused : given);

  let previous = untrack(() => value);
  $effect(() => {
    const v = value;
    untrack(() => {
      const edited = mode === "raw" && draft.trim() !== previous.trim() && draft.trim() !== v.trim();
      previous = v;
      if (edited) return;
      draft = v;
      refused = null;
      if (mode === "chips" && !chipsOf(v)) mode = "raw";
    });
  });

  let unapplied = $derived(mode === "raw" && draft.trim() !== value.trim());

  let fields = $derived([...SHOWN, ...MORE.filter((f) => basic?.[f] || added.includes(f))]);
  let more = $derived(MORE.filter((f) => !fields.includes(f)));

  async function apply(q) {
    const outcome = await onapply(q);
    if (outcome.error) {
      staleAll();
      refused = { message: outcome.error.message, span: outcome.error.span, query: q };
    } else if (outcome.ok) {
      refused = null;
    }
    return outcome;
  }

  function set(field, v) {
    const next = { ...basic };
    const empty = !v || (v.plus && !v.plus.length && !v.minus.length);
    if (empty) delete next[field];
    else next[field] = v;
    apply(fromBasic(next));
  }

  async function toChips() {
    if (unapplied) {
      const showable = chipsOf(draft);
      const outcome = showable ? await apply(draft) : null;
      if (!outcome?.ok) {
        notice = "Not applied. Discard it to go back to the chips.";
        pending = true;
        return;
      }
    } else if (!chipsOf(value)) {
      notice = "The chips can't show this query.";
      return;
    }
    notice = "";
    mode = "chips";
  }

  function discard() {
    const back = pending;
    draft = value;
    refused = null;
    if (back) toChips();
  }

  async function clearToChips() {
    if ((await apply("")).ok) { notice = ""; mode = "chips"; }
  }

  let moreButton = $state(null);
  let morePanel = $state(null);
  let moreOpen = $state(false);
  let moreAt = $state({ left: 0, top: 0 });
  $effect(() => {
    if (!moreOpen) return;
    return dismiss(() => [morePanel, moreButton], () => (moreOpen = false));
  });
</script>

<button class="btn quiet small mode" aria-pressed={mode === "raw"}
        title={mode === "raw" ? "Back to the filter chips" : "Write the filter in CSQL"}
        onclick={() => (mode === "raw" ? toChips() : ((draft = value), (mode = "raw")))}>
  &lt;/&gt;
</button>

{#if mode === "chips"}
  {#each fields as f (f)}
    {#if FIELD[f].day}
      <DayChip field={f} title={TITLES[f]} value={basic?.[f] || null} onchange={(v) => set(f, v)} />
    {:else}
      <FilterChip field={f} title={TITLES[f]} plus={basic?.[f]?.plus || []} minus={basic?.[f]?.minus || []}
                  onchange={(v) => set(f, v)} />
    {/if}
  {/each}
  {#if more.length}
    <button class="btn quiet small" bind:this={moreButton} aria-expanded={moreOpen} aria-haspopup="menu"
            onclick={() => { moreAt = under(moreButton, 180); moreOpen = !moreOpen; }}>+ More</button>
  {/if}
  {#if value}
    <button class="btn quiet small" onclick={() => { added = []; apply(""); }}>Clear</button>
  {/if}
  {#if error}<span class="filter-error" role="alert">{error.message}</span>{/if}
{:else}
  <QueryBox bind:value={draft} {error} onenter={apply} ontype={() => { notice = ""; pending = false; }} />
  <CsqlHelp />
  {#if unapplied}
    <button class="btn quiet small" title="Revert to the applied filter" onclick={discard}>Discard</button>
  {/if}
  {#if notice}
    <span class="filter-error" role="alert">{notice}</span>
    {#if !unapplied && value}
      <button class="btn quiet small" onclick={clearToChips}>Clear filter</button>
    {/if}
  {/if}
{/if}

{#if moreOpen}
  <div class="pop filter-pop" role="menu" aria-label="More filters" bind:this={morePanel} style="left:{moreAt.left}px;top:{moreAt.top}px">
    {#each more as f (f)}
      <button class="tri" role="menuitem" onclick={() => { added = [...added, f]; moreOpen = false; }}>
        <span class="tri-label">{TITLES[f]}</span>
      </button>
    {/each}
  </div>
{/if}
