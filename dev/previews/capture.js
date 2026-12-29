import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";
import { agent, PASSWORD, people } from "../data.js";
import { runAgent } from "../instance.js";
export { prepare } from "./prepare.js";

const at = (path) => fileURLToPath(new URL(path, import.meta.url));
const CARD = { width: 640, height: 480 };
const HERO = { width: 1280, height: 800 };
const [admin, , potter, , member] = people.map((p) => p.name);

let baseURL, browser;

async function open(path, { viewport, scale = 2.5, as = admin }) {
  const context = await browser.newContext({ baseURL, viewport, deviceScaleFactor: scale,
    reducedMotion: "reduce", locale: "en-GB", timezoneId: "UTC" });
  await context.request.post("/api/auth/signin", { failOnStatusCode: true, data: { username: as, password: PASSWORD } });
  const page = await context.newPage();
  await page.goto(path);
  await page.getByRole("img", { name: "Campfire" }).waitFor();
  if (path.endsWith("/board")) await page.locator(".card-slot").first().waitFor();
  return page;
}

async function ready(page, selector) {
  await page.locator(selector).first().waitFor();
  await page.evaluate(() => document.fonts.ready);
  await page.evaluate(() => Promise.all(Array.from(document.images, (image) => image.decode())));
}

async function crop(path, { from, size, width, height, dx = 0, dy = 0, before, ...options }) {
  const page = await open(path, options);
  if (before) await before(page);
  await ready(page, from);
  const box = await page.locator(from).first().boundingBox();
  if (!box) throw new Error(`Missing crop anchor ${from} on ${path}`);
  const clip = { x: box.x + dx, y: box.y + dy, width, height };
  const viewport = page.viewportSize();
  if (clip.x < 0 || clip.y < 0 || clip.x + width > viewport.width || clip.y + height > viewport.height ||
      Math.abs(box.width - size[0]) > 4 || (size[1] && Math.abs(box.height - size[1]) > 4)) {
    throw new Error(`${path} ${from} is now ${box.width} × ${box.height}. Review the crop and expected size in dev/previews/capture.js.`);
  }
  const image = await page.screenshot({ clip });
  await page.context().close();
  return image;
}

const font = (await readFile(at("Manrope.ttf"))).toString("base64");
const styles = `<style>
@font-face { font-family: Manrope; font-weight: 200 800; src: url(data:font/ttf;base64,${font}) }
* { box-sizing: border-box; margin: 0 }
body { position: relative; overflow: hidden; height: 100vh; background: #17130f; color: #f2ebdf; font-family: Manrope }
h1 { position: absolute; left: 36px; top: 28px; font-size: 32px; line-height: 1.15; font-weight: 700;
  letter-spacing: -.025em; word-spacing: .08em }
p { position: absolute; left: 36px; top: 72px; font-size: 17.5px; line-height: 1.4; font-weight: 500; color: #b5a999 }
img { position: absolute; display: block; outline: 1px solid #3a332c; box-shadow: 0 14px 34px rgb(0 0 0 / .45) }
.prompt { position: absolute; left: 36px; top: 118px; width: 568px; padding: 14px 18px 16px; background: #2b2119;
  border: 1px solid #6b4a2c; font-size: 18px; font-weight: 500; line-height: 1.4 }
.prompt small { display: block; margin-bottom: 4px; font-size: 13px; color: #ff8a2b }
.hero h1 { left: 48px; top: 36px; font-size: 42px }
.hero p { left: 48px; top: 92px; font-size: 21px }
</style>`;

const place = (image, left, top, width) =>
  `<img src="data:image/png;base64,${image.toString("base64")}" style="left:${left}px;top:${top}px;width:${width}px">`;

async function card(name, title, text, images, hero = false) {
  const page = await browser.newPage({ viewport: hero ? HERO : CARD, deviceScaleFactor: hero ? 2 : 2.5 });
  await page.setContent(`${styles}<body class="${hero ? "hero" : ""}"><h1>${title}</h1><p>${text}</p>${images}</body>`);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: at(`../../docs/cards/${name}.png`) });
  await page.close();
}

async function filter(page, query) {
  await page.getByRole("button", { name: "</>" }).click();
  await page.getByRole("combobox").fill(query);
  const filtered = page.waitForResponse("**/api/teams/*/board?*");
  await page.keyboard.press("Enter");
  await filtered;
  await page.getByRole("button", { name: "</>" }).click();
  await page.getByRole("combobox").waitFor({ state: "hidden" });
}

async function setTheme(selected) {
  const context = await browser.newContext({ baseURL });
  await context.request.post("/api/auth/signin", { failOnStatusCode: true, data: { username: admin, password: PASSWORD } });
  await context.request.put("/api/themes/personal", { failOnStatusCode: true, data: { selected, themes: [] } });
  await context.close();
}

function screenshots({ team, item }) {
  const board = `/t/${team.id}/board`;
  const screens = {
    board: [board, ".card-slot"],
    backlog: [`/t/${team.id}/backlog`, ".cell-title"],
    buckets: ["/buckets", ".bucket-card"],
    profile: [`/users/${potter}`, ".profile-activity-rows .relation-row"],
    item: [`/${item.identifier}`, ".comment"],
    "create-ticket": [board, "[role=dialog]", async (page) => {
      await page.getByRole("banner").getByRole("button", { name: "Create" }).click();
      await page.getByRole("dialog").getByRole("textbox").first().fill("Buy bubble wrap for the vases");
    }],
    "create-view": [board, "[role=dialog]", async (page) => {
      await filter(page, "assignee = jonas and priority in (1, 2)");
      await page.getByRole("button", { name: "Save as view" }).click();
      await page.getByPlaceholder("My open work").fill("Jonas, high priority");
    }],
  };
  return Object.fromEntries(Object.entries(screens).map(([name, [path, selector, before]]) => [name, async () => {
    const page = await open(path, { viewport: { width: 1440, height: 860 }, scale: 2 });
    if (before) await before(page);
    await ready(page, selector);
    await page.screenshot({ path: at(`../../docs/screenshots/${name}.png`) });
    await page.context().close();
  }]));
}

function cards({ team, item, shop }) {
  const board = `/t/${team.id}/board`;
  const ticket = `/${item.identifier}`;
  const coding = { viewport: { width: 1224, height: 1700 }, as: member };

  return {
    "board": async () => {
      const whole = await crop(board, { viewport: { width: 1184, height: 720 }, scale: 2, from: "body", size: [1184, 720], width: 1184, height: 720 });
      await card("board", "See everyone’s work on one board",
        "Move tickets from To Do to Done. Changes appear on every screen as they happen.", place(whole, 48, 152, 1184), true);
    },
    "ticket": async () => {
      const details = await crop(ticket, { viewport: { width: 1280, height: 860 }, as: member, from: "h1", size: [656, 39], dx: -20, dy: -16, width: 728, height: 480 });
      const comments = await crop(ticket, { viewport: { width: 1000, height: 1700 }, as: member, from: ".comment", size: [376, 71], dx: -16, dy: -4, width: 330, height: 154 });
      await card("ticket", "Keep the details in one place", "A ticket holds its description, pictures, videos and comments.",
        place(details, 36, 118, 568) + place(comments, 336, 218, 286));
    },
    "buckets": async () => {
      const progress = await crop("/buckets", { viewport: { width: 924, height: 860 }, from: ".bucket-card", size: [324, 159], dx: -14, dy: -14, width: 688, height: 440 });
      await card("buckets", "Track progress toward a goal", "Group tickets into buckets and see how much is done.",
        place(progress, 36, 118, 568));
    },
    "backlog": async () => {
      const queue = await crop(`/t/${team.id}/backlog`, { viewport: { width: 1080, height: 860 }, from: "table", size: [856, 749], width: 604, height: 362 });
      await card("backlog", "Decide what comes next", "Collect ideas in the backlog and drag them into order.",
        place(queue, 36, 118, 604));
    },
    "views": async () => {
      const found = await crop(board, { viewport: { width: 1130, height: 860 }, from: ".filter-bar", size: [906, 46], width: 604, height: 362,
        before: (page) => filter(page, "assignee in (jonas, priya) and priority in (1, 2)") });
      await card("views", "Find the work you need", "Filter by person, date, label or priority, and save it as a view.",
        place(found, 36, 118, 604));
    },
    "agents": async () => {
      const changes = await crop("/log", { viewport: { width: 900, height: 860 }, from: "table", size: [676, 287], width: 676, height: 286,
        before: async (page) => {
          await page.getByRole("button", { name: "Agent", exact: true }).click();
          await page.getByText("End of the log.").waitFor();
        } });
      await card("agents", "Work with an AI assistant", "It can create and update tickets through MCP or the API.",
        `<div class="prompt"><small>Message to your assistant</small>${agent.prompt}</div>${place(changes, 36, 216, 568)}`);
    },
    "pull-requests": async () => {
      const intro = await crop(`/${shop.identifier}`, { ...coding, from: "h1", size: [600, 39], dx: -20, dy: -16, width: 636, height: 182 });
      const pulls = await crop(`/${shop.identifier}`, { ...coding, from: ".part-head:has(h2:text-is('Pull requests'))", size: [600, 28], dx: -20, dy: -16, width: 636, height: 170 });
      await card("pull-requests", "Link pull requests to tickets", "Works with GitHub, GitLab, Codeberg, Forgejo and Gitea.",
        place(intro, 36, 118, 568) + place(pulls, 36, 298, 568));
    },
    "themes": async () => {
      const themes = [];
      for (const key of ["campfire", "dracula", "tokyo-night"]) {
        await setTheme(key);
        themes.push(await crop(board, { viewport: { width: 1130, height: 860 }, from: ".column", size: [208], width: 206, height: 400 }));
      }
      await setTheme("campfire");
      await card("themes", "Pick a theme", "Use a built-in theme or choose your own colours.",
        themes.map((image, i) => place(image, 36 + i * 193, 118, 182)).join(""));
    },
    "backups": async () => {
      const copies = await crop("/admin?tab=backup", { viewport: { width: 1060, height: 860 }, from: ".entry", size: [606, 130], dx: -20, dy: 6, width: 604, height: 362 });
      await card("backups", "Keep your own copy", "Backups run automatically. Export everything as one ZIP file.",
        place(copies, 36, 118, 604));
    },
  };
}

export async function render(base, mock, target) {
  baseURL = base;
  const jobs = new Map();
  for (const [dir, group] of Object.entries({ screenshots: screenshots(mock), cards: cards(mock) })) {
    for (const [name, capture] of Object.entries(group)) jobs.set(`${dir}/${name}`, capture);
  }
  if (target && !jobs.has(target)) throw new Error(`Choose one of: ${[...jobs.keys()].join(", ")}`);
  await runAgent(base, mock);
  browser = await chromium.launch();
  try {
    for (const [name, capture] of jobs) {
      if (target && name !== target) continue;
      console.log(name);
      await capture();
    }
  } finally {
    await browser.close();
  }
}
