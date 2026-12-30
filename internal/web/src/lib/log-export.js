export async function everyRow(fetch, progress) {
  const rows = [];
  for (let before = 0; ;) {
    const page = await fetch(before);
    for (const e of page.events) rows.push(row(e));
    if (!page.cursor) return rows;
    progress(rows.length);
    before = page.cursor;
  }
}

const row = (e) => [e.seq, e.at, e.actorName, e.itemIdentifier, e.field, e.oldValue, e.newValue, e.teamShortCode]
  .map((v) => String(v ?? "").replace(/\s+/g, " ")).join("\t");

export function saveFile(name, lines) {
  const url = URL.createObjectURL(new Blob(lines.map((l) => l + "\n"), { type: "text/tab-separated-values" }));
  const link = Object.assign(document.createElement("a"), { href: url, download: name });
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 60000);
}
