<script>
  import { flip } from "svelte/animate";
  import { fly } from "svelte/transition";
  import { spoken, toasts } from "../lib/ui.svelte.js";
  import { ms, easeOut, QUICK, GLIDE } from "../lib/motion.js";
</script>

<div class="toast-stack">
  {#each toasts as t (t.id)}
    <div class="toast {t.kind}" animate:flip={{ duration: ms(GLIDE), easing: easeOut }}
         in:fly={{ y: 10, duration: ms(GLIDE), easing: easeOut }}
         out:fly={{ y: 10, duration: ms(QUICK), easing: easeOut }}>{t.message}</div>
  {/each}
</div>
<p class="unseen" role="status">{spoken.text}</p>
<p class="unseen" role="alert">{spoken.alert}</p>
