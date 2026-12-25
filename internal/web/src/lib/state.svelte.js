import { api } from "./api.js";
import { pref, setPref } from "./prefs.js";

export const app = $state({
  user: null,
  teams: [],
  allTeams: [],
  team: null,
  views: [],
  viewsOn: [],
  labels: [],
  users: [],
  backlogCount: 0,
  imageMaxSize: 0,
  videoMaxSize: 0,
  appearance: { colourMode: "palette", hiddenGroups: [], hiddenColours: [], title: "", icon: "" },
  iconSets: [],
  customIcons: {},
});

export function setIconSets(sets) {
  app.iconSets = sets;
  app.customIcons = Object.fromEntries(sets.flatMap((s) => s.icons.map((i) => [i.key, i])));
}

let reloads = 0;

export async function reloadContext(teamId) {
  const mine = ++reloads;
  const [session, teams] = await Promise.all([api.getSession(), api.listTeams()]);
  if (mine !== reloads) return;
  app.user = session.user;
  app.teams = session.teams || [];
  app.allTeams = teams || [];
  const lastKey = `team:${app.user.id}`;
  const known = (id) => app.allTeams.find((t) => t.id === id);
  app.team = known(teamId) || known(pref(lastKey)) || known(app.teams[0]?.teamId)
    || app.allTeams[0] || null;
  if (!app.team) return;
  setPref(lastKey, app.team.id);
  const [views, labels, users] = await Promise.all([
    api.listSavedViews(app.team.id), api.listLabels(), api.listUsers(), refreshBacklogCount(),
  ]);
  if (mine !== reloads) return;
  app.views = views || [];
  app.viewsOn = stored(app.team.id);
  app.labels = labels || [];
  app.users = users || [];
}

export function followTeam(id) {
  if (id && app.user && id !== app.team?.id && app.allTeams.some((t) => t.id === id)) {
    reloadContext(id);
  }
}

export async function refreshBacklogCount() {
  const id = app.team?.id;
  if (!id) return;
  const backlog = await api.getBacklog(id, { csql: "kind = ticket" }, "", 1).catch(() => null);
  if (app.team?.id === id) app.backlogCount = backlog ? backlog.count : 0;
}

export async function reloadViews() {
  app.views = (await api.listSavedViews(app.team.id)) || [];
}

function stored(teamId) {
  return pref(`views:${teamId}`, []);
}

export function viewsOn() {
  return app.views.filter((v) => app.viewsOn.includes(v.id));
}

export function toggleView(id, on = !app.viewsOn.includes(id)) {
  app.viewsOn = on ? [...new Set([...app.viewsOn, id])] : app.viewsOn.filter((x) => x !== id);
  setPref(`views:${app.team.id}`, app.viewsOn);
}

