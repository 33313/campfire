<script>
  import PriorityGlyph from "./PriorityGlyph.svelte";
  import BucketIcon from "./BucketIcon.svelte";
  import Avatar from "./Avatar.svelte";
  import Icon from "./Icon.svelte";
  import { colourOf, NAV } from "../lib/icons.js";
  import { whenDay, daysUntil } from "../lib/format.js";
  import { hug } from "../lib/hug.js";

  // A card carries six fields and no seventh: bucket, title, deadline,
  // priority, identifier, assignee. Labels never appear on one (SPEC.md §8.1).
  //
  // Rows: the title, the bucket, the deadline, then the identifier and the
  // assignee. The bucket and the deadline are drawn only when there is one.
  // The bucket wears its colour where it has one, so a column of cards is
  // sorted by eye without reading a title on each: on its border and its name,
  // never as a fill. A filled chip on most cards outshouts the one P1 tile.
  //
  // A drag is the board's: the card only says where the pointer went down.
  let { item, selected = false, focused = false, dragging = false,
         onpick, ongrab, onpreview, onmenu } = $props();

  let tint = $derived(colourOf(item.bucketColor));
  // A deadline three days away or less is drawn in the accent so it is seen
  // before it is missed, and one already past in the alert colour. A done
  // ticket's deadline is greyed out: there is nothing left to be late for.
  let done = $derived(item.stateRole === "final");
  let days = $derived(item.plannedEnd && !done ? daysUntil(item.plannedEnd) : null);
  let soon = $derived(days !== null && days >= 0 && days <= 3);
  let overdue = $derived(days !== null && days < 0);
</script>

<a class="card" class:selected class:focused class:dragging data-id={item.id}
  href="/{item.identifier}"
  onpointerdown={(e) => ongrab?.(item, e)}
  onmousedown={(e) => { if (e.metaKey || e.ctrlKey || e.shiftKey) e.preventDefault(); }}
  onclick={(e) => {
    // A modifier picks the card into the selection instead of opening it; the
    // router leaves modified clicks alone, so only the navigation is stopped.
    // Shift alone picks a range. The press above is stopped too, so the
    // browser selects no text on the way.
    if (e.metaKey || e.ctrlKey || e.shiftKey) { e.preventDefault(); onpick(item.id, e.shiftKey && !e.metaKey && !e.ctrlKey); }
    // A plain click previews the ticket beside the board; the identifier in
    // the preview is what opens the full view.
    else if (onpreview) { e.preventDefault(); onpreview(item); }
  }}
  oncontextmenu={(e) => {
    // The browser's own menu is about a link; this one is about a ticket.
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
