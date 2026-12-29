import { micromark } from "micromark";
import { gfm, gfmHtml } from "micromark-extension-gfm";
import { app } from "./state.svelte.js";

const OPTIONS = { extensions: [gfm()], htmlExtensions: [gfmHtml()] };

const away = (url) => new URL(url, location.href).origin !== location.origin;

export const slug = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");

export function markdown(text, anchors = false) {
  const t = document.createElement("template");
  t.innerHTML = micromark(text || "", OPTIONS);
  const page = t.content;
  if (anchors) for (const h of page.querySelectorAll("h2")) h.id = slug(h.textContent);

  renderMedia(page);
  setLinkAttributes(page);
  linkIdentifiers(page, app.allTeams.map((team) => team.shortCode));
  return t.innerHTML;
}

function renderMedia(page) {
  for (const img of page.querySelectorAll("img")) {
    const a = Object.assign(document.createElement("a"), { href: img.src });
    const path = a.pathname;
    const attachment = /^\/(?:[a-z0-9]+-\d+\/media\/[\w.-]+|api\/images\/\d+)$/i.test(path);
    const link = img.closest("a");
    if (away(img.getAttribute("src"))) {
      a.textContent = img.alt || img.src;
      img.replaceWith(link ? a.textContent : a);
    } else if (attachment && /\.(mp4|webm)$/i.test(path)) {
      const video = document.createElement("video");
      video.setAttribute("src", img.getAttribute("src"));
      video.controls = true;
      video.preload = "metadata";
      video.dataset.mediaPath = path;
      video.setAttribute("aria-label", img.alt || "Video");
      img.replaceWith(video);
    } else if (attachment) {
      const control = link || document.createElement("button");
      if (!link) {
        control.type = "button";
        img.replaceWith(control);
        control.append(img);
      }
      control.classList.add("media-image");
      control.dataset.galleryFile = path;
      control.setAttribute("aria-label", `Open ${img.alt || "image"} in gallery`);
      img.loading = "lazy";
    } else if (!link) {
      img.loading = "lazy";
      Object.assign(a, { target: "_blank", title: img.alt });
      img.replaceWith(a);
      a.append(img);
    }
  }
}

function setLinkAttributes(page) {
  for (const a of page.querySelectorAll("a[href]")) {
    if (away(a.getAttribute("href")) || /^\/(?:[a-z0-9]+-\d+\/media|api\/images)\//i.test(a.pathname)) {
      Object.assign(a, { target: "_blank", rel: "noopener noreferrer" });
    }
  }
}

function linkIdentifiers(page, codes) {
  if (!codes.length) return;
  const ident = new RegExp(`\\b(?:${codes.join("|")})-\\d+\\b`, "g");
  const walk = document.createTreeWalker(page, NodeFilter.SHOW_TEXT);
  const found = [];
  while (walk.nextNode()) {
    const node = walk.currentNode;
    if (!node.parentElement?.closest("a, code, pre") && ident.test(node.data)) found.push(node);
    ident.lastIndex = 0;
  }
  for (const node of found) {
    const parts = node.data.split(new RegExp(`(${ident.source})`));
    node.replaceWith(...parts.map((part, i) => {
      if (i % 2 === 0) return part;
      const a = Object.assign(document.createElement("a"), { href: `/${part}` });
      a.textContent = part;
      return a;
    }));
  }
}
