import { defineConfig } from "@playwright/test";
import { createHash } from "node:crypto";

process.env.E2E_PORT ||= String(20000 + createHash("sha1").update(process.cwd()).digest().readUInt16BE(0) % 10000);
const base = `http://127.0.0.1:${process.env.E2E_PORT}`;

export default defineConfig({
  testDir: "e2e",
  fullyParallel: false,
  workers: 1,
  reporter: process.env.CI ? "github" : "list",
  use: {
    baseURL: base, trace: "retain-on-failure",
    contextOptions: { reducedMotion: "reduce" },
    ...(process.env.CI && { channel: "chrome" }),
  },
  webServer: {
    command: "./e2e/serve.sh",
    url: `${base}/api/instance`,
    reuseExistingServer: false,
    gracefulShutdown: { signal: "SIGTERM", timeout: 8000 },
    stdout: "pipe",
  },
});
