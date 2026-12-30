<script>
  import { clearAway } from "../lib/bulk.js";
  import { NAV } from "../lib/icons.js";
  import Icon from "./Icon.svelte";
  import ScreenHeader from "./ScreenHeader.svelte";
  import SearchBox from "./SearchBox.svelte";
  import FilterBar from "./FilterBar.svelte";
  import SelectionBar from "./SelectionBar.svelte";
  import CardMenu from "./CardMenu.svelte";
  import ItemPreview from "./ItemPreview.svelte";
  import ErrorPanel from "./ErrorPanel.svelte";

  let { list, teamId, title, summary, drag, children, ...options } = $props();
  let team = $derived(list.data?.team ?? list.team);

  $effect(() => clearAway(() => { if (!drag.held) list.selected = []; }));
</script>

{#if list.error}
  <ErrorPanel error={list.error} retry={() => list.load()} />
{:else if list.data}
  <ScreenHeader {title} tab="{title} · {team.name}" sub="{team.shortCode} · {summary}">
    {#snippet right()}
      <SearchBox value={list.applied.text} {teamId}
                 onsearch={(t) => list.apply({ ...list.applied, text: t })} />
      <button class="btn primary" onclick={list.create}>
        <Icon body={NAV.plus} size={13} />
        <span>Create</span>
      </button>
    {/snippet}
  </ScreenHeader>

  <div class="toolbar">
    <div inert={list.selected.length > 0}>
      <FilterBar {teamId} applied={list.applied} apply={list.apply} {...options} />
    </div>
    {#if list.selected.length}
      <SelectionBar ids={list.selected} states={list.states}
                    onapplied={list.afterChange}
                    onclear={() => (list.selected = [])} />
    {/if}
  </div>

  <div class="preview-layout">
    <div class="body">
      {@render children()}
    </div>

    {#if list.focused}
      <ItemPreview item={list.focused.item} activity={list.focused.activity} onolder={list.previewOlder}
                   onclose={() => (list.focused = null)}
                   onchange={() => list.load()} />
    {/if}
  </div>

  {#if list.menu}
    <CardMenu ids={list.menu.ids} item={list.menu.item} states={list.states} x={list.menu.x} y={list.menu.y}
              onclose={() => (list.menu = null)}
              onapplied={list.afterChange} />
  {/if}
{/if}
