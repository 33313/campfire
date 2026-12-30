<script>
  import BucketIcon from "./BucketIcon.svelte";
  import Icon from "./Icon.svelte";
  import { BUCKET_ICON_GROUPS, BUCKET_COLOURS, NAV, colourOf, contrast } from "../lib/icons.js";
  import { dismiss, under } from "../lib/dismiss.js";
  import { app } from "../lib/state.svelte.js";

  let { icon, color = "", boxed = false, onpick } = $props();

  const NAMES = { planning: "Planning", signals: "Signals", work: "Work", places: "Places" };
  const WIDTH = 374;

  let field = $state(null);
  let panel = $state(null);
  let open = $state(false);
  let at = $state({ left: 0, top: 0 });
  let hex = $state("");

  const looks = $derived(app.appearance);
  const groups = $derived([
    ...Object.entries(BUCKET_ICON_GROUPS)
      .filter(([g, set]) => !looks.hiddenGroups.includes(g) || icon in set)
      .map(([g, set]) => ({ id: g, name: NAMES[g], keys: Object.keys(set) })),
    ...app.iconSets
      .filter((set) => !set.hidden || set.icons.some((i) => i.key === icon))
      .map((set) => ({ id: `set-${set.id}`, name: set.name, keys: set.icons.map((i) => i.key) })),
  ]);
  const colours = $derived(looks.colorMode === "off" ? [] : Object.entries(BUCKET_COLOURS)
    .filter(([name]) => !looks.hiddenColors.includes(name) || name === color));
  const own = $derived(color?.startsWith("#") ? color : "");

  const typed = $derived(colourOf(hex.trim().toLowerCase()));
  let surface = $state("#1a1715");
  const ratio = $derived(typed ? contrast(typed, surface) : null);

  function show() {
    const s = getComputedStyle(document.documentElement).getPropertyValue("--surface").trim().toLowerCase();
    if (/^#[0-9a-f]{6}$/.test(s)) surface = s;
    hex = own;
    at = under(field, WIDTH);
    open = true;
  }

  $effect(() => {
    if (!open) return;
    const h = panel.offsetHeight;
    if (at.top + h > innerHeight - 8) {
      at = { ...at, top: Math.max(8, field.getBoundingClientRect().top - 4 - h) };
    }
    panel?.querySelector(".icon-option.on, .icon-option")?.focus();
    return dismiss(() => [panel, field], () => (open = false));
  });
</script>

<button class={boxed ? "input icon-field" : "aside-control"} bind:this={field}
        aria-haspopup="dialog" aria-expanded={open} onclick={() => (open ? (open = false) : show())}>
  <BucketIcon name={icon} size={16} {color} />
  <span>{icon}</span>
  {#if color || looks.colorMode !== "off"}
    <span class="icon-field-colour">· {color || "no colour"}</span>
  {/if}
  <span style="margin-left:auto;display:flex"><Icon body={NAV.chevron} size={11} color="var(--faint)" /></span>
</button>

{#if open}
  <div class="pop icon-pop" role="dialog" aria-label="Icon and colour" bind:this={panel}
       style="left:{at.left}px;top:{at.top}px;width:{WIDTH}px">
    <div class="icon-groups">
      {#each groups as group (group.id)}
        <span class="menu-head">{group.name}</span>
        <div class="icon-grid">
          {#each group.keys as name (name)}
            <button class="icon-option" class:on={icon === name} title={name} aria-label={name}
                    aria-pressed={icon === name} onclick={() => onpick({ icon: name })}>
              <BucketIcon {name} size={16} color={icon === name ? color : null} />
            </button>
          {/each}
        </div>
      {/each}
    </div>
    {#if looks.colorMode !== "off"}
      <div class="icon-colours">
        <button class="swatch" class:on={!color} aria-pressed={!color} title="No colour" aria-label="No colour"
                onclick={() => onpick({ color: "" })}></button>
        {#each colours as [name, value] (name)}
          <button class="swatch" class:on={color === name} aria-pressed={color === name} title={name} aria-label={name}
                  style="background:{value};border-color:{value}" onclick={() => onpick({ color: name })}></button>
        {/each}
        {#if own}
          <button class="swatch on" aria-pressed="true" title={own} aria-label={own}
                  style="background:{own};border-color:{own}"></button>
        {/if}
        {#if looks.colorMode === "hex"}
          <form class="icon-hex" onsubmit={(e) => { e.preventDefault(); onpick({ color: hex.trim().toLowerCase() }); }}>
            <input type="color" class:empty={!typed} aria-label="Pick a colour" value={typed || "#000000"}
                   oninput={(e) => (hex = e.currentTarget.value)}
                   onchange={(e) => onpick({ color: e.currentTarget.value })} />
            <input class="input" aria-label="Hex colour" placeholder="#rrggbb" maxlength="7"
                   spellcheck="false" bind:value={hex} />
            <button class="btn small" disabled={!typed}>Use</button>
          </form>
          {#if ratio !== null && ratio < 3}
            <p class="icon-warn" role="status">
              Low contrast on a card: {Math.floor(ratio * 10) / 10}:1, under 3:1. It may be hard to read.
            </p>
          {/if}
        {/if}
      </div>
    {/if}
  </div>
{/if}
