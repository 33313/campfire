import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { existsSync } from "node:fs";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { PASSWORD, people } from "./data.js";
import { seed } from "./instance.js";

const previews = process.env.npm_lifecycle_event === "previews";
const run = (command, ...args) => execFileSync(command, args, { stdio: "inherit" });
const npm = (...args) => run(process.execPath, process.env.npm_execpath, ...args);
if (!existsSync("node_modules")) npm("ci");
const capture = previews && await import("./previews/capture.js");
npm("run", "build");

const dir = await mkdtemp(join(tmpdir(), "campfire-dev-"));
const binary = join(dir, process.platform === "win32" ? "campfire.exe" : "campfire");
let server;
let closed;
function stop() {
  server?.kill();
}
process.on("SIGINT", stop);
process.on("SIGTERM", stop);

async function start() {
  server = spawn(binary, ["-data", dir], { stdio: ["ignore", "inherit", "pipe"] });
  closed = once(server, "close");
  const lines = createInterface({ input: server.stderr });
  return new Promise((resolve, reject) => {
    lines.on("line", (line) => {
      const match = line.match(/listening on (http:\/\/127\.0\.0\.1:\d+)/);
      if (match) resolve(match[1]);
      else console.error(line);
    });
    closed.then(() => reject(new Error("Campfire exited before listening")), reject);
  });
}

try {
  run("go", "build", "-o", binary, ".");
  await writeFile(join(dir, "campfire.json"), JSON.stringify({
    addr: "127.0.0.1:0", updates: { check: false }, mcp: { enabled: true },
  }));
  const base = await start();
  const mock = await seed(base);
  if (previews) {
    stop();
    await closed;
    await capture.prepare(dir, mock);
    await capture.render(await start(), mock, process.argv[2]);
  } else {
    const board = new URL(`/t/${mock.team.id}/board`, base);
    board.hostname = `campfire-${board.port}.localhost`;
    console.log(`\nOpen ${board}`);
    console.log(`Sign in as ${people[0].name} with password ${PASSWORD}`);
    console.log("Ctrl+C stops Campfire and removes the sample data.\n");
    await closed;
  }
} finally {
  stop();
  await closed?.catch(() => {});
  await rm(dir, { recursive: true, force: true });
}
