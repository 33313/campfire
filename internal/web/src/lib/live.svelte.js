import { untrack } from "svelte";
import { latest } from "./latest.js";
import { onInstance } from "./stream.svelte.js";
import { failure } from "./ui.svelte.js";

export function liveData({ active = () => true, paused = () => false, fetch, apply, changes = {} }) {
  const run = latest();
  let loaded = $state(false);
  let error = $state.raw(null);

  async function refresh() {
    if (paused()) return;
    const res = await run(fetch);
    if (res.superseded || paused()) return;
    if (res.error) {
      if (loaded) failure(res.error);
      else error = res.error;
      return;
    }
    apply(res.value);
    loaded = true;
    error = null;
  }

  $effect(() => {
    if (!active() || paused()) return;
    untrack(refresh);
    return onInstance(refresh, changes);
  });

  return {
    get loaded() { return loaded; },
    get error() { return error; },
    get settled() { return loaded || !!error; },
    refresh,
  };
}
