// The real read_page and the ref table of tree.ts, driven by the frames that reach the
// worker (spec 17.3, Refs, record items 7 to 12, and Results, item 1). The trees are
// built with ax_trees.ts in the form of the Chrome 156 capture, and the `fields` tree of
// fixtures/ax_contenteditable.json is that capture. Gate G1 reads the m2 pages live.

import assert from "node:assert/strict";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { detachedError } from "../dist/cdp_errors.js";
import { unknownTabError } from "../dist/dispatch.js";
import { REF_LIMIT, refBase } from "../dist/tree.js";
import {
  buttons,
  byFrame,
  FRAME_URL,
  NO_FRAME_TEXT,
  node,
  PAGE_URL,
  prop,
  root,
  rootAt,
  SAME_URL,
  type SessionTree,
  setTrees,
  TREE,
  treeOf,
} from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  holdFirst,
  NO_GROUP,
  refused,
  request,
  responseTo,
  restart,
  sayHello,
  sayLists,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { promptOf, responded, siteGrant } from "./prompt_kit.ts";
import { DETACHED_TEXT, EXT_DIR, MESSAGES, readJson, SCHEMA_DIR } from "./support.ts";

const NAME = "hermes";
const TAB = 12;
const OTHER_TAB = 13;
const TITLE = "LBA click";

const STALE_REF = {
  code: "stale_ref",
  message: "The page changed since this ref was read.",
  fix: "Call read_page again.",
  source: "builtin",
};
const FRAME_GONE = { ...STALE_REF, message: "The frame of this ref is gone." };
const STALE_CURSOR = { ...STALE_REF, message: "The page changed since this cursor was made." };
const BAD_CURSOR = {
  code: "bad_args",
  message: "This cursor did not come from read_page.",
  fix: "Call read_page with no cursor to start again.",
  source: "builtin",
};

// Spec 17.3, Refs, item 6 (D43): the ARIA widget roles and headings, then the Chrome
// roles of native date, time, and color inputs.
const ARIA_ROLES = [
  "button",
  "link",
  "textbox",
  "searchbox",
  "checkbox",
  "radio",
  "switch",
  "combobox",
  "listbox",
  "option",
  "slider",
  "spinbutton",
  "menuitem",
  "menuitemcheckbox",
  "menuitemradio",
  "tab",
  "treeitem",
  "heading",
];
const INPUT_ROLES = ["Date", "DateTime", "InputTime", "ColorWell"];
const OTHER_ROLES = [
  "generic",
  "paragraph",
  "image",
  "list",
  "listitem",
  "cell",
  "region",
  "dialog",
  "LabelText",
  "Iframe",
  "Canvas",
  "StaticText",
];

// bootRead starts a worker that owns TAB on a loopback page.
async function bootRead(t: TestContext) {
  const env = await bootWorker(t);
  await sayHello(env, NAME);
  await env.mods.store.addTab(CLIENT, TAB);
  env.chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE_URL, title: TITLE });
  return env;
}

// The trees of each session, by session id and "top". A test changes an entry between
// reads.
function useTrees(env: Env, trees: Record<string, SessionTree>) {
  setTrees(env.chrome, trees);
  return trees;
}

async function readPage(env: Env, id: string, args: object = {}) {
  env.port.deliver(request(id, "read_page", { tab_id: TAB, filter: "all", ...args }));
  await flush();
  return responseTo(env.port, id);
}

async function itemsOf(env: Env, id: string, args: object = {}) {
  const response = await readPage(env, id, args);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  return response.result.page.items;
}

function refsOf(items: { ref: string }[]) {
  return items.map((item) => item.ref);
}

function navigated(env: Env, frame: object, sessionId?: string) {
  const url = sessionId === undefined ? PAGE_URL : FRAME_URL;
  env.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { url, ...frame }, type: "Navigation" }, sessionId);
}

async function withFrame(env: Env, sessionId = "s1", parent?: string) {
  env.chrome.debugger.attachFrame(TAB, sessionId, { url: FRAME_URL }, parent);
  await flush();
}

function resolve(env: Env, ref: string, tabId = TAB) {
  return env.mods.tree.resolveRef(tabId, ref);
}

// The error of resolveRef, which throws a ToolError for a ref it does not resolve.
function refError(env: Env, ref: string, tabId = TAB) {
  try {
    resolve(env, ref, tabId);
  } catch (thrown: any) {
    return thrown.error;
  }
  assert.fail(`${ref} resolved`);
}

function treeSends(env: Env) {
  return env.chrome.debugger.logged("sendCommand").filter((entry) => entry.method === TREE);
}

// --- Chain

test("HOP a read_page request, the AX trees of the top and a frame session, and the frame map reach page.items and a ref table that resolveRef reads", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Press me", backend: 11 })),
    s1: rootAt(FRAME_URL, node("textbox", { name: "Name", value: "ada", backend: 21 })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  navigated(env, { id: "S1", parentId: "TOP", loaderId: "L2" }, "s1");

  const response = await readPage(env, "read", { filter: "interactive" });

  assert.equal(response.ok, true);
  assert.deepEqual(response.result.page.items, [
    { ref: "e1", role: "button", name: "Press me" },
    { ref: "e2", role: "textbox", name: "Name", value: "ada", frame: "f1" },
  ]);
  validateResult("read_page", response.result);
  assert.deepEqual(resolve(env, "e2"), {
    ref: "e2",
    backendNodeId: 21,
    sessionId: "s1",
    frameId: "S1",
    frame: "f1",
    role: "textbox",
    name: "Name",
    state: [],
  });

  navigated(env, { id: "S1", parentId: "TOP", loaderId: "L3" }, "s1");

  assert.deepEqual(refError(env, "e2"), STALE_REF);
  assert.equal(resolve(env, "e1").backendNodeId, 11);
});

// --- Numbering and roles (spec 17.3, Refs, record item 7)

test("refs are e1, e2, ... in page order of the child ids, not of the node list", async (t) => {
  const env = await bootRead(t);
  // Breadth-first, the list is root, generic, C, A, B. Reversed, it is B, A, C, ...
  const { nodes } = treeOf(root(node("generic", { kids: buttons("A", "B") }), ...buttons("C")));
  useTrees(env, { top: { nodes: nodes.reverse() } });

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "A" },
    { ref: "e2", role: "button", name: "B" },
    { ref: "e3", role: "button", name: "C" },
  ]);
});

test("filter interactive keeps exactly the roles of spec 17.3 Refs item 6", async (t) => {
  const env = await bootRead(t);
  const interactive = [...ARIA_ROLES, ...INPUT_ROLES];
  const roles = [...interactive, ...OTHER_ROLES].sort(); // Mixed, so the kept ones have gaps.
  useTrees(env, { top: root(...roles.map((role) => node(role, { name: `${role} item` }))) });

  const all = await itemsOf(env, "all", { filter: "all" });
  const kept = await itemsOf(env, "interactive", { filter: "interactive" });

  assert.deepEqual(
    all.map((item: any) => item.role),
    roles,
  );
  assert.deepEqual(new Set(kept.map((item: any) => item.role)), new Set(interactive));
  assert.equal(kept.length, interactive.length);
  assert.deepEqual(
    kept,
    all.filter((item: any) => interactive.includes(item.role)),
  );
});

test("filter all shows every kept node with the same refs as filter interactive (e1, e3, e4)", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(
      node("link", { name: "Home" }),
      node("paragraph", { kids: [node("StaticText", { name: "Welcome back" })] }),
      node("button", { name: "Log in" }),
      node("textbox", { name: "Search" }),
    ),
  });

  const all = await readPage(env, "all", { filter: "all" });
  const interactive = await readPage(env, "interactive", { filter: "interactive" });

  assert.deepEqual(all.result.page.items, [
    { ref: "e1", role: "link", name: "Home" },
    { ref: "e2", role: "StaticText", name: "Welcome back" },
    { ref: "e3", role: "button", name: "Log in" },
    { ref: "e4", role: "textbox", name: "Search" },
  ]);
  assert.deepEqual(interactive.result.page.items, [
    { ref: "e1", role: "link", name: "Home" },
    { ref: "e3", role: "button", name: "Log in" },
    { ref: "e4", role: "textbox", name: "Search" },
  ]);
  assert.equal(all.result.result.generation, 1);
  assert.equal(interactive.result.result.generation, 1);
});

test("the root, ignored nodes, and nodes with no backend node id get no ref, and the walk enters ignored nodes", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(
      node("generic", { ignored: true, kids: [node("button", { name: "Inside" })] }),
      node("button", { name: "No backend", backend: null }),
      node("button", { name: "Ignored", ignored: true }),
      node("StaticText", { name: "Ignored text", ignored: true }),
      node("paragraph", {
        kids: [node("StaticText", { name: "Shown", kids: [node("InlineTextBox", { name: "Shown", backend: null })] })],
      }),
    ),
  });

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "Inside" },
    { ref: "e2", role: "StaticText", name: "Shown" },
  ]);
});

test("text that repeats the name or value of its nearest named ancestor gets no ref, and other text keeps one", async (t) => {
  const env = await bootRead(t);
  const text = (name: string) => node("StaticText", { name });
  useTrees(env, {
    top: root(
      node("button", { name: "Log in", kids: [text("Log in")] }),
      node("link", { name: "Read the docs", kids: [text("Read the "), text("docs")] }),
      node("heading", { name: "Welcome", kids: [text("Welcome")] }),
      node("searchbox", { name: "Search", value: "cats", kids: [node("generic", { kids: [text("cats")] })] }),
      node("paragraph", { kids: [text("Plain text")] }),
      node("dialog", { name: "Settings", kids: [text("Turn on dark mode")] }),
      node("generic", {
        value: "typed words",
        props: [prop("editable", "richtext", "token")],
        kids: [text("typed words")],
      }),
    ),
  });

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "Log in" },
    { ref: "e2", role: "link", name: "Read the docs" },
    { ref: "e3", role: "heading", name: "Welcome" },
    { ref: "e4", role: "searchbox", name: "Search", value: "cats" },
    { ref: "e5", role: "StaticText", name: "Plain text" },
    { ref: "e6", role: "dialog", name: "Settings" },
    { ref: "e7", role: "StaticText", name: "Turn on dark mode" },
    { ref: "e8", role: "StaticText", name: "typed words" },
  ]);
});

// The capture of fields.html: the typed text of each field is in its value, the text
// of a plain contenteditable stays, and the InlineTextBox nodes have no backend node id.
test("the captured fields tree gives the expected items", async (t) => {
  const env = await bootRead(t);
  const captured = readJson(join(EXT_DIR, "test", "fixtures", "ax_contenteditable.json"));
  useTrees(env, { top: captured.fields });

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "StaticText", name: "LBA-KEEP-FIELDS" },
    { ref: "e2", role: "searchbox", name: "", value: "LBA-DROP-SEARCH" },
    { ref: "e3", role: "combobox", name: "", value: "LBA-DROP-COMBO-ROLE" },
    { ref: "e4", role: "combobox", name: "", value: "LBA-DROP-COMBO-LIST" },
    { ref: "e5", role: "combobox", name: "", value: "LBA-DROP-SELECT" },
    { ref: "e6", role: "option", name: "LBA-DROP-SELECT", state: ["selected"] },
    { ref: "e7", role: "StaticText", name: "LBA-DROP-CE-PLAIN" },
    { ref: "e8", role: "textbox", name: "", value: "LBA-DROP-CE-ROLE" },
  ]);
});

test("an interactive node with no name keeps its ref with name \"\"", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(node("button"), node("checkbox", { name: "" }), node("StaticText", { name: " " })) });

  const items = await itemsOf(env, "read", { filter: "interactive" });

  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "" },
    { ref: "e2", role: "checkbox", name: "" },
  ]);
  assert.deepEqual(await itemsOf(env, "all"), items, "a blank text node gets no ref");
});

// --- State and value (spec 17.3, Results, item 1, and Refs, record item 11)

test("a read-only field has state readonly", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(node("textbox", { name: "Code", value: "X1", props: [prop("readonly", true)] })) });

  const items = await itemsOf(env, "read", { filter: "interactive" });

  assert.deepEqual(items, [{ ref: "e1", role: "textbox", name: "Code", value: "X1", state: ["readonly"] }]);
});

test("state lists only true values, in the fixed order, and has no key when empty; checked mixed is not true", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(
      node("checkbox", {
        name: "All",
        props: [
          prop("readonly", true),
          prop("required", "true", "string"),
          prop("focused", true),
          prop("disabled", true),
          prop("selected", true),
          prop("expanded", true),
          prop("pressed", "true", "tristate"),
          prop("checked", "true", "tristate"),
        ],
      }),
      node("checkbox", {
        name: "Some",
        props: [prop("checked", "mixed", "tristate"), prop("focused", true), prop("disabled", false)],
      }),
      node("button", {
        name: "None",
        props: [prop("pressed", "false", "tristate"), prop("expanded", false), prop("focusable", true)],
      }),
    ),
  });

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    {
      ref: "e1",
      role: "checkbox",
      name: "All",
      state: ["checked", "pressed", "expanded", "selected", "disabled", "focused", "required", "readonly"],
    },
    { ref: "e2", role: "checkbox", name: "Some", state: ["focused"] },
    { ref: "e3", role: "button", name: "None" },
  ]);
});

test("value is set only for the five value roles, a number becomes its decimal string, and an empty value has no key", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(
      node("textbox", { name: "Name", value: "ada" }),
      node("searchbox", { name: "Find", value: "cats" }),
      node("combobox", { name: "Color", value: "Red" }),
      node("spinbutton", { name: "Phone", value: 8675309 }),
      node("slider", { name: "Volume", value: 0.5 }),
      node("textbox", { name: "Empty", value: "" }),
      node("button", { name: "Go", value: "go" }),
      node("link", { name: "Home", value: "http://127.0.0.1:8765/" }),
      node("checkbox", { name: "Agree", value: "on" }),
    ),
  });

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "textbox", name: "Name", value: "ada" },
    { ref: "e2", role: "searchbox", name: "Find", value: "cats" },
    { ref: "e3", role: "combobox", name: "Color", value: "Red" },
    { ref: "e4", role: "spinbutton", name: "Phone", value: "8675309" },
    { ref: "e5", role: "slider", name: "Volume", value: "0.5" },
    { ref: "e6", role: "textbox", name: "Empty" },
    { ref: "e7", role: "button", name: "Go" },
    { ref: "e8", role: "link", name: "Home" },
    { ref: "e9", role: "checkbox", name: "Agree" },
  ]);
});

test("a value is cut at 200 code points with no split surrogate pair", async (t) => {
  const env = await bootRead(t);
  const emoji = "\u{1F600}";
  const across = `${"a".repeat(199)}${emoji}b`; // The emoji is code point 200, at code units 199 and 200.
  const after = `${"a".repeat(200)}${emoji}`;
  const exact = `${"a".repeat(198)}${emoji}c`;
  useTrees(env, {
    top: root(...[across, after, exact].map((value, index) => node("textbox", { name: `F${index}`, value }))),
  });

  const values = (await itemsOf(env, "read")).map((item: any) => item.value);

  assert.deepEqual(values, [`${"a".repeat(199)}${emoji}`, "a".repeat(200), exact]);
  for (const value of values) assert.equal([...value].length, 200);
});

// --- Frames (spec 17.3, Refs, item 5, and record item 10)

test("items of a frame session have frame f1 and come after the top items", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top A" }), node("Iframe"), node("button", { name: "Top B" })),
    s1: rootAt(FRAME_URL, node("textbox", { name: "Name" }), node("link", { name: "Help" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "Top A" },
    { ref: "e2", role: "button", name: "Top B" },
    { ref: "e3", role: "textbox", name: "Name", frame: "f1" },
    { ref: "e4", role: "link", name: "Help", frame: "f1" },
  ]);
});

test("items of a nested frame session have frame f2", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top" })),
    s1: rootAt(FRAME_URL, node("button", { name: "Outer" })),
    s2: rootAt(`${FRAME_URL}?inner`, node("button", { name: "Inner" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env, "s1");
  await withFrame(env, "s2", "s1");

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "Top" },
    { ref: "e2", role: "button", name: "Outer", frame: "f1" },
    { ref: "e3", role: "button", name: "Inner", frame: "f2" },
  ]);
  assert.deepEqual(resolve(env, "e3").sessionId, "s2");
});

test("frame ids stay across reads, and a new frame gets the next id", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top" })),
    s1: rootAt(FRAME_URL, node("button", { name: "One" })),
    s2: rootAt(FRAME_URL, node("button", { name: "Two" })),
    s3: rootAt(FRAME_URL, node("button", { name: "Three" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env, "s1");
  await withFrame(env, "s2");
  const first = await itemsOf(env, "first");

  env.chrome.debugger.detachFrame(TAB, "s1");
  await withFrame(env, "s3");
  const second = await itemsOf(env, "second");

  assert.deepEqual(
    first.map((item: any) => [item.name, item.frame]),
    [
      ["Top", undefined],
      ["One", "f1"],
      ["Two", "f2"],
    ],
  );
  assert.deepEqual(
    second.map((item: any) => [item.name, item.frame]),
    [
      ["Top", undefined],
      ["Two", "f2"],
      ["Three", "f3"],
    ],
  );
});

test("a frame keeps its id across a reset, and a closed tab forgets the ids", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top" })),
    s1: rootAt(FRAME_URL, node("button", { name: "One" })),
    s2: rootAt(FRAME_URL, node("button", { name: "Two" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env, "s1");
  await withFrame(env, "s2");
  await itemsOf(env, "first");

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env, "s2"); // The same frame, S2, comes back first on the new link.
  const afterReset = await itemsOf(env, "after-reset");

  env.mods.tree.forgetTree(TAB);
  const afterClose = await itemsOf(env, "after-close");

  assert.deepEqual(
    afterReset.map((item: any) => [item.name, item.frame]),
    [
      ["Top", undefined],
      ["Two", "f2"],
    ],
  );
  assert.deepEqual(
    afterClose.map((item: any) => [item.name, item.frame]),
    [
      ["Top", undefined],
      ["Two", "f1"],
    ],
  );
});

test("a frame session that is gone at its read is left out, and the call answers", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: () => {
      env.chrome.debugger.frames.delete("s1"); // Chrome forgot s1, and no event came.
      return root(node("button", { name: "Top" }));
    },
    s1: rootAt(FRAME_URL, node("button", { name: "Frame" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);

  const response = await readPage(env, "read");

  assert.equal(response.ok, true);
  assert.deepEqual(response.result.page.items, [{ ref: "e1", role: "button", name: "Top" }]);
  assert.deepEqual(response.cdp, [TREE, TREE]);
  assert.equal(env.chrome.debugger.sentTo("s1").filter((entry) => entry.method === TREE).length, 1);
});

test("a frame read that Chrome ends with Detached while handling command is left out, and the call answers", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top" })),
    s1: () => {
      throw new Error(DETACHED_TEXT); // The frame went during its read.
    },
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);

  const response = await readPage(env, "read");

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.page.items, [{ ref: "e1", role: "button", name: "Top" }]);
  assert.deepEqual(response.cdp, [TREE, TREE]);
});

test("a frame session detached before the read is not read", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top" })),
    s1: rootAt(FRAME_URL, node("button", { name: "Frame" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  env.chrome.debugger.detachFrame(TAB, "s1");
  await flush();

  const response = await readPage(env, "read");

  assert.deepEqual(response.result.page.items, [{ ref: "e1", role: "button", name: "Top" }]);
  assert.deepEqual(response.cdp, [TREE]);
  assert.deepEqual(
    env.chrome.debugger.sentTo("s1").filter((entry) => entry.method === TREE),
    [],
  );
});

test("a failed top read fails the call, and a frame read that Chrome refuses for another reason fails it too", async (t) => {
  const env = await bootRead(t);
  const trees = useTrees(env, { top: root(node("button", { name: "Top" })) });
  env.chrome.debugger.failMethod(TREE, "hunter2");

  const top = await readPage(env, "top");

  assert.deepEqual(top.error, refused(TREE));
  assert.deepEqual(top.cdp, [...FIRST_ATTACH, TREE]);

  trees.s1 = () => {
    throw new Error("hunter2");
  };
  await withFrame(env);
  const frame = await readPage(env, "frame");

  assert.deepEqual(frame.error, refused(TREE));
  assert.doesNotMatch(JSON.stringify([top, frame]), /hunter2/);
  assert.equal(env.mods.tree.tableOf(TAB), undefined, "no read was stored");
});

// --- Same-process frames (#164; spec 17.3, Refs, record item 10, and Frames, the record
// of #164). The frame map gives each one, from Page.frameNavigated with a parent, and
// it reads with its frameId in the session of its process.

const SAME_PAGE_URL = "http://127.0.0.1:8765/m2/frame_same.html";

// m2/frame_same.html: the <iframe> "Same frame" of frame_inner.html, a frame of the top
// process, with the field "Frame name" and the button "Frame alert". The top session
// answers its own tree with no params, and the tree of a frame for its frameId.
function sameTrees(frames: Record<string, SessionTree> = {}): SessionTree {
  const top = root(node("heading", { name: "Same page", backend: 5 }), node("Iframe", { name: "Same frame", backend: 6 }));
  const same = rootAt(SAME_URL, node("textbox", { name: "Frame name", backend: 31 }), node("button", { name: "Frame alert", backend: 32 }));
  return byFrame(top, { SAME: same, ...frames });
}

function sameFrame(env: Env, id = "SAME", loaderId = "L2", parentId = "TOP", sessionId?: string) {
  navigated(env, { id, parentId, loaderId, url: SAME_URL }, sessionId);
}

function treeParams(env: Env) {
  return treeSends(env).map((entry) => [entry.sessionId, entry.params]);
}

test("HOP read_page on m2/frame_same.html lists \"Frame name\" of the same-process frame with frame f1 after the top items, read with its frameId in the top session, and resolveRef gives its frame", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: sameTrees() });
  await env.mods.cdp.attach(CLIENT, TAB);
  navigated(env, { id: "TOP", loaderId: "L1", url: SAME_PAGE_URL });
  sameFrame(env);

  const response = await readPage(env, "read", { filter: "interactive" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.page.items, [
    { ref: "e1", role: "heading", name: "Same page" },
    { ref: "e3", role: "textbox", name: "Frame name", frame: "f1" },
    { ref: "e4", role: "button", name: "Frame alert", frame: "f1" },
  ]);
  validateResult("read_page", response.result);
  assert.deepEqual(response.cdp, [TREE, TREE]);
  assert.deepEqual(treeParams(env), [
    [undefined, undefined],
    [undefined, { frameId: "SAME" }],
  ]);
  assert.deepEqual(resolve(env, "e3"), {
    ref: "e3",
    backendNodeId: 31,
    frameId: "SAME",
    frame: "f1",
    role: "textbox",
    name: "Frame name",
    state: [],
  });

  sameFrame(env, "SAME", "L3"); // The frame loads a new document.

  assert.deepEqual(refError(env, "e3"), STALE_REF);
  assert.equal(resolve(env, "e1").backendNodeId, 5);
});

test("a same-process frame in a frame session reads with its frameId in that session, after the frame session, and the root of the session reads with no params", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top" })),
    s1: byFrame(rootAt(FRAME_URL, node("button", { name: "Outer", backend: 40 })), {
      INNER: rootAt(`${FRAME_URL}?inner`, node("button", { name: "Inner", backend: 41 })),
    }),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  navigated(env, { id: "S1", parentId: "TOP", loaderId: "L2" }, "s1");
  navigated(env, { id: "INNER", parentId: "S1", loaderId: "L3", url: `${FRAME_URL}?inner` }, "s1");

  const items = await itemsOf(env, "read");

  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "Top" },
    { ref: "e2", role: "button", name: "Outer", frame: "f1" },
    { ref: "e3", role: "button", name: "Inner", frame: "f2" },
  ]);
  assert.deepEqual(treeParams(env), [
    [undefined, undefined],
    ["s1", undefined],
    ["s1", { frameId: "INNER" }],
  ]);
  assert.deepEqual(resolve(env, "e3").sessionId, "s1");
  assert.deepEqual(resolve(env, "e3").frameId, "INNER");
});

test("nested same-process frames each read with their own frameId, in the order of their frame ids", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: sameTrees({ DEEP: rootAt(SAME_URL, node("button", { name: "Deep", backend: 51 })) }) });
  await env.mods.cdp.attach(CLIENT, TAB);
  sameFrame(env);
  sameFrame(env, "DEEP", "L4", "SAME");

  const items = await itemsOf(env, "read", { filter: "interactive" });

  assert.deepEqual(
    items.map((item: any) => [item.name, item.frame]),
    [
      ["Same page", undefined],
      ["Frame name", "f1"],
      ["Frame alert", "f1"],
      ["Deep", "f2"],
    ],
  );
  assert.deepEqual(treeParams(env).slice(1), [
    [undefined, { frameId: "SAME" }],
    [undefined, { frameId: "DEEP" }],
  ]);
});

test("a same-process frame whose read Chrome refuses is left out, and the call answers", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: sameTrees() });
  await env.mods.cdp.attach(CLIENT, TAB);
  sameFrame(env, "GONE"); // Not in the tree answers: Chrome gives NO_FRAME_TEXT.

  const response = await readPage(env, "read", { filter: "interactive" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.page.items, [{ ref: "e1", role: "heading", name: "Same page" }]);
  assert.deepEqual(response.cdp, [TREE, TREE]);
  assert.doesNotMatch(JSON.stringify(response), new RegExp(NO_FRAME_TEXT));
});

test("a same-process frame that left the page is not read, and its ref gives the frame-gone stale_ref", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: sameTrees() });
  await env.mods.cdp.attach(CLIENT, TAB);
  sameFrame(env);
  await itemsOf(env, "first");

  env.chrome.debugger.emit(TAB, "Page.frameDetached", { frameId: "SAME", reason: "remove" });

  assert.deepEqual(refError(env, "e3"), FRAME_GONE);
  const second = await readPage(env, "second", { filter: "interactive" });
  assert.deepEqual(second.result.page.items, [{ ref: "e5", role: "heading", name: "Same page" }]);
  assert.deepEqual(second.cdp, [TREE]);
});

test("a frame that the frame map puts in the top process while its frame session stays reads once, in its session", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: sameTrees({ S1: rootAt(FRAME_URL, node("button", { name: "Twice" })) }),
    s1: rootAt(FRAME_URL, node("textbox", { name: "Name" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  navigated(env, { id: "S1", parentId: "TOP", loaderId: "L2" }); // In the top session.

  const items = await itemsOf(env, "read", { filter: "interactive" });

  assert.deepEqual(items.map((item: any) => [item.name, item.frame]), [
    ["Same page", undefined],
    ["Name", "f1"],
  ]);
  assert.deepEqual(treeParams(env), [
    [undefined, undefined],
    ["s1", undefined],
  ]);
});

test("a new top document drops the same-process frames of the old one, also under an old top frame id, and a navigated frame drops the frames under it", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: sameTrees({
      DEEP: rootAt(SAME_URL, node("button", { name: "Deep", backend: 51 })),
      NEXT: rootAt(SAME_URL, node("button", { name: "Next", backend: 52 })),
    }),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  navigated(env, { id: "TOP", loaderId: "L1" });
  sameFrame(env);
  sameFrame(env, "DEEP", "L4", "SAME");

  sameFrame(env, "SAME", "L5"); // SAME loads a new document: DEEP was in the old one.
  const afterFrame = await itemsOf(env, "after-frame", { filter: "interactive" });
  navigated(env, { id: "TOP-2", loaderId: "L6" }); // A new top document, with a new frame id.
  const afterTop = await itemsOf(env, "after-top", { filter: "interactive" });
  sameFrame(env, "NEXT", "L7", "TOP-2");
  const afterNext = await itemsOf(env, "after-next", { filter: "interactive" });

  assert.deepEqual(afterFrame.map((item: any) => item.name), ["Same page", "Frame name", "Frame alert"]);
  assert.deepEqual(afterTop.map((item: any) => item.name), ["Same page"]);
  assert.deepEqual(afterNext.map((item: any) => [item.name, item.frame]), [
    ["Same page", undefined],
    ["Next", "f2"],
  ]);
  assert.equal(env.mods.tabState.frameOf(TAB, "DEEP"), undefined);
  assert.deepEqual(
    treeParams(env).filter(([, params]) => params !== undefined),
    [[undefined, { frameId: "SAME" }], [undefined, { frameId: "NEXT" }]],
    "no read of a frame of an old document",
  );
});

test("the root frame of the top session and of a frame session never read with a frameId", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(node("button", { name: "Top" })),
    s1: rootAt(FRAME_URL, node("button", { name: "Frame" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  navigated(env, { id: "TOP", loaderId: "L1" });
  navigated(env, { id: "TOP-OLD", loaderId: "L0" }); // An old entry of a top frame.
  navigated(env, { id: "S1", parentId: "TOP", loaderId: "L2" }, "s1");

  await itemsOf(env, "read");

  assert.deepEqual(treeParams(env), [
    [undefined, undefined],
    ["s1", undefined],
  ]);
});

// --- Generation (spec 17.3, Refs, item 1, and record items 8 and 9)

test("two reads of the same tree give the same generation and the same refs", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A", "B", "C")) });

  const first = await readPage(env, "first");
  const second = await readPage(env, "second");

  assert.equal(first.result.result.generation, 1);
  assert.equal(second.result.result.generation, 1);
  assert.deepEqual(second.result.page.items, first.result.page.items);
  assert.deepEqual(refsOf(second.result.page.items), ["e1", "e2", "e3"]);
});

test("a changed node count gives generation + 1 and refs from the next free number", async (t) => {
  const env = await bootRead(t);
  const trees = useTrees(env, { top: root(...buttons("A", "B", "C")) });
  const first = await readPage(env, "first");

  trees.top = root(...buttons("A", "B", "C", "D"));
  const second = await readPage(env, "second");

  assert.equal(first.result.result.generation, 1);
  assert.equal(second.result.result.generation, 2);
  assert.deepEqual(refsOf(second.result.page.items), ["e4", "e5", "e6", "e7"]);
});

test("the same count with other nodes, a new root url, or a new top loader id give generation + 1", async (t) => {
  const env = await bootRead(t);
  const a = node("button", { name: "A", backend: 11 });
  const trees = useTrees(env, { top: root(a, node("button", { name: "B", backend: 12 })) });
  const reads = [await readPage(env, "first")];

  // The same node count, and one other node.
  const other = node("button", { name: "B", backend: 13 });
  trees.top = root(a, other);
  reads.push(await readPage(env, "other-node"));

  trees.top = rootAt(`${PAGE_URL}#next`, a, other);
  reads.push(await readPage(env, "new-url"));

  navigated(env, { id: "TOP", loaderId: "L1" });
  reads.push(await readPage(env, "new-loader"));

  reads.push(await readPage(env, "same"));

  assert.deepEqual(
    reads.map((read) => read.result.result.generation),
    [1, 2, 3, 4, 4],
  );
  assert.deepEqual(
    reads.map((read) => refsOf(read.result.page.items)),
    [
      ["e1", "e2"],
      ["e3", "e4"],
      ["e5", "e6"],
      ["e7", "e8"],
      ["e7", "e8"],
    ],
  );
});

test("the first read gives generation 1, and a reset keeps both counters", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A", "B")) });
  assert.equal(env.mods.tree.generationOf(TAB), 0);
  const first = await readPage(env, "first");

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);
  const second = await readPage(env, "second");

  assert.equal(first.result.result.generation, 1);
  assert.deepEqual(refsOf(first.result.page.items), ["e1", "e2"]);
  assert.deepEqual(second.cdp, [...FIRST_ATTACH, TREE], "the read is on a new link");
  assert.equal(second.result.result.generation, 2);
  assert.deepEqual(refsOf(second.result.page.items), ["e3", "e4"]);
});

// --- Cap and cursor (spec 17.3, Refs, item 3)

test("max_items 2 on 5 items gives 2 items and more_cursor g1:2, and the cursor gives the next items", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A", "B", "C", "D", "E")) });

  const first = await readPage(env, "first", { max_items: 2 });
  const second = await readPage(env, "second", { max_items: 2, cursor: first.result.result.more_cursor });
  const last = await readPage(env, "last", { max_items: 2, cursor: second.result.result.more_cursor });

  assert.deepEqual(first.result.page.items.map((item: any) => item.name), ["A", "B"]);
  assert.deepEqual(first.result.result, { generation: 1, more_cursor: "g1:2" });
  assert.deepEqual(second.result.page.items.map((item: any) => item.name), ["C", "D"]);
  assert.deepEqual(second.result.result, { generation: 1, more_cursor: "g1:4" });
  assert.deepEqual(last.result.page.items, [{ ref: "e5", role: "button", name: "E" }]);
  assert.deepEqual(last.result.result, { generation: 1 });
});

test("the cursor of filter interactive counts interactive items", async (t) => {
  const env = await bootRead(t);
  const text = (name: string) => node("StaticText", { name });
  useTrees(env, { top: root(text("x"), ...buttons("A"), text("y"), ...buttons("B", "C")) });

  const first = await readPage(env, "first", { filter: "interactive", max_items: 2 });
  const next = await readPage(env, "next", { filter: "interactive", cursor: first.result.result.more_cursor });

  assert.deepEqual(first.result.page.items.map((item: any) => item.ref), ["e2", "e4"]);
  assert.deepEqual(first.result.result, { generation: 1, more_cursor: "g1:2" });
  assert.deepEqual(next.result.page.items, [{ ref: "e5", role: "button", name: "C" }]);
});

test("a cursor of an older generation gives stale_ref", async (t) => {
  const env = await bootRead(t);
  const trees = useTrees(env, { top: root(...buttons("A", "B", "C")) });
  const first = await readPage(env, "first", { max_items: 2 });

  trees.top = root(...buttons("A", "B", "C", "D"));
  const stale = await readPage(env, "stale", { max_items: 2, cursor: first.result.result.more_cursor });

  assert.equal(first.result.result.more_cursor, "g1:2");
  assert.deepEqual(stale.error, STALE_CURSOR);
  assert.deepEqual(stale.cdp, [TREE]);
});

for (const cursor of [
  "abc",
  "g0:1",
  "g1:-1",
  "g1:01",
  "g01:1",
  "G1:2",
  "1:2",
  "g1:2:3",
  "g1:2 ",
  " g1:2",
  "g1.5:2",
  "g99999999999999999999:1",
  "g1:99999999999999999999",
  "",
]) {
  test(`a malformed cursor gives bad_args, repeats no value, and sends nothing: ${JSON.stringify(cursor)}`, async (t) => {
    const env = await bootRead(t);
    useTrees(env, { top: root(...buttons("A")) });

    const response = await readPage(env, "read", { cursor });

    assert.deepEqual(response.error, BAD_CURSOR);
    assert.equal("cdp" in response, false);
    assert.deepEqual(env.chrome.debugger.logged("attach"), []);
    assert.deepEqual(env.chrome.debugger.logged("sendCommand"), []);
  });
}

test("a cursor past the end gives items [] and no more_cursor", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A", "B")) });
  await readPage(env, "first");

  const past = await readPage(env, "past", { cursor: "g1:10" });

  assert.equal(past.ok, true);
  assert.deepEqual(past.result.page.items, []);
  assert.deepEqual(past.result.result, { generation: 1 });
  validateResult("read_page", past.result);
});

// --- Canvas (spec 17.3, Results, item 1, and Refs, record item 11)

test("a Canvas node and 1 button give canvas true", async (t) => {
  const env = await bootRead(t);
  const trees = useTrees(env, { top: root(node("Canvas"), ...buttons("Play")) });

  const one = await readPage(env, "one");
  trees.top = root(node("Canvas"), ...buttons("A", "B", "C", "D"));
  const four = await readPage(env, "four");

  assert.deepEqual(one.result.result, { generation: 1, canvas: true });
  validateResult("read_page", one.result);
  assert.equal(four.result.result.canvas, true, "4 interactive items are fewer than 5");
});

for (const [name, kids] of [
  ["a Canvas with 5 interactive items", [node("Canvas"), ...buttons("A", "B", "C", "D", "E")]],
  ["an ignored Canvas with 1 button", [node("Canvas", { ignored: true }), ...buttons("Play")]],
  ["1 button with no Canvas", buttons("Play")],
]) {
  test(`${name} gives no canvas key`, async (t) => {
    const env = await bootRead(t);
    useTrees(env, { top: root(...kids) });

    const response = await readPage(env, "read");

    assert.deepEqual(response.result.result, { generation: 1 });
  });
}

test("a Canvas in a frame session counts", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("Play")), s1: rootAt(FRAME_URL, node("Canvas")) });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);

  const response = await readPage(env, "read");

  assert.equal(response.result.result.canvas, true);
});

// --- resolveRef (spec 17.3, Refs, items 2 and 4, and record items 8 and 10)

test("resolveRef gives the session, the backend node id, the role, the name, and the state of a ref", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(
      node("StaticText", { name: "Intro", backend: 30 }),
      node("button", { name: "Save", backend: 31, props: [prop("disabled", true)] }),
    ),
  });
  await readPage(env, "read");

  assert.deepEqual(resolve(env, "e2"), {
    ref: "e2",
    backendNodeId: 31,
    role: "button",
    name: "Save",
    state: ["disabled"],
  });
  assert.equal(resolve(env, "e1").backendNodeId, 30);
});

test("resolveRef gives stale_ref for a ref of an older generation, also after a newer read returned refs", async (t) => {
  const env = await bootRead(t);
  const trees = useTrees(env, { top: root(...buttons("Edit", "Delete")) });
  const old = refsOf(await itemsOf(env, "first"));

  // The Delete of the old e2 is gone, and Archive takes its place.
  trees.top = root(...buttons("Edit", "Archive", "Share"));
  const fresh = refsOf(await itemsOf(env, "second"));

  assert.deepEqual(old, ["e1", "e2"]);
  assert.deepEqual(fresh, ["e3", "e4", "e5"]);
  for (const ref of old) assert.deepEqual(refError(env, ref), STALE_REF, ref);
  assert.equal(resolve(env, "e4").name, "Archive");
});

test("resolveRef gives stale_ref after a new loader id of the top document", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A")) });
  await readPage(env, "first");
  assert.equal(resolve(env, "e1").name, "A");

  navigated(env, { id: "TOP", loaderId: "L1" });
  assert.deepEqual(refError(env, "e1"), STALE_REF, "the first loader id after the read");

  const second = await itemsOf(env, "second");
  assert.deepEqual(refsOf(second), ["e2"]);
  assert.equal(resolve(env, "e2").name, "A");

  navigated(env, { id: "TOP", loaderId: "L2" });
  assert.deepEqual(refError(env, "e2"), STALE_REF);
});

test("after resetTab an old ref gives stale_ref, also after the next read", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A", "B")) });
  await readPage(env, "first");

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);

  assert.deepEqual(refError(env, "e1"), STALE_REF);
  const next = await itemsOf(env, "next");
  assert.deepEqual(refsOf(next), ["e3", "e4"]);
  assert.deepEqual(refError(env, "e1"), STALE_REF);
  assert.deepEqual(refError(env, "e2"), STALE_REF);
  assert.equal(resolve(env, "e3").name, "A");
});

test("resolveRef gives stale_ref when the frame session of the ref is gone", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(...buttons("Top")),
    s1: rootAt(FRAME_URL, node("textbox", { name: "Name" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  await readPage(env, "read");
  assert.equal(resolve(env, "e2").sessionId, "s1");

  env.chrome.debugger.detachFrame(TAB, "s1");
  await flush();

  assert.deepEqual(refError(env, "e2"), FRAME_GONE);
  assert.equal(resolve(env, "e1").name, "Top");
});

test("resolveRef gives stale_ref when the frame of the ref moved to another session", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(...buttons("Top")),
    s1: rootAt(FRAME_URL, node("textbox", { name: "Name" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  navigated(env, { id: "S1", parentId: "TOP", loaderId: "L2" }, "s1");
  await readPage(env, "read");

  // The frame now navigates in the top session, as a frame of the same process.
  navigated(env, { id: "S1", parentId: "TOP", loaderId: "L2" });

  assert.deepEqual(refError(env, "e2"), FRAME_GONE);
});

test("resolveRef gives stale_ref for an unknown ref and for a tab with no table, and the message holds no page text", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("Secret button")) });
  await readPage(env, "read");
  await env.mods.cdp.attach(CLIENT, OTHER_TAB);

  const errors = [refError(env, "e99"), refError(env, "e1", OTHER_TAB), refError(env, "e1", 404)];

  for (const error of errors) assert.deepEqual(error, STALE_REF);
  assert.doesNotMatch(JSON.stringify(errors), /Secret/);
});

test("nodeOf gives the role and name of any node of the stored tree by session and backend node id", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(
      node("generic", { backend: 40, kids: [node("button", { name: "Buy", backend: 41 })] }),
      node("StaticText", { name: "Buy", backend: 42 }),
    ),
    s1: rootAt(FRAME_URL, node("textbox", { name: "Name", backend: 41 })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);
  const { nodeOf } = env.mods.tree;
  assert.equal(nodeOf(TAB, undefined, 41), undefined, "no stored tree yet");
  await readPage(env, "read");

  assert.deepEqual(nodeOf(TAB, undefined, 41), { role: "button", name: "Buy" });
  assert.deepEqual(nodeOf(TAB, undefined, 40), { role: "generic", name: "" }, "a node with no ref");
  assert.deepEqual(nodeOf(TAB, "s1", 41), { role: "textbox", name: "Name" });
  assert.equal(nodeOf(TAB, undefined, 99), undefined);
  assert.equal(nodeOf(TAB, "s2", 41), undefined);
});

// --- Result and CDP (spec 17.3, Results, item 1, and 18.1)

test("the result is tab_id, a page block with items, and result, and passes the schema", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(
      node("Canvas"),
      node("button", { name: "Press me" }),
      node("textbox", { name: "Name", value: "ada", props: [prop("focused", true)] }),
    ),
    s1: rootAt(FRAME_URL, node("checkbox", { name: "Agree", props: [prop("checked", "true", "tristate")] })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  await withFrame(env);

  const first = await readPage(env, "first", { max_items: 2 });
  const next = await readPage(env, "next", { cursor: first.result.result.more_cursor });

  assert.deepEqual(first.result, {
    tab_id: TAB,
    page: {
      untrusted: true,
      url: PAGE_URL,
      title: TITLE,
      items: [
        { ref: "e1", role: "button", name: "Press me" },
        { ref: "e2", role: "textbox", name: "Name", value: "ada", state: ["focused"] },
      ],
    },
    result: { generation: 1, more_cursor: "g1:2", canvas: true },
  });
  validateResult("read_page", first.result);
  assert.deepEqual(next.result.page.items, [
    { ref: "e3", role: "checkbox", name: "Agree", state: ["checked"], frame: "f1" },
  ]);
  validateResult("read_page", next.result);
});

for (const [name, reply] of [
  ["a reply with no nodes", {}],
  ["an empty node list", { nodes: [] }],
  ["a root alone", root()],
] as const) {
  test(`an empty tree gives items [] and passes the schema: ${name}`, async (t) => {
    const env = await bootRead(t);
    useTrees(env, { top: reply });

    const response = await readPage(env, "read", { filter: "interactive" });

    assert.deepEqual(response.result, {
      tab_id: TAB,
      page: { untrusted: true, url: PAGE_URL, title: TITLE, items: [] },
      result: { generation: 1 },
    });
    validateResult("read_page", response.result);
  });
}

test("read_page sends only Accessibility.getFullAXTree after the first-attach commands, one for each session, with no parameters", async (t) => {
  const env = await bootRead(t);
  useTrees(env, {
    top: root(...buttons("Top")),
    s1: rootAt(FRAME_URL, ...buttons("Outer")),
    s2: rootAt(FRAME_URL, ...buttons("Inner")),
  });

  const first = await readPage(env, "first");
  await withFrame(env, "s1");
  await withFrame(env, "s2", "s1");
  const second = await readPage(env, "second", { filter: "interactive" });

  assert.deepEqual(first.cdp, [...FIRST_ATTACH, TREE]);
  assert.deepEqual(second.cdp, [TREE, TREE, TREE]);
  assert.deepEqual(
    treeSends(env).map((entry) => [entry.sessionId, entry.params]),
    [
      [undefined, undefined],
      [undefined, undefined],
      ["s1", undefined],
      ["s2", undefined],
    ],
  );
  const others = commands(env.chrome).filter((method) => method !== TREE);
  assert.deepEqual(others, [...FIRST_ATTACH, ...FIRST_ATTACH, ...FIRST_ATTACH], "the attach of the top, s1, and s2");
});

// --- The site of the page that was read (#252; spec 17.4, Site permission, item 11 (7))

// The tree read finds the tab on `url`, as after a redirect that committed after the step
// site of the checks.
function landOnRead(env: Env, url: string) {
  useTrees(env, {
    top: () => {
      env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB)!, url });
      return root(...buttons("Private"));
    },
  });
}

test("a read that finds its tab on a site with no answer after the read asks for that site and gives no content", async (t) => {
  const env = await bootRead(t);
  landOnRead(env, "http://localhost:9001/mail.html");

  env.port.deliver(request("landed", "read_page", { tab_id: TAB, filter: "all" }));
  const response = await responded(env, "landed");

  assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant("localhost:9001") });
  assert.equal(JSON.stringify(response).includes("Private"), false);
  assert.equal(env.mods.tree.tableOf(TAB), undefined, "no tree of that site is stored");
});

test("a read that finds its tab on a site with a saved answer after the read gives its items", async (t) => {
  const env = await bootRead(t);
  await env.mods.permStore.saveSite("localhost:9001", "session");
  landOnRead(env, "http://localhost:9001/mail.html");

  assert.deepEqual(refsOf(await itemsOf(env, "landed")), ["e1"]);
});

test("a read that finds its tab on a blocked site after the read gives site_blocked and no content (#253)", async (t) => {
  const env = await bootRead(t);
  await sayLists(env, { block: [{ host: "localhost:9001", source: "user" }] });
  landOnRead(env, "http://localhost:9001/mail.html");

  env.port.deliver(request("landed", "read_page", { tab_id: TAB, filter: "all" }));
  const response = await responded(env, "landed");

  assert.deepEqual(response.error, {
    code: "site_blocked",
    message: "This site is blocked (source: user).",
    fix: "Do not open this site. Tell the user that it is blocked.",
    source: "user",
  });
  assert.equal(JSON.stringify(response).includes("Private"), false);
  assert.equal(env.mods.tree.tableOf(TAB), undefined, "no tree of that site is stored");
});

// --- Races (spec 17.3, Refs, record item 8)

test("a read_page that outlives a reset writes nothing into the new link", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A")) });
  // The page header comes after the read, and the steps block (#253) and site (#252) of the
  // checks read first.
  const gate = holdFirst(env.chrome.tabs, "get", 2);
  env.port.deliver(request("read", "read_page", { tab_id: TAB, filter: "all" }));
  await flush();
  assert.equal(answered(env, "read"), false);
  assert.equal(treeSends(env).length, 1);

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await env.mods.cdp.attach(CLIENT, TAB);
  gate.resolve();
  await flush();

  assert.deepEqual(responseTo(env.port, "read").error, detachedError(TAB));
  assert.notEqual(env.mods.tabState.stateOf(TAB), undefined, "the new link");
  assert.equal(env.mods.tree.tableOf(TAB), undefined);
  assert.equal(env.mods.tree.generationOf(TAB), 0, "the counters did not move");
});

// After a call has its answer, its session sends nothing more, so only a read with no
// frame session can still end. It numbers from the next free number, so the refs that
// the model has are all stale.
test("a read that ends after its call has its answer leaves every older ref stale", async (t) => {
  const env = await bootRead(t);
  const trees = useTrees(env, { top: root(...buttons("A", "B")) });
  assert.deepEqual(refsOf(await itemsOf(env, "first")), ["e1", "e2"]);
  const gate = Promise.withResolvers<void>();
  trees.top = async () => {
    await gate.promise;
    return root(...buttons("A", "B", "C"));
  };

  env.port.deliver(request("late", "read_page", { tab_id: TAB, filter: "all" }));
  await flush();
  assert.equal(answered(env, "late"), false);
  const dialog = { url: PAGE_URL, message: "Hi", type: "alert", hasBrowserHandler: false };
  env.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", dialog);
  await flush();
  assert.equal(responseTo(env.port, "late").error.code, "dialog_open");

  gate.resolve();
  await flush();

  assert.equal(env.mods.tree.generationOf(TAB), 2);
  assert.deepEqual(refError(env, "e1"), STALE_REF);
  assert.deepEqual(refError(env, "e2"), STALE_REF);
  assert.equal(resolve(env, "e3").name, "A", "the late read numbers from the next free number");
});

// --- Lifecycle (spec 17.3, Refs, item 4, and record item 8)

test("after a worker start an old tab id gives unknown_tab, and resolveRef gives stale_ref", async (t) => {
  const env = await bootRead(t);
  useTrees(env, { top: root(...buttons("A")) });
  await readPage(env, "first");

  await restart(env);
  await sayHello(env, NAME);
  const gone = await readPage(env, "gone");

  assert.deepEqual(gone.error, unknownTabError(TAB));
  assert.deepEqual(refError(env, "e1"), STALE_REF);
  assert.equal(env.mods.tree.generationOf(TAB), 0);
});

test("a closed tab forgets its generation and its ref number", async (t) => {
  const env = await bootRead(t);
  const trees = useTrees(env, { top: root(...buttons("A")) });
  await readPage(env, "first");
  trees.top = root(...buttons("A", "B"));
  await readPage(env, "second");
  assert.equal(env.mods.tree.generationOf(TAB), 2);

  env.chrome.closeTab(TAB);
  env.chrome.debugger.closeTarget(TAB);
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);
  assert.equal(env.mods.tree.generationOf(TAB), 0);

  // The fake can give the id again, which Chrome does not do, to show the ref number.
  env.chrome.tabs.closed.delete(TAB);
  env.chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE_URL, title: TITLE });
  await env.mods.store.addTab(CLIENT, TAB);
  const again = await readPage(env, "again");

  assert.equal(again.result.result.generation, 1);
  assert.deepEqual(refsOf(again.result.page.items), ["e1", "e2"]);
});

test("refBase starts again at 0 when a numbering would pass e999999", () => {
  assert.equal(refBase(0, 5), 0);
  assert.equal(refBase(40, 5), 40);
  assert.equal(refBase(REF_LIMIT - 5, 5), REF_LIMIT - 5, "the last ref is e999999");
  assert.equal(refBase(REF_LIMIT - 4, 5), 0);
  assert.equal(refBase(REF_LIMIT, 1), 0);
});

test("REF_LIMIT matches the ref pattern of the schema", () => {
  const pattern = new RegExp(readJson(join(SCHEMA_DIR, MESSAGES)).$defs.ref.pattern);
  assert.equal(REF_LIMIT, 999_999);
  assert.match(`e${REF_LIMIT}`, pattern);
  assert.match("e1", pattern);
  assert.doesNotMatch(`e${REF_LIMIT + 1}`, pattern);
});
