<script>
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";

  let { title, close, destructive = false, wide = false, width = null, body, footer = null } = $props();

  let panel;

  function onKey(e) {
    if (e.key === "Escape" && panel === [...document.querySelectorAll(".dialog")].at(-1)) close(undefined);
  }

  function focusFirst(panel) {
    panel.querySelector("input, textarea, select, button.primary")?.focus();
  }
</script>

<svelte:window on:keydown={onKey} />

<div class="scrim" role="presentation" onclick={(e) => e.target === e.currentTarget && close(undefined)}>
  <div class="dialog" bind:this={panel} class:destructive class:wide style:width={width} use:focusFirst role="dialog" aria-modal="true">
    <div class="dialog-title">
      {title}
      <button class="btn quiet small" style="margin-left:auto" aria-label="Close"
              onclick={() => close(undefined)}>
        <Icon body={NAV.close} size={13} />
      </button>
    </div>
    <div class="dialog-body">{@render body()}</div>
    {#if footer}<div class="dialog-foot">{@render footer()}</div>{/if}
  </div>
</div>
