import { api } from "./api.js";
import { app } from "./state.svelte.js";
import { openModal, toast } from "./ui.svelte.js";
import CreateItemDialog from "../dialogs/CreateItemDialog.svelte";

export async function createItem({ team, states, kind = "ticket", from = null, reload }) {
  const res = await openModal(CreateItemDialog, { team, states, kind, from });
  if (!res) return null;
  toast(`${res.identifier} created`);
  await reload();
  return res;
}

export async function cloneItem(item, reload) {
  const states = await api.listWorkStates(item.teamId);
  const team = app.allTeams.find((t) => t.id === item.teamId)
    || { id: item.teamId, name: item.teamShortCode, shortCode: item.teamShortCode };
  return createItem({ team, states, from: item, reload });
}
