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
const PAGE_MODULES = [
  "panel",
  "prompt",
  "panel_view",
  "prompt_view",
  "view_parts",
  "prompt_kinds_view",
  "alert_view",
  "sites_view",
  "program_view",
  "browser_view",
  "stop_view",
  "repaint",
  "prompt_fit",
  "prompt_size",
];
const PAGE_IMPORTS = [
  "./panel_view.js",
  "./prompt_view.js",
  "./view_parts.js",
  "./prompt_kinds_view.js",
  "./alert_view.js",
  "./sites_view.js",
  "./program_view.js",
  "./browser_view.js",
  "./stop_view.js",
  "./repaint.js",
  "./prompt_fit.js",
  "./prompt_size.js",
  "./store.js",
  "./proto.js", // #485: the V states compare with PROTOCOL_VERSION.
];
const STORE_VALUES = [
  "PANEL_KEYS",
  "PANEL_PORT_PREFIX",
  "STORAGE_KEYS",
  "UNKNOWN_CLIENT",
  "handoversOn", // The alerts of a surface (#254).
  "labelOk",
  "liveIds",
  "modesOn", // The injection alerts of a surface (#262).
  "shortcutOf",
  "shownChange", // A sticky-only write of tab_safety repaints nothing (#255).
];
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
// The only colors outside the system colors. Each is defined once in :root and used
// only through var() (spec 17.3, UI states B4 and B7, and A1 to A4: the Stop button
// keeps its red and white in both schemes, and the warning has its own background).
const COLOR_TOKENS = ["--lba-red", "--lba-muted", "--lba-stop", "--lba-on-stop", "--lba-warn"];
const TOKEN_DEFINITION = new RegExp(`(?:${COLOR_TOKENS.join("|")})\\s*:[^;{}]+;`, "g");
const TOKEN_USE = new RegExp(`^var\\((?:${COLOR_TOKENS.join("|")})\\)$`);

// The declarations that the design of the side panel fixes, by rule selector (spec 17.3,
// UI states A1 to A4, B1 to B8, and C1). A value undefined means that the rule must not
// set the property.
const DESIGN: [string, Record<string, string | undefined>][] = [
  // The prompt window fits its height to its content (spec 17.4, Prompt page, item 7; #332).
  // The body of an open window gets the height of the view only through its class
  // prompt-window, and the fit measures the parts in it, not the body (#464). BODY_PADDING
  // of prompt_fit.ts counts this padding above and below the parts. The rule
  // .panel, .prompt-window sets no padding or gap, and the rule .stop-area, .answer-area no
  // margin, so the two parts and this padding are the whole content.
  ["body", { height: undefined, "min-height": undefined, "max-height": undefined, padding: "12px" }],
  [".block", { "margin-bottom": "12px", "padding-bottom": "12px", "border-bottom": "1px solid CanvasText" }],
  // The label column holds the widest label of a term row on one line (spec 17.6, Copy,
  // item 2, sub-item 4; #621).
  ["dl > div", { display: "grid", "grid-template-columns": "80px 1fr", gap: "8px" }],
  ["dt", { "font-weight": "600" }],
  // The four buttons of a site prompt wrap to a second row in the prompt window (plan 6.1).
  [".buttons", { display: "flex", "flex-wrap": "wrap", gap: "8px" }],
  ["button", { padding: "4px 12px", background: "ButtonFace", border: "1px solid CanvasText" }],
  ["button:disabled", { color: "var(--lba-muted)", "border-color": "var(--lba-muted)" }],
  ["h2", { margin: "0 0 8px", "font-size": "13px", "font-weight": "600" }],
  ["fieldset label", { display: "flex", gap: "8px", "min-height": "24px" }],
  ['input[type="text"]', { padding: "4px 6px", border: "1px solid CanvasText" }],
  // The padding keeps the box size, so the wider border shifts nothing.
  ['input[aria-invalid="true"]', { padding: "3px 5px", border: "2px solid var(--lba-red)" }],
  [".help", { color: "var(--lba-muted)" }],
  [".error", { color: "var(--lba-red)", "font-weight": "600" }],
  // The stop area (spec 17.3, UI states A1 to A4, and the decision of 2026-11-20, #204:
  // it stays in view at the bottom). A min-height lets the body grow past the panel, so
  // the stop area leaves the view. A sticky or fixed stop area covers content that keeps
  // a visible frame, so a gate click on that content can press Stop. The open prompt window
  // has the same column, and its answer area holds the buttons of the shown prompt as the
  // stop area holds Stop, in view below the text (#464).
  [
    ".panel, .prompt-window",
    {
      position: undefined,
      display: "flex",
      "flex-direction": "column",
      "box-sizing": "border-box",
      height: "100vh",
      "min-height": undefined,
      padding: undefined,
      gap: undefined,
    },
  ],
  [".scroll-area", { flex: "1", "min-height": "0", "overflow-y": "auto", display: "flex", "flex-direction": "column" }],
  // The call log (UI state C1, changed 2026-11-22, #224). The frame takes the free height
  // of the scroll area, and the log shows a whole number of rows of one height, so the
  // last row is not cut above the stop area. No cell wraps: a long value ends in an
  // ellipsis. A path stays on one line and loses its start.
  [
    ".log-frame",
    {
      "--log-row": "40px",
      flex: "1",
      "align-self": "stretch",
      "min-height": "calc(3 * var(--log-row))",
      "container-type": "size",
    },
  ],
  [".log-frame:has(> .log:empty)", { display: "none" }],
  [
    ".log",
    {
      "max-height": "round(down, 100cqh, var(--log-row))",
      "overflow-y": "auto",
      "scroll-snap-type": "y mandatory",
      // A margin, a padding, or a border would add to the whole rows and cut the last one.
      margin: undefined,
      "margin-bottom": undefined,
      padding: undefined,
      border: undefined,
    },
  ],
  [".log table", { display: "block" }],
  [
    ".log tr",
    {
      display: "grid",
      // The row has the height that the log rounds to, so the log shows whole rows.
      "box-sizing": "border-box",
      height: "var(--log-row)",
      "grid-template-columns": "max-content minmax(0, 1fr) minmax(0, 1fr)",
      "grid-template-rows": "1fr 1fr",
      "grid-template-areas": '"time tool status" ". client site"',
      "column-gap": "8px",
      padding: "2px 0",
      margin: undefined,
      "line-height": "18px",
      "scroll-snap-align": "start",
    },
  ],
  [".log td", { padding: "0", overflow: "hidden", "text-overflow": "ellipsis", "white-space": "nowrap" }],
  [
    ".cut-start",
    { overflow: "hidden", direction: "rtl", "text-align": "left", "text-overflow": "ellipsis", "white-space": "nowrap" },
  ],
  [
    ".stop-area, .answer-area",
    {
      position: undefined,
      flex: "none",
      display: "flex",
      "flex-direction": "column",
      gap: "8px",
      "padding-top": "12px",
      "border-top": "1px solid CanvasText",
      margin: undefined,
    },
  ],
  [".stop, .resume", { width: "100%", height: "36px", "font-weight": "600" }],
  [".stop", { background: "var(--lba-stop)", color: "var(--lba-on-stop)", border: "1px solid var(--lba-stop)" }],
  [".notice", { display: "flex", "flex-direction": "column", gap: "4px", padding: "8px", border: "2px solid var(--lba-red)" }],
  [".notice > :first-child", { "font-weight": "600" }],
  [".warn", { padding: "8px", background: "var(--lba-warn)", border: "1px solid CanvasText" }],
  // The M2.2 views (plan 6.1): the reason list, a radio row of the tab picker, a line of
  // "Sites" and "Categories", an alert, and the warning line in a prompt block.
  ["ul", { margin: "0 0 8px", "padding-left": "18px" }],
  ["fieldset label span", { overflow: "hidden", "text-overflow": "ellipsis", "white-space": "nowrap" }],
  [
    ".line",
    { display: "flex", "justify-content": "space-between", "align-items": "center", gap: "8px", "min-height": "32px" },
  ],
  [".line button", { flex: "none" }],
  ["section.notice", { "margin-bottom": "12px" }],
  ["section.notice > p", { margin: "0" }],
  [".notice > .buttons", { "margin-top": "8px" }],
  [".block > .warn", { "margin-bottom": "8px" }],
];

const read = (path: string) => readFileSync(join(EXT_DIR, path), "utf8");

// The declarations of each rule, by its selector with the white space collapsed. It
// drops comments first, so a comment does not become part of the next selector.
function cssRules(css: string) {
  const rules = new Map<string, Map<string, string>>();
  const plain = css.replace(/\/\*[\s\S]*?\*\//g, "");
  for (const [, selector, body] of plain.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const declarations = new Map<string, string>();
    for (const [, property, value] of body.matchAll(/([\w-]+)\s*:\s*([^;]+);/g)) {
      declarations.set(property, value.trim());
    }
    rules.set(selector.trim().replace(/\s+/g, " "), declarations);
  }
  return rules;
}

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

// A color form is allowed only inside the definition of a listed token.
function badColors(css: string) {
  const bad: string[] = css.replace(TOKEN_DEFINITION, "").match(COLOR_FORM) ?? [];
  for (const [, property, value] of css.matchAll(/([\w-]+)\s*:\s*([^;{}]+)/g)) {
    if (!COLOR_PROPERTIES.includes(property)) continue;
    const words = value.trim().split(/\s+/);
    const allowed = (word: string) =>
      SYSTEM_COLORS.includes(word) || LINE_WORD.test(word) || TOKEN_USE.test(word);
    bad.push(...words.filter((word) => !allowed(word)));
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

// The network APIs that the extension must not use (spec 17.6, S18). A form in quotes
// passes: "WebSocket" and "EventSource" are also CDP resource types, and M4 reads the
// traffic of a page through CDP Network commands. That is data for the client, not a
// connection of the extension. connect-src does not limit WebRTC, so the scan is its
// only check.
const NETWORK_FORMS: [string, RegExp][] = [
  ["fetch", /\bfetch\s*\(|\.\s*fetch\b|\[\s*["'`]fetch["'`]\s*\]|[=(,]\s*fetch\b/],
  ["XMLHttpRequest", /\bXMLHttpRequest\b/],
  ["WebSocket", /(?<!["'`])\bWebSocket\b(?!["'`])/],
  ["sendBeacon", /\bsendBeacon\b/],
  ["EventSource", /(?<!["'`])\bEventSource\b(?!["'`])/],
  ["importScripts", /\bimportScripts\b/],
  ["WebTransport", /\bWebTransport\b/],
  ["RTCPeerConnection", /\bRTCPeerConnection\b/],
];

function networkUses(text: string) {
  return NETWORK_FORMS.filter(([, form]) => form.test(text)).map(([name]) => name);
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
  assert.deepEqual(
    badColors(
      ":root { --lba-red: light-dark(#b3261e, #ff8a80); } a { color: var(--lba-red); border: 2px solid var(--lba-red); }",
    ),
    [],
  );
  assert.deepEqual(badColors(":root { --other: #fff; }"), ["#fff"]);
  assert.deepEqual(badColors("a { color: var(--other); }"), ["var(--other)"]);
  // The form scan and the property scan each flag it.
  assert.deepEqual(badColors("a { color: #b3261e; }"), ["#b3261e", "#b3261e"]);
  assert.notDeepEqual(badColors("a { color: color-mix(in srgb, red 50%, blue); }"), []);

  assert.equal(bodyText("<body><p>Copy</p></body>"), "Copy");
  assert.equal(bodyText('<body>\n<script src="a.js"></script>\n</body>'), "");

  assert.deepEqual(badImports('import { sendEvent } from "./native.js";'), ["./native.js"]);
  assert.deepEqual(badImports('import { addTab, STORAGE_KEYS } from "./store.js";'), ["addTab"]);
  assert.deepEqual(badImports("chrome.storage.session.set({});"), ["chrome.storage.session.set"]);
  assert.deepEqual(badImports('import type { Envelope } from "./proto.js";'), []);
  assert.deepEqual(badImports('import { STORAGE_KEYS } from "./store.js";'), []);

  const NETWORK_USES: [string, string][] = [
    ['fetch("x")', "fetch"],
    ["await self.fetch(u)", "fetch"],
    ['globalThis["fetch"](u)', "fetch"],
    ["const get = fetch;", "fetch"],
    ["new XMLHttpRequest()", "XMLHttpRequest"],
    ["new WebSocket(u)", "WebSocket"],
    ["const s: WebSocket = x", "WebSocket"],
    ["navigator.sendBeacon(u)", "sendBeacon"],
    ["new EventSource(u)", "EventSource"],
    ['importScripts("x")', "importScripts"],
    ["new WebTransport(u)", "WebTransport"],
    ["new RTCPeerConnection()", "RTCPeerConnection"],
  ];
  for (const [form, name] of NETWORK_USES) assert.deepEqual(networkUses(form), [name], form);
  // The CDP names of M4, and a comment with no call form.
  for (const form of [
    '"Network.enable"',
    '"Network.webSocketCreated"',
    'type: "WebSocket"',
    '"Fetch.enable"',
    '"EventSource"',
    "Network.eventSourceMessageReceived",
    "// the page makes a fetch of the list",
  ]) {
    assert.deepEqual(networkUses(form), [], form);
  }
});

test("no src file writes to the page", () => {
  const files = sourceFiles();
  assert.ok(files.length > PAGE_MODULES.length);
  for (const file of files) assert.deepEqual(pageWrites(read(file)), [], file);
});

test("no src file uses a network API", () => {
  const files = sourceFiles();
  assert.ok(files.length > PAGE_MODULES.length);
  for (const file of files) assert.deepEqual(networkUses(read(file)), [], file);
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

test("the stylesheet uses system colors and the named tokens only", () => {
  const css = read("lba.css");
  assert.match(css, /:root\s*\{\s*color-scheme: light dark;/);
  assert.match(css, /--lba-red: light-dark\(#b3261e, #ff8a80\);/);
  assert.match(css, /--lba-muted: color-mix\(in srgb, CanvasText 65%, Canvas\);/);
  assert.match(css, /--lba-stop: #b3261e;/);
  assert.match(css, /--lba-on-stop: #ffffff;/);
  assert.match(css, /--lba-warn: light-dark\(#fff4e5, #3d2a0f\);/);
  assert.deepEqual(badColors(css), []);
  // The stylesheet makes no request (spec 17.6, S18).
  assert.ok(!css.includes("url("), "url(");
  assert.ok(!css.includes("@import"), "@import");
  for (const color of SYSTEM_COLORS) assert.ok(css.includes(color), color);
});

test("the stylesheet has the design values of the side panel", () => {
  const rules = cssRules(read("lba.css"));
  for (const [selector, declarations] of DESIGN) {
    for (const [property, value] of Object.entries(declarations)) {
      assert.equal(rules.get(selector)?.get(property), value, `${selector} { ${property} }`);
    }
  }
});

// #464: the body of the open prompt window and its answer area get their layout only from the
// rules of the side panel, so M4 adds no rule, and no rule is sticky or fixed, so no part
// covers a control that keeps a visible frame (#204). The DESIGN rows give the values.
test("UC31 the window body shares the rule .panel and its answer area the rule .stop-area, and no rule is sticky or fixed", () => {
  const css = read("lba.css");
  const selectors = [...cssRules(css).keys()];
  assert.deepEqual(selectors.filter((selector) => /\.prompt-window\b/.test(selector)), [".panel, .prompt-window"]);
  assert.deepEqual(selectors.filter((selector) => /\.answer-area\b/.test(selector)), [".stop-area, .answer-area"]);
  assert.doesNotMatch(css, /position:\s*(sticky|fixed)/);
});

// #224: each cell class that the panel writes (panel_view.ts, callRow) names one area of
// the two lines of the row, so no cell falls on a third line.
test("each cell class of the log names one area of the row", () => {
  const rules = cssRules(read("lba.css"));
  const areas = (rules.get(".log tr")?.get("grid-template-areas") ?? "").match(/[\w.]+/g) ?? [];
  for (const cell of ["time", "client", "tool", "site", "status"]) {
    assert.equal(areas.filter((area) => area === cell).length, 1, cell);
    assert.equal(rules.get(`.log .${cell}`)?.get("grid-area"), cell);
  }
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

// The M2.2 views are pure (plan 7.1, measure 4): the caller owns the storage, the page
// message, and the press delay of plan R8, so a view has none of them. The view of the
// block "LBA program" is pure too (#486).
test("the M2.2 view modules read no storage, send no message, and read no clock", () => {
  const FORMS = /sendMessage|chrome\.storage|Date\.now|new Date|setTimeout/;
  for (const name of ["prompt_kinds_view", "alert_view", "sites_view", "program_view"]) {
    assert.doesNotMatch(read(join("src", `${name}.ts`)), FORMS, name);
  }
});

test("loading the page modules touches no chrome and no document", async () => {
  assert.equal("chrome" in globalThis, false);
  assert.equal("document" in globalThis, false);
  // Each module that a page may import, so a new one joins this check with PAGE_IMPORTS.
  for (const source of PAGE_IMPORTS) {
    await import(source.replace("./", "../dist/"));
  }
});
