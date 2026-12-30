<script>
  import Icon from "./Icon.svelte";
  import { NAV } from "../lib/icons.js";
  import { toast, toasts } from "../lib/ui.svelte.js";
  import { ms, GLIDE } from "../lib/motion.js";

  let { title, close, destructive = false, wide = false, width = null, dirty = false, lookup = false,
        body, footer = null } = $props();

  const titleId = $props.id();
  let panel;

  const UNSAVED = "Unsaved changes. Esc discards them.";
  let warned = null;
  $effect(() => () => {
    const i = toasts.findIndex((t) => t.id === warned);
    if (i >= 0) toasts.splice(i, 1);
  });

  const KEPT = "input:not([role=combobox]), textarea, select";
  const SUBMITS = "input:not([type=color], [type=file])";
  const COMPOSING = 229;

  const untouched = new Map();
  const content = (field) => (field.type === "checkbox" ? field.checked : field.value);
  function remember({ target }) {
    if (target.matches(KEPT) && !untouched.has(target)) untouched.set(target, content(target));
  }
  const edited = () => dirty || (!lookup
    && [...untouched].some(([field, was]) => field.isConnected && content(field) !== was));

  function onKey(e) {
    if (e.isComposing || e.keyCode === COMPOSING) return;
    if (e.key === "Escape" && panel === [...document.querySelectorAll(".dialog")].at(-1)) close(undefined);
  }

  function submitOnEnter(e) {
    if (e.key !== "Enter" || e.repeat || e.isComposing || e.keyCode === COMPOSING || e.defaultPrevented) return;
    if (!e.target.matches(SUBMITS) || e.target.readOnly || e.target.closest("form")) return;
    e.preventDefault();
    panel.querySelector(".dialog-foot :is(.primary, .destructive)")?.click();
  }

  let pressedOff = false;
  function clickOff(e) {
    if (e.target !== e.currentTarget || !pressedOff) return;
    if (!edited()) { close(undefined); return; }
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

<div class="scrim" role="presentation" onclick={clickOff}
     onpointerdown={(e) => { pressedOff = e.target === e.currentTarget; }}>
  <div class="dialog" bind:this={panel} class:destructive class:wide style:width={width}
       onfocusin={remember} onkeydown={submitOnEnter} use:focusFirst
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
