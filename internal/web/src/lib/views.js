import { api } from "./api.js";
import { app, reloadViews, toggleView } from "./state.svelte.js";
import { route, navigate } from "./router.svelte.js";
import { openModal, failure, toast } from "./ui.svelte.js";
import { confirmed } from "./confirm.js";
import SaveViewDialog from "../dialogs/SaveViewDialog.svelte";

function viewPath(view) {
  return `/t/${view.teamId}/${view.pinBacklog && !view.pinBoard ? "backlog" : "board"}`;
}

export const onScreen = () => /^\/t\/\d+\/(board|backlog)$/.test(route.path);

export function useView(view) {
  if (onScreen()) return toggleView(view.id);
  toggleView(view.id, true);
  navigate(viewPath(view));
}

export async function saveNewView(teamId, query) {
  const view = await openModal(SaveViewDialog, {
    query, save: (v) => api.createSavedView({ teamId, ...v }),
  });
  if (!view) return false;
  await reloadViews();
  useView(view);
  toast("Saved.");
  return true;
}

export async function editView(view) {
  const saved = await openModal(SaveViewDialog, {
    view, save: (v) => api.updateSavedView(view.id, { teamId: view.teamId, ...v }),
  });
  if (!saved) return;
  await reloadViews();
  toast("Saved.");
}

export async function deleteView(view) {
  const sure = await confirmed({
    title: `Delete ${view.name}?`,
    lines: ["The view is deleted for everyone. The tickets it shows are not affected."],
  });
  if (!sure) return;
  try {
    await api.deleteSavedView(view.id);
    toggleView(view.id, false);
    await reloadViews();
    toast("Deleted.");
  } catch (err) { failure(err); }
}

export function canEditView(view) {
  return app.user.isAdmin || app.teams.some((m) => m.teamId === view.teamId);
}
