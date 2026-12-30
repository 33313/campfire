import { openModal } from "./ui.svelte.js";
import ConfirmDialog from "../dialogs/ConfirmDialog.svelte";

export const confirmed = (question) => openModal(ConfirmDialog, question);

export const confirmRevoke = (token) => confirmed({
  title: `Revoke ${token.name}?`, action: "Revoke",
  lines: ["Agents and scripts that use this token are refused from now on. What they did stays in the log."],
});
