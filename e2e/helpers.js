export const ROOT = { username: "root", password: "correct horse battery" };

export const PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAEklEQVR4nGP4z8DwHwyBNBgAAEnICff5q7YNAAAAAElFTkSuQmCC", "base64");

async function ok(res) {
  if (!res.ok()) throw new Error(`${res.url()}: ${res.status()} ${await res.text()}`);
  return res.json();
}

export async function newTeam(page) {
  await page.request.post("/api/instance/bootstrap", { data: ROOT });
  await ok(await page.request.post("/api/auth/signin", { data: ROOT }));
  const shortCode = Array.from({ length: 5 }, () => String.fromCharCode(65 + Math.floor(Math.random() * 26))).join("");
  const team = await ok(await page.request.post("/api/teams", { data: { name: `Team ${shortCode}`, shortCode } }));
  const states = await ok(await page.request.get(`/api/teams/${team.id}/states`));
  return {
    ...team,
    board: `/t/${team.id}/board`,
    backlog: `/t/${team.id}/backlog`,
    todo: states.find((s) => s.role === "accepted"),
    doing: states.find((s) => !["default", "accepted", "final", "rejected"].includes(s.role)),
    done: states.find((s) => s.role === "final"),
    ticket: async (title, data = {}) => ok(await page.request.post("/api/items", {
      data: { kind: "ticket", teamId: team.id, title, ...data },
    })),
  };
}

export const column = (page, name) =>
  page.locator(".column", { has: page.getByRole("heading", { name, exact: true }) });
