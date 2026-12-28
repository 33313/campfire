import { readFile, mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";
import { agent, PASSWORD, people } from "./data.js";
import { addPullRequests, ageSnapshots, runAgent, seed, spreadHistory, startInstance } from "./instance.js";

const at = (path) => fileURLToPath(new URL(path, import.meta.url));
const CARD = { width: 640, height: 480 };
const HERO = { width: 1280, height: 800 };
const [admin, , potter, , member] = people.map((p) => p.name);

const app = await startInstance(at("../../campfire"), 18431);
const browser = await chromium.launch();

async function draw(svg) {
  const [, width, height] = svg.match(/width="(\d+)" height="(\d+)"/).map(Number);
  const page = await browser.newPage({ viewport: { width, height } });
  await page.setContent(`<style>body{margin:0}svg{display:block}</style>${svg}`);
  const image = await page.screenshot();
  await page.close();
  return image;
}

async function open(path, { viewport, scale = 2.5, as = admin }) {
  const context = await browser.newContext({ baseURL: app.base, viewport, deviceScaleFactor: scale,
    reducedMotion: "reduce", locale: "en-GB", timezoneId: "UTC" });
  await context.request.post("/api/auth/signin", { data: { username: as, password: PASSWORD } });
  const page = await context.newPage();
  await page.goto(path);
  await page.getByRole("img", { name: "Campfire" }).waitFor();
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(700);
  return page;
}

async function crop(path, { from, width, height, dx = 0, dy = 0, before, ...options }) {
  const page = await open(path, options);
  if (before) await before(page);
  const box = await page.locator(from).first().boundingBox();
  const image = await page.screenshot({ clip: { x: box.x + dx, y: box.y + dy, width, height } });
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
  await page.screenshot({ path: at(`../cards/${name}.png`) });
  await page.close();
}

async function filter(page, query) {
  await page.getByRole("button", { name: "</>" }).click();
  await page.getByRole("combobox").fill(query);
  await page.keyboard.press("Enter");
  await page.waitForTimeout(300);
  await page.getByRole("button", { name: "</>" }).click();
  await page.waitForTimeout(500);
}

async function setTheme(selected) {
  const context = await browser.newContext({ baseURL: app.base });
  await context.request.post("/api/auth/signin", { data: { username: admin, password: PASSWORD } });
  await context.request.put("/api/themes/personal", { data: { selected, themes: [] } });
  await context.close();
}

async function captureScreens({ team, item }) {
  const board = `/t/${team.id}/board`;
  const screens = {
    board: [board],
    backlog: [`/t/${team.id}/backlog`],
    buckets: ["/buckets"],
    profile: [`/users/${potter}`],
    item: [`/${item.identifier}`],
    "create-ticket": [board, async (page) => {
      await page.getByRole("banner").getByRole("button", { name: "Create" }).click();
      await page.getByRole("dialog").getByRole("textbox").first().fill("Buy bubble wrap for the vases");
    }],
    "create-view": [board, async (page) => {
      await filter(page, "assignee = jonas and priority in (1, 2)");
      await page.getByRole("button", { name: "Save as view" }).click();
      await page.getByPlaceholder("My open work").fill("Jonas, high priority");
    }],
  };
  await Promise.all(Object.entries(screens).map(async ([name, [path, before]]) => {
    const page = await open(path, { viewport: { width: 1440, height: 860 }, scale: 2 });
    if (before) await before(page);
    await page.waitForTimeout(300);
    await page.screenshot({ path: at(`../screenshots/${name}.png`) });
    await page.context().close();
  }));
}

async function captureCards({ team, item, shop }) {
  const board = `/t/${team.id}/board`;
  const ticket = `/${item.identifier}`;
  const coding = { viewport: { width: 860, height: 1700 }, as: member };

  const [intro, pulls, changes, whole, details, comments, progress, queue, found, copies] = await Promise.all([
    crop(`/${shop.identifier}`, { ...coding, from: "h1", dx: -20, dy: -16, width: 636, height: 182 }),
    crop(`/${shop.identifier}`, { ...coding, from: "section:has(.pr-ref)", dx: -20, dy: -16, width: 636, height: 170 }),
    crop("/log", { viewport: { width: 900, height: 860 }, from: "table", width: 676, height: 286,
      before: async (page) => {
        await page.getByRole("button", { name: "Agent", exact: true }).click();
        await page.waitForTimeout(500);
      } }),
    crop(board, { viewport: { width: 1184, height: 720 }, scale: 2, from: "body", width: 1184, height: 720 }),
    crop(ticket, { viewport: { width: 1280, height: 860 }, as: member, from: "h1", dx: -20, dy: -16, width: 728, height: 480 }),
    crop(ticket, { viewport: { width: 1000, height: 1700 }, as: member, from: ".comment", dx: -16, dy: -4, width: 330, height: 154 }),
    crop("/buckets", { viewport: { width: 924, height: 860 }, from: ".bucket-card", dx: -14, dy: -14, width: 688, height: 440 }),
    crop(`/t/${team.id}/backlog`, { viewport: { width: 1080, height: 860 }, from: "table", width: 604, height: 362 }),
    crop(board, { viewport: { width: 1130, height: 860 }, from: ".filter-bar", width: 604, height: 362,
      before: (page) => filter(page, "assignee in (jonas, priya) and priority in (1, 2)") }),
    crop("/admin?tab=backup", { viewport: { width: 1060, height: 860 }, from: ".entry", dx: -20, dy: 6, width: 604, height: 362 }),
  ]);
  const themes = [];
  for (const key of ["campfire", "dracula", "tokyo-night"]) {
    await setTheme(key);
    themes.push(await crop(board, { viewport: { width: 1130, height: 860 }, from: ".column", width: 206, height: 400 }));
  }

  await card("board", "See everyone’s work on one board",
    "Move tickets from To Do to Done. Changes appear on every screen as they happen.", place(whole, 48, 152, 1184), true);
  await card("ticket", "Keep the details in one place", "A ticket holds its description, pictures, videos and comments.",
    place(details, 36, 118, 568) + place(comments, 336, 218, 286));
  await card("buckets", "Track progress toward a goal", "Group tickets into buckets and see how much is done.",
    place(progress, 36, 118, 568));
  await card("backlog", "Decide what comes next", "Collect ideas in the backlog and drag them into order.",
    place(queue, 36, 118, 604));
  await card("views", "Find the work you need", "Filter by person, date, label or priority, and save it as a view.",
    place(found, 36, 118, 604));
  await card("agents", "Work with an AI assistant", "It can create and update tickets through MCP or the API.",
    `<div class="prompt"><small>Message to your assistant</small>${agent.prompt}</div>${place(changes, 36, 216, 568)}`);
  await card("pull-requests", "Link pull requests to tickets", "Works with GitHub, GitLab, Codeberg, Forgejo and Gitea.",
    place(intro, 36, 118, 568) + place(pulls, 36, 298, 568));
  await card("themes","Pick a theme", "Use a built-in theme or choose your own colours.",
    themes.map((image, i) => place(image, 36 + i * 193, 118, 182)).join(""));
  await card("backups", "Keep your own copy", "Backups run automatically. Export everything as one ZIP file.",
    place(copies, 36, 118, 604));
}

try {
  await mkdir(at("../cards"), { recursive: true });
  const mock = await seed(app, draw);
  await app.stop();
  spreadHistory(app.database);
  addPullRequests(app.database, mock.shop);
  await ageSnapshots(app.snapshots);
  await app.start();
  await runAgent(app, mock);
  await captureScreens(mock);
  await captureCards(mock);
} finally {
  await browser.close();
  await app.stop();
  await app.remove();
}
