// R8 and the page rules, read from the source. A page has one writer of the DOM, the
// render functions, and no way to run page text as code.

import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { EXT_DIR } from "./support.ts";

const PAGES = [
  ["panel.html", "dist/panel.js"],
  ["prompt.html", "dist/prompt.js"],
];
const PAGE_MODULES = ["panel", "prompt", "panel_view", "prompt_view", "repaint"];
const PAGE_IMPORTS = ["./panel_view.js", "./prompt_view.js", "./repaint.js", "./store.js"];
const STORE_VALUES = ["PANEL_KEYS", "PANEL_PORT_PREFIX", "STORAGE_KEYS"];
const PAGE_WRITES = [
  "innerHTML",
  "outerHTML",
  "insertAdjacentHTML",
  "document.write",
  "executeScript",
  "chrome.scripting",
];
const SYSTEM_COLORS = ["Canvas", "CanvasText", "ButtonFace"];
const COLOR_PROPERTIES = [
  "color",
  "background",
  "background-color",
  "border",
  "border-top",
  "border-bottom",
  "border-color",
  "outline",
  "outline-color",
];
const LINE_WORD = /^(\d[\w.]*|solid)$/;
const COLOR_FORM = /#[0-9a-f]{3,8}\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix)\(/gi;

const read = (path: string) => readFileSync(join(EXT_DIR, path), "utf8");

function sourceFiles() {
  const names = readdirSync(join(EXT_DIR, "src"), { recursive: true }) as string[];
  return names.filter((name) => name.endsWith(".ts")).map((name) => join("src", name));
}

function pageWrites(text: string) {
  return PAGE_WRITES.filter((form) => text.includes(form));
}

function badMarkup(html: string) {
  const bad: string[] = [];
  for (const [, attributes, body] of html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script\s*>/gi)) {
    const src = /\bsrc\s*=\s*["']?([^"'\s>]*)/i.exec(attributes)?.[1];
    if (src === undefined || body.trim() !== "") bad.push("inline script");
    if (src !== undefined && /^([a-z][a-z\d+.-]*:|\/\/)/i.test(src)) bad.push("remote script");
  }
  if (/<[a-z][^>]*\son[a-z]+\s*=/i.test(html)) bad.push("on attribute");
  return bad;
}

function badColors(css: string) {
  const bad: string[] = css.match(COLOR_FORM) ?? [];
  for (const [, property, value] of css.matchAll(/([\w-]+)\s*:\s*([^;{}]+)/g)) {
    if (!COLOR_PROPERTIES.includes(property)) continue;
    const words = value.trim().split(/\s+/);
    bad.push(...words.filter((word) => !SYSTEM_COLORS.includes(word) && !LINE_WORD.test(word)));
  }
  return bad;
}

function bodyText(html: string) {
  const body = /<body[^>]*>([\s\S]*)<\/body>/i.exec(html)?.[1] ?? "";
  return body
    .replace(/<script\b[\s\S]*?<\/script\s*>/gi, "")
    .replace(/<[^>]*>/g, "")
    .trim();
}

// A type import is gone from the built file, so only a value import reaches a page.
function badImports(text: string) {
  const bad: string[] = [];
  for (const [statement, source] of text.matchAll(/^import\b[^;]*?"([^"]+)";/gm)) {
    if (statement.startsWith("import type")) continue;
    if (!PAGE_IMPORTS.includes(source)) bad.push(source);
    if (source !== "./store.js") continue;
    const names = /\{([^}]*)\}/.exec(statement)?.[1].split(",") ?? [];
    bad.push(...names.map((name) => name.trim()).filter((name) => name && !STORE_VALUES.includes(name)));
  }
  bad.push(...(text.match(/chrome\.storage\.\w+\.(?:set|remove|clear)\b/g) ?? []));
  return bad;
}

test("the scanners catch each bad form", () => {
  for (const form of PAGE_WRITES) assert.deepEqual(pageWrites(`a ${form} b`), [form]);
  assert.deepEqual(pageWrites("element.textContent = text;"), []);

  const script = (body: string) => `<head>${body}</head>`;
  assert.deepEqual(badMarkup(script('<script src="https://a.example/x.js"></script>')), ["remote script"]);
  assert.deepEqual(badMarkup(script('<script src="//a.example/x.js"></script>')), ["remote script"]);
  assert.deepEqual(badMarkup(script("<script>run()</script>")), ["inline script"]);
  assert.deepEqual(badMarkup(script('<script src="a.js">run()</script>')), ["inline script"]);
  assert.deepEqual(badMarkup('<body onload="run()"></body>'), ["on attribute"]);
  assert.deepEqual(badMarkup('<script type="module" src="dist/a.js"></script><body></body>'), []);

  const BAD = ["#fff", "#a1b2c3", "rgb(0, 0, 0)", "rgba(0,0,0,.5)", "hsl(0 0% 0%)", "red", "white", "currentColor"];
  for (const value of BAD) assert.notDeepEqual(badColors(`a { color: ${value}; }`), [], value);
  assert.deepEqual(badColors("a { border: 1px solid red; }"), ["red"]);
  assert.deepEqual(badColors("a { color: CanvasText; border-bottom: 1px solid CanvasText; }"), []);

  assert.equal(bodyText("<body><p>Copy</p></body>"), "Copy");
  assert.equal(bodyText('<body>\n<script src="a.js"></script>\n</body>'), "");

  assert.deepEqual(badImports('import { sendEvent } from "./native.js";'), ["./native.js"]);
  assert.deepEqual(badImports('import { addTab, STORAGE_KEYS } from "./store.js";'), ["addTab"]);
  assert.deepEqual(badImports("chrome.storage.session.set({});"), ["chrome.storage.session.set"]);
  assert.deepEqual(badImports('import type { Envelope } from "./proto.js";'), []);
  assert.deepEqual(badImports('import { STORAGE_KEYS } from "./store.js";'), []);
});

test("no src file writes to the page", () => {
  const files = sourceFiles();
  assert.ok(files.length > PAGE_MODULES.length);
  for (const file of files) assert.deepEqual(pageWrites(read(file)), [], file);
});

test("both pages have no remote script, no inline script, and no on attributes", () => {
  for (const [page] of PAGES) assert.deepEqual(badMarkup(read(page)), [], page);
});

test("each page loads its dist module and the local stylesheet", () => {
  for (const [page, module] of PAGES) {
    const html = read(page);
    assert.ok(html.includes(`<script type="module" src="${module}"></script>`), page);
    assert.ok(html.includes('<link rel="stylesheet" href="lba.css">'), page);
    assert.equal(html.match(/<script\b/g)?.length, 1, page);
    assert.equal(html.match(/<link\b/g)?.length, 1, page);
    assert.ok(statSync(join(EXT_DIR, module)).isFile(), module);
  }
});

test("the stylesheet uses system colors only", () => {
  const css = read("lba.css");
  assert.match(css, /:root\s*\{\s*color-scheme: light dark;/);
  assert.deepEqual(badColors(css), []);
  for (const color of SYSTEM_COLORS) assert.ok(css.includes(color), color);
});

for (const [page] of PAGES) {
  test(`${page} has no static copy`, () => {
    assert.equal(bodyText(read(page)), "");
  });
}

test("a page imports only the store names that it reads and writes no storage", () => {
  for (const name of PAGE_MODULES) {
    assert.deepEqual(badImports(read(join("src", `${name}.ts`))), [], name);
  }
});

test("loading the page modules touches no chrome and no document", async () => {
  assert.equal("chrome" in globalThis, false);
  assert.equal("document" in globalThis, false);
  for (const name of ["store", "repaint", "prompt_view", "panel_view"]) {
    await import(`../dist/${name}.js`);
  }
});
