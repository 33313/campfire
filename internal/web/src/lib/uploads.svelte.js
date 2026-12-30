import { app } from "./state.svelte.js";
import { api } from "./api.js";
import { toast, failure, openModal } from "./ui.svelte.js";
import ConfirmDialog from "../dialogs/ConfirmDialog.svelte";

export const transfers = $state({ files: [], hidden: false, revision: 0 });
const drafts = new Map();
let sequence = 0;
let running = false;
let editor;

export function activeEditor() {
  return editor?.isConnected ? editor : null;
}

export function rememberEditor(el) {
  editor = el;
}

export function insert(el, text) {
  el.setRangeText(text, el.selectionStart, el.selectionEnd, "end");
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.focus();
}

export function acceptedName(file) {
  const name = file.name.replace(/[[\]()\\\r\n]/g, "");
  const video = /\.(mp4|webm)$/i.test(name);
  if (!video && !/\.(png|jpe?g|gif|webp)$/i.test(name)) {
    toast("Choose a PNG, JPEG, GIF, WebP, MP4 or WebM file.", "alert");
    return;
  }
  const max = video ? app.videoMaxSize : app.imageMaxSize;
  if (!max) toast(`${video ? "Video" : "Picture"} uploads are off on this instance.`, "alert");
  else if (file.size > max) toast(`${name} is over the ${Math.round(max / 2 ** 20)}MB limit`, "alert");
  else if (!file.size) toast(`${name} is empty.`, "alert");
  else return name;
}

export function attach(el, file) {
  const name = acceptedName(file);
  if (!name) return;
  const key = `/pending/${Date.now()}-${++sequence}`;
  drafts.set(key, { el, file, name });
  insert(el, `![${name}](${key})`);
}

export function discardDrafts(el) {
  setTimeout(() => {
    for (const [key, draft] of drafts) {
      if (draft.el === el && !el.isConnected) drafts.delete(key);
    }
    if (editor === el && !el.isConnected) editor = null;
  }, 0);
}

export const mediaWrites = {
  createItem: (body) => saveMedia(api.createItem, body),
  updateItem: (id, body, cleanup) => saveMedia((b) => api.updateItem(id, b), body, cleanup),
  addComment: (id, body) => saveMedia((b) => api.addComment(id, b), { body }),
  updateComment: (id, body) => saveMedia((b) => api.updateComment(id, b), { body }),
  deleteComment: async (id) => offerDeletion((await api.deleteComment(id)).unused),
};

async function saveMedia(send, body, cleanup = offerDeletion) {
  const text = body.description ?? body.body;
  if (text === undefined) return send(body);
  const files = new Map();
  for (const [key, draft] of drafts) {
    if (text.includes(`${key})`)) files.set(key, draft);
  }
  const uploads = [...files].map(([key, { name }]) => ({ key, name }));
  for (const match of text.matchAll(/\/pending\/\d+-\d+(?=\))/g)) {
    if (!files.has(match[0])) throw new Error("Paste the missing upload again before saving.");
  }
  const { result, media } = await send({ ...body, media: { uploads } });
  for (const upload of media.uploads || []) {
    const draft = files.get(upload.key);
    drafts.delete(upload.key);
    queue(draft.file, upload);
  }
  if (media.unused?.length) cleanup(media.unused);
  return result;
}

export async function offerDeletion(files) {
  if (!files?.length) return;
  const ok = await openModal(ConfirmDialog, {
    title: "Delete unused files?",
    lines: ["These media files are no longer referenced:"],
    filenames: files.map((f) => f.name),
    cancel: "Keep files",
    action: `Delete ${files.length} file${files.length === 1 ? "" : "s"}`,
    consequence: "Deletion is permanent.",
  });
  if (ok) {
    try {
      await api.deleteMedia(files.map((f) => f.id));
      transfers.revision++;
    } catch (err) { failure(err); }
  }
}

export function queue(file, upload, itemId) {
  if (upload?.replace) {
    transfers.files = transfers.files.filter((job) => !(job.error && job.upload?.id === upload.id));
  }
  const key = `${Date.now()}-${++sequence}-${Math.random().toString(36).slice(2)}`;
  transfers.files.push({ file, upload, itemId, key, progress: 0, error: "", done: false });
  transfers.hidden = false;
  run();
}

export function retry(job) {
  job.error = "";
  job.progress = 0;
  run();
}

function transfer(job) {
  return new Promise((resolve, reject) => {
    const req = new XMLHttpRequest();
    req.open("PUT", `/api/uploads/${job.upload.id}${job.upload.replace ? "?replace=true" : ""}`);
    req.responseType = "json";
    req.upload.onprogress = (e) => {
      if (e.lengthComputable) job.progress = e.loaded / e.total;
    };
    req.onerror = req.onabort = () => reject(new Error("Connection lost. Check your connection and retry."));
    req.onload = () => {
      if (req.status === 204) resolve();
      else if (req.status === 401) resolve(api.getSession().then(() => transfer(job)));
      else reject(new Error(req.response?.error?.message || "Upload failed. Contact an instance administrator."));
    };
    req.send(job.file);
  });
}

async function run() {
  if (running) return;
  running = true;
  for (;;) {
    const job = transfers.files.find((j) => !j.done && !j.error);
    if (!job) break;
    try {
      if (!job.upload) job.upload = await api.reserveMedium(job.itemId, job.file.name, job.key);
      await transfer(job);
      job.done = true;
      transfers.revision++;
    } catch (err) {
      job.error = err.message;
      transfers.hidden = false;
    }
  }
  running = false;
  if (transfers.files.every((j) => j.done)) {
    transfers.files = [];
  }
}
