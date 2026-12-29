import { api } from "./api.js";

const LISTS = {
  comments: {
    fetch: api.listComments,
    oldest: (entries) => entries[0]?.id,
    join: (older, shown) => [...older, ...shown],
  },
  history: {
    fetch: api.getItemHistory,
    oldest: (entries) => entries.at(-1)?.seq,
    join: (older, shown) => [...shown, ...older],
  },
};

const oldest = (name, activity) => LISTS[name].oldest(activity[name].entries);

export const older = (list) => list.total - list.entries.length;

export const fetchActivity = (itemId, shown) => Object.keys(LISTS).map((name) =>
  LISTS[name].fetch(itemId, { from: shown && oldest(name, shown) }));

export async function loadOlder(name, pager, shown, inPlace = (change) => change()) {
  let asked;
  let before;
  const page = await pager.next(() => {
    asked = shown();
    before = asked && oldest(name, asked);
    return before ? LISTS[name].fetch(asked.itemId, { before }) : null;
  });
  const now = shown();
  if (!page || now?.itemId !== asked.itemId || oldest(name, now) !== before) return;
  await inPlace(() => {
    now[name] = { entries: LISTS[name].join(page.entries, now[name].entries), total: page.total };
  });
}
