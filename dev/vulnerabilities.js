import { spawnSync } from "node:child_process";

const passes = (command, ...args) => spawnSync(command, args, { stdio: "inherit" }).status === 0;

console.log("Client packages (npm audit)\n");
const client = passes(process.execPath, process.env.npm_execpath, "audit");
console.log("\nGo server (govulncheck)\n");
const server = passes("go", "run", "golang.org/x/vuln/cmd/govulncheck@v1.11.0", "./...");
if (!client || !server) process.exitCode = 1;
