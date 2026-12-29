<script>
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";
  import { toast, toasts } from "../lib/ui.svelte.js";
  import { ms, GLIDE } from "../lib/motion.js";

  let { title, close, destructive = false, wide = false, width = null, dirty = false,
        body, footer = null } = $props();

  const titleId = $props.id();
  let panel;

  const UNSAVED = "Unsaved changes. Esc discards them.";
  let warned = null;
  $effect(() => () => {
    const i = toasts.findIndex((t) => t.id === warned);
    if (i >= 0) toasts.splice(i, 1);
  });

  function onKey(e) {
    if (e.key === "Escape" && panel === [...document.querySelectorAll(".dialog")].at(-1)) close(undefined);
  }

  function clickOff(e) {
    if (e.target !== e.currentTarget) return;
    if (!dirty) { close(undefined); return; }
    panel.animate([{ translate: "0" }, { translate: "-6px 0" }, { translate: "5px 0" },
      { translate: "-3px 0" }, { translate: "0" }], { duration: ms(GLIDE), easing: "ease-out" });
    if (!toasts.some((t) => t.id === warned)) warned = toast(UNSAVED);
  }

  function focusFirst(panel) {
    panel.querySelector("input, textarea, select, button.primary")?.focus();
    if (!panel.contains(document.activeElement)) panel.focus();
  }
</script>

<svelte:window on:keydown={onKey} />

<div class="scrim" role="presentation" onclick={clickOff}>
  <div class="dialog" bind:this={panel} class:destructive class:wide style:width={width} use:focusFirst
       role="dialog" aria-modal="true" aria-labelledby={titleId} tabindex="-1">
    <div class="dialog-title">
      <span id={titleId}>{title}</span>
      <button class="btn quiet small" style="margin-left:auto" aria-label="Close"
              onclick={() => close(undefined)}>
        <Icon body={NAV.close} size={13} />
      </button>
    </div>
    <div class="dialog-body">{@render body()}</div>
    {#if footer}<div class="dialog-foot">{@render footer()}</div>{/if}
  </div>
</div>
