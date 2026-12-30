<script>
  import PriorityGlyph from "./PriorityGlyph.svelte";
  import BucketIcon from "./BucketIcon.svelte";
  import Avatar from "./Avatar.svelte";
  import Icon from "./Icon.svelte";
  import { colourOf, NAV } from "../lib/icons.js";
  import { whenDay, daysUntil } from "../lib/format.js";
  import { hug } from "../lib/hug.js";
  import { REORDER_KEYS } from "../lib/reorder.js";

  let { item, selected = false, focused = false, dragging = false,
         onpick, ongrab, onreorder, onpreview, onmenu } = $props();

  let tint = $derived(colourOf(item.bucketColor));
  let done = $derived(item.stateRole === "final");
  let days = $derived(item.plannedEnd && !done ? daysUntil(item.plannedEnd) : null);
  let soon = $derived(days !== null && days >= 0 && days <= 3);
  let overdue = $derived(days !== null && days < 0);
</script>

<a class="card" class:selected class:focused class:dragging data-id={item.id}
  href="/{item.identifier}" aria-keyshortcuts={onreorder ? REORDER_KEYS : null}
  onkeydown={(e) => onreorder?.(e, item)}
  onpointerdown={(e) => ongrab?.(item, e)}
  onmousedown={(e) => { if (e.metaKey || e.ctrlKey || e.shiftKey) e.preventDefault(); }}
  onclick={(e) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey) { e.preventDefault(); onpick(item.id, e.shiftKey && !e.metaKey && !e.ctrlKey); }
    else if (onpreview) { e.preventDefault(); onpreview(item); }
  }}
  oncontextmenu={(e) => {
    if (!onmenu) return;
    e.preventDefault();
    onmenu(item, e.clientX, e.clientY);
  }}
  ondragstart={(e) => e.preventDefault()}>

  <p class="card-title">{item.title}</p>
  {#if item.bucketIdentifier}
    <span class="card-bucket" title="{item.bucketIdentifier}  {item.bucketTitle}" use:hug={item.bucketTitle}
          style={tint ? `border-color:${tint};color:${tint}` : ""}>
      <BucketIcon name={item.bucketIcon} size={10} color={item.bucketColor} />
      <span class="name">{item.bucketTitle}</span>
    </span>
  {/if}
  {#if item.plannedEnd}
    <span class="card-deadline" class:soon class:overdue class:done title="Planned end">
      <Icon body={NAV.calendar} size={12} /><span>{whenDay(item.plannedEnd)}</span>
    </span>
  {/if}
  <div class="card-foot">
    <PriorityGlyph level={item.priority} />
    <span class="ident">{item.identifier}</span>
    <span style="margin-left:auto"><Avatar name={item.assigneeName} /></span>
  </div>
</a>
