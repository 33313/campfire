import { app } from "./state.svelte.js";
import { lists } from "./catalog.svelte.js";
import { whenDay } from "./format.js";

const DESCRIBE = {
  "comment.created": "added a comment", "comment.updated": "edited a comment",
  "comment.deleted": "deleted a comment", "item.created": "created", "item.deleted": "deleted",
};

export function actorName(e) {
  return e.actorName || "—";
}

export function fieldName(e) {
  if (e.field === "totp") return "2FA";
  if (e.field) return e.field.replace("agent_token", "access_token").replaceAll("_", " ");
  const [entity, verb] = (e.kind || "").split(".");
  if (entity === "comment") return "comment";
  if (verb === "created" || verb === "deleted") return verb;
  return (e.kind || "").replaceAll(/[._]/g, " ");
}

function eventValue(e, raw) {
  if (e.field === "assignee" || e.field === "reporter") {
    if (raw === "0") return "unassigned";
    return app.users.find((u) => String(u.id) === raw)?.username || raw;
  }
  if (e.field === "bucket") {
    if (raw === "0") return "no bucket";
    const b = lists.buckets?.find((x) => String(x.id) === raw);
    return b ? `${b.identifier} ${b.title}` : raw;
  }
  if (e.field === "plannedEnd") return whenDay(raw);
  return raw;
}

export function eventChange(e) {
  if (e.kind === "user.updated" && e.entityId !== e.actorId) {
    const name = app.users.find((u) => u.id === e.entityId)?.username || `user ${e.entityId}`;
    return `${name}: ${change(e)}`;
  }
  return change(e);
}

function change(e) {
  const before = e.oldValue ? eventValue(e, e.oldValue) : "";
  const after = e.newValue ? eventValue(e, e.newValue) : "";
  if (before && after) return `${before} → ${after}`;
  if (after) return after;
  if (before) return `${before} removed`;
  return DESCRIBE[e.kind] || `${fieldName(e)} updated`;
}
