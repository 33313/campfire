import { openModal, toast } from "./ui.svelte.js";
import CreateItemDialog from "../dialogs/CreateItemDialog.svelte";

export async function createItem({ team, states, kind = "ticket", reload }) {
  const res = await openModal(CreateItemDialog, { team, states, kind });
  if (!res) return null;
  toast(`${res.identifier} created`);
  await reload();
  return res;
}
