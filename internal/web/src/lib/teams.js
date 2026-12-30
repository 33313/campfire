import { api } from "./api.js";
import { reloadContext } from "./state.svelte.js";
import { navigate } from "./router.svelte.js";
import { openModal } from "./ui.svelte.js";
import FormDialog from "../dialogs/FormDialog.svelte";

export async function newTeam() {
  const team = await openModal(FormDialog, {
    title: "New team",
    action: "Create",
    fields: [
      { name: "name", label: "Name" },
      { name: "shortCode", label: "Short code", placeholder: "SOL", maxlength: 8 },
    ],
    explain: "The prefix of every identifier. It cannot be changed or reused.",
    submit: ({ name, shortCode }) => api.createTeam(name, shortCode),
  });
  if (!team) return null;
  await reloadContext(team.id);
  navigate(`/t/${team.id}/board`);
  return team;
}
