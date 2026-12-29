import { tick } from "svelte";

export const holding = (find) => async (change) => {
  const node = find();
  if (!node) return change();
  const top = node.getBoundingClientRect().top;
  change();
  await tick();
  node.closest(".aside-activity, .body").scrollTop += node.getBoundingClientRect().top - top;
};
