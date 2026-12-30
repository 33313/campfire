import { execFileSync } from "node:child_process";
import { existsSync, lstatSync, readFileSync } from "node:fs";

const INSTALLED = "node_modules/.package-lock.json";
const packages = (file) => JSON.parse(readFileSync(file, "utf8")).packages;

function upToDate() {
  if (!existsSync(INSTALLED)) return false;
  const installed = packages(INSTALLED);
  const locked = packages("package-lock.json");
  delete locked[""];
  const same = (path) => installed[path]?.version === locked[path]?.version
    && installed[path]?.integrity === locked[path]?.integrity;
  return Object.keys(installed).every(same)
    && Object.keys(locked).every((path) => same(path) || (locked[path].optional && !installed[path]));
}

if (!upToDate()) {
  if (lstatSync("node_modules", { throwIfNoEntry: false })?.isSymbolicLink()) {
    console.error("node_modules is a link to packages that don't match package-lock.json. Remove the link and try again.");
    process.exit(1);
  }
  const npm = process.env.npm_execpath;
  execFileSync(npm ? process.execPath : "npm", [...(npm ? [npm] : []), "ci"], { stdio: "inherit" });
}
