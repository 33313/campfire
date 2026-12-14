import { untrack } from "svelte";

export function draft(read) {
  let [key, text] = untrack(read);
  let base = $state(text);
  let value = $state(text);
  $effect.pre(() => {
    const [nextKey, next] = read();
    untrack(() => {
      if (nextKey !== key || value === base) value = next;
      key = nextKey;
      base = next;
    });
  });
  return {
    get base() { return base; },
    get value() { return value; },
    set value(v) { value = v; },
    get changed() { return value !== base; },
    discard() { value = base; },
  };
}
