// The real page_text, driven by the frames that reach the worker. The trees here and
// in fixtures/ax_fields.json are hand-written from the protocol and spec 17.1, Tool
// details, item 7, and gate G1 reads a real page. fixtures/ax_contenteditable.json is
// captured from Chrome 156 on the test pages (2026-11-06), in a `scratch debug` Chrome.
// Only `frameId` and the port of `url` changed, and `name.sources` is left out.
// `fields_added` is fields.html with markup added by script, and `design_mode` is
// text.html with `designMode` on.
// `nodes` comes out breadth-first, as Blink emits it (from source, not tested live).

import assert from "node:assert/strict";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { detachedError } from "../dist/cdp_errors.js";
import { unknownTabError } from "../dist/dispatch.js";
import {
  answered,
  bootWorker,
  commands,
  type Env,
  type FakeChrome,
  FIRST_ATTACH,
  flush,
  openBlank,
  readFixture,
  refused,
  request,
  responseTo,
  restart,
  sayHello,
  validateResult,
} from "./fake_chrome.ts";
import { EXT_DIR, readJson } from "./support.ts";

const NAME = "hermes";
const OTHER_CLIENT = "777";
const OTHER_NAME = "codex";
const NEVER_TAB = 5555;

const TREE = "Accessibility.getFullAXTree";
const PAGE_URL = "http://127.0.0.1:8765/text.html";
const TITLE = "LBA text";
const FRAME = "LBA-FRAME";
const DEFAULT_MAX = 20_000;
const CAP = 100_000;
const WALK_LIMIT = 64;

const BAD_CURSOR = {
  code: "bad_args",
  message: "This cursor did not come from page_text.",
  fix: "Call page_text with no cursor to start again.",
  source: "builtin",
};

const FIXTURE = readJson(join(EXT_DIR, "test", "fixtures", "ax_fields.json"));
const CAPTURED = () => readJson(join(EXT_DIR, "test", "fixtures", "ax_contenteditable.json"));
const FIXTURE_TEXT = "LBA-KEEP-HEADING\nLBA-KEEP-FIRST\nLBA-KEEP-SECOND\nLBA-KEEP-LAST";

type Shape = {
  role: string;
  name?: unknown;
  value?: string;
  ignored?: boolean;
  properties?: unknown;
  kids?: Shape[];
};

// A leaf has no `childIds`, and the fixture has an empty list, so both forms pass.
function axNode(shape: Shape, nodeId: string, parentId?: string, kids: string[] = []) {
  const { role, name, value, properties, ignored = false } = shape;
  return {
    nodeId,
    ignored,
    role: { type: "role", value: role },
    ...(name === undefined ? {} : { name: { type: "computedString", value: name } }),
    ...(value === undefined ? {} : { value: { type: "string", value } }),
    ...(properties === undefined ? {} : { properties }),
    ...(parentId === undefined ? { frameId: FRAME } : { parentId }),
    ...(kids.length === 0 ? {} : { childIds: kids }),
  };
}

// The queue keeps a deep shape off the call stack.
function treeOf(root: Shape) {
  const nodes: any[] = [];
  const queue: { shape: Shape; nodeId: string; parentId?: string }[] = [{ shape: root, nodeId: "1" }];
  let count = 1;
  for (const { shape, nodeId, parentId } of queue) {
    const kids = (shape.kids ?? []).map((kid) => ({
      shape: kid,
      nodeId: String(++count),
      parentId: nodeId,
    }));
    queue.push(...kids);
    nodes.push(axNode(shape, nodeId, parentId, kids.map((kid) => kid.nodeId)));
  }
  return { nodes };
}

function underRoot(...kids: Shape[]) {
  return treeOf({ role: "RootWebArea", name: "LBA root", kids });
}

function text(name: unknown): Shape {
  return { role: "StaticText", name };
}

function textTree(names: unknown[]) {
  return underRoot(...names.map(text));
}

function editable(value: unknown) {
  return { name: "editable", value: { type: "token", value } };
}

// A plain `<div contenteditable>` has no field role. The role here is from general
// knowledge, not tested live.
function holder(properties: unknown, ...kids: Shape[]): Shape {
  return { role: "generic", properties, kids };
}

function setTree(chrome: FakeChrome, tree: unknown) {
  chrome.debugger.results.set(TREE, tree);
}

async function bootText(t: TestContext) {
  const env = await bootWorker(t);
  await sayHello(env, NAME);
  const tabId = await openLoaded(env, "open");
  return { env, chrome: env.chrome, tabId };
}

async function openLoaded(env: Env, id: string) {
  const tabId = await openBlank(env, id);
  env.chrome.finishLoad(tabId, { url: PAGE_URL, title: TITLE });
  await flush();
  return tabId;
}

async function read(env: Env, id: string, args: object) {
  env.port.deliver(request(id, "page_text", args));
  await flush();
  return responseTo(env.port, id);
}

async function textOf(env: Env, tabId: number, tree: unknown, id = "read") {
  setTree(env.chrome, tree);
  return (await read(env, id, { tab_id: tabId })).result.page.text;
}

// Follows `more_cursor` to the end, and gives each page. The limit makes a cursor that
// does not move a failure and not a hang.
async function walk(env: Env, tabId: number, max_chars: number) {
  const pages: string[] = [];
  let cursor: string | undefined;
  do {
    assert.ok(pages.length < WALK_LIMIT, "the cursor walk did not end");
    const args = { tab_id: tabId, max_chars, ...(cursor === undefined ? {} : { cursor }) };
    const { result } = await read(env, `page-${pages.length}`, args);
    pages.push(result.page.text);
    cursor = result.result.more_cursor;
  } while (cursor !== undefined);
  return pages;
}

function digits(length: number) {
  return "0123456789".repeat(Math.ceil(length / 10)).slice(0, length);
}

function walkIds(nodes: any[]) {
  const byId = new Map(nodes.map((node) => [node.nodeId, node]));
  const visit = (node: any): string[] => [
    node.nodeId,
    ...node.childIds.flatMap((id: string) => visit(byId.get(id))),
  ];
  return visit(nodes.find((node) => node.parentId === undefined));
}

// --- Chain

test("HOP page_text with only tab_id, max_chars and cursor: page.text, untrusted and more_cursor reach the outbound response", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["abcdefghij"]));
  const page = { untrusted: true, url: PAGE_URL, title: TITLE };

  const first = await read(env, "first", { tab_id: tabId, max_chars: 4 });
  assert.deepEqual(first.result, {
    tab_id: tabId,
    page: { ...page, text: "abcd" },
    result: { more_cursor: "4" },
  });

  const cursor = first.result.result.more_cursor;
  const second = await read(env, "second", { tab_id: tabId, max_chars: 4, cursor });
  assert.deepEqual(second.result, {
    tab_id: tabId,
    page: { ...page, text: "efgh" },
    result: { more_cursor: "8" },
  });

  const last = await read(env, "last", {
    tab_id: tabId,
    max_chars: 4,
    cursor: second.result.result.more_cursor,
  });
  assert.deepEqual(last.result, { tab_id: tabId, page: { ...page, text: "ij" }, result: {} });

  for (const response of [first, second, last]) {
    assert.equal(response.ok, true);
    validateResult("page_text", response.result);
  }
  assert.deepEqual(first.cdp, [...FIRST_ATTACH, TREE]);
  assert.deepEqual(second.cdp, [TREE]);
  assert.deepEqual(last.cdp, [TREE]);
  assert.deepEqual(chrome.debugger.loggedTabs("sendCommand"), Array(5).fill(tabId));
});

// --- Acceptance criteria

test("the fixture has the getFullAXTree shape, with nodes out of document order and the three fields", () => {
  const { nodes } = FIXTURE;
  const byId = new Map<string, any>(nodes.map((node: any) => [node.nodeId, node]));

  for (const node of nodes) {
    assert.equal(typeof node.role.value, "string", node.nodeId);
    assert.ok(Array.isArray(node.childIds), node.nodeId);
    for (const childId of node.childIds) {
      assert.equal(byId.get(childId)?.parentId, node.nodeId, `child ${childId}`);
    }
  }
  assert.deepEqual(nodes.filter((node: any) => node.parentId === undefined).map((node: any) => node.nodeId), ["1"]);
  assert.equal(nodes[0].frameId, FRAME);

  const fields = nodes.filter((node: any) => node.role.value === "textbox");
  assert.deepEqual(fields.map((node: any) => node.name.value), ["Text", "Notes", "Password"]);
  const bullets = nodes.filter((node: any) => /•/.test(`${node.name?.value} ${node.value?.value}`));
  assert.deepEqual(bullets.map((node: any) => node.nodeId), ["17", "19"]);

  const inTable = nodes.map((node: any) => node.nodeId);
  const inDocument = walkIds(nodes);
  assert.deepEqual([...inDocument].sort(), [...inTable].sort());
  assert.notDeepEqual(inDocument, inTable);
});

test("no field value and no bullet run reaches the result", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, FIXTURE);

  const response = await read(env, "read", { tab_id: tabId });

  const whole = JSON.stringify(response);
  assert.doesNotMatch(whole, /LBA-DROP/);
  assert.doesNotMatch(whole, /[•●]/);
});

test("text comes in document order, and a flat scan of nodes gives another order", async (t) => {
  const { env, tabId } = await bootText(t);

  const got = await textOf(env, tabId, FIXTURE);

  assert.equal(got, FIXTURE_TEXT);
  const flat = FIXTURE.nodes
    .filter((node: any) => node.role.value === "StaticText" && node.name.value.startsWith("LBA-KEEP"))
    .map((node: any) => node.name.value)
    .join("\n");
  assert.notEqual(got, flat);
});

test("a 30,000-character tree gives 20,000 characters and a more_cursor, and a second call gives the rest with no overlap", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  const whole = digits(30_000);
  setTree(chrome, textTree([whole]));

  const first = await read(env, "first", { tab_id: tabId });
  const { more_cursor: cursor } = first.result.result;
  assert.equal(cursor, String(DEFAULT_MAX));
  const second = await read(env, "second", { tab_id: tabId, cursor });

  assert.equal(first.result.page.text, whole.slice(0, DEFAULT_MAX));
  assert.equal(second.result.page.text, whole.slice(DEFAULT_MAX));
  assert.deepEqual(second.result.result, {});
});

for (const [label, tree] of [
  ["root only", textTree([])],
  ["no nodes", { nodes: [] }],
  ["no nodes key", {}],
] as const) {
  test(`an empty page gives text "" and no error: ${label}`, async (t) => {
    const { env, chrome, tabId } = await bootText(t);
    setTree(chrome, tree);

    const response = await read(env, "read", { tab_id: tabId });

    assert.equal(response.ok, true);
    assert.equal(response.result.page.text, "");
    assert.equal("skipped_editable" in response.result.page, false);
    assert.deepEqual(response.result.result, {});
  });
}

test("a tab_id outside the set gives unknown_tab and no attach", async (t) => {
  const { env, chrome } = await bootText(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const otherTab = await openBlank(env, "other", OTHER_CLIENT);

  for (const tabId of [NEVER_TAB, otherTab]) {
    const id = `read-${tabId}`;
    const response = await read(env, id, { tab_id: tabId });

    assert.deepEqual(response.error, unknownTabError(tabId));
    assert.equal("cdp" in response, false);
  }
  assert.deepEqual(chrome.debugger.logged("attach"), []);
  assert.deepEqual(chrome.debugger.logged("sendCommand"), []);
});

// The first call on a tab also sends the commands of the attach (spec 17.3, CDP).
test("the only CDP command is Accessibility.getFullAXTree, after the first commands of the attach", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, FIXTURE);

  const response = await read(env, "read", { tab_id: tabId, max_chars: 5 });
  const again = await read(env, "again", { tab_id: tabId, max_chars: 5 });

  assert.deepEqual(commands(chrome), [...FIRST_ATTACH, TREE, TREE]);
  assert.deepEqual(chrome.debugger.logged("sendCommand").at(-1), {
    op: "sendCommand",
    tabId,
    method: TREE,
    params: undefined,
  });
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, TREE]);
  assert.deepEqual(again.cdp, [TREE]);
  assert.equal(chrome.debugger.logged("attach").length, 1);
});

// --- Text rules

test("only StaticText gives text: root, heading, link and image names do not repeat", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = underRoot(
    { role: "heading", name: "LBA-HEADING", kids: [text("LBA-HEADING")] },
    { role: "link", name: "LBA-LINK", kids: [text("LBA-LINK")] },
    { role: "image", name: "LBA-DROP-ALT" },
  );

  assert.equal(await textOf(env, tabId, tree), "LBA-HEADING\nLBA-LINK");
});

test("an InlineTextBox does not repeat its StaticText", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = underRoot({
    role: "paragraph",
    kids: [{ role: "StaticText", name: "LBA-LINE", kids: [{ role: "InlineTextBox", name: "LBA-LINE" }] }],
  });

  assert.equal(await textOf(env, tabId, tree), "LBA-LINE");
});

test("an ignored wrapper keeps the text below it", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = underRoot({
    role: "none",
    ignored: true,
    kids: [{ role: "none", ignored: true, kids: [{ role: "paragraph", kids: [text("LBA-KEPT")] }] }],
  });

  assert.equal(await textOf(env, tabId, tree), "LBA-KEPT");
});

// Synthetic: Chrome sends an ignored node with role `none` and no name.
test("an ignored text node gives nothing", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = underRoot(text("LBA-KEPT"), { ...text("LBA-DROP-IGNORED"), ignored: true });

  assert.equal(await textOf(env, tabId, tree), "LBA-KEPT");
});

// The `ignored: true` row is synthetic: Chrome sends an ignored field with role `none`.
for (const [role, ignored] of [
  ["textbox", false],
  ["searchbox", false],
  ["combobox", false],
  ["spinbutton", false],
  ["textbox", true],
] as const) {
  test(`each field role drops its whole subtree: ${role}, ignored ${ignored}`, async (t) => {
    const { env, chrome, tabId } = await bootText(t);
    const field: Shape = {
      role,
      ignored,
      name: "LBA-DROP-NAME",
      value: "LBA-DROP-VALUE",
      kids: [
        { role: "generic", kids: [text("LBA-DROP-NESTED")] },
        { role: "none", ignored: true, kids: [{ role: "generic", kids: [text("LBA-DROP-WRAPPED")] }] },
      ],
    };
    setTree(chrome, underRoot(text("LBA-BEFORE"), field, text("LBA-AFTER")));

    const response = await read(env, "read", { tab_id: tabId });

    assert.equal(response.result.page.text, "LBA-BEFORE\nLBA-AFTER");
    assert.doesNotMatch(JSON.stringify(response), /LBA-DROP/);
  });
}

test("the top-level value of a node never reaches the text", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(
    chrome,
    underRoot(
      { role: "slider", name: "Volume", value: "LBA-DROP-SLIDER" },
      { role: "StaticText", value: "LBA-DROP-NO-NAME" },
      { role: "StaticText", name: "LBA-KEPT", value: "LBA-DROP-TEXT" },
    ),
  );

  const response = await read(env, "read", { tab_id: tabId });

  assert.equal(response.result.page.text, "LBA-KEPT");
  assert.doesNotMatch(JSON.stringify(response), /LBA-DROP/);
});

// --- Contenteditable

test("the captured tree has the tokens of each editable holder", () => {
  const facts = (tree: { nodes: any[] }, value: string) => {
    const node = tree.nodes.find((candidate) => candidate.value?.value === value);
    const entry = node.properties.find((property: any) => property.name === "editable");
    return [node.role.value, entry.value];
  };
  const { fields, fields_added: added, hidden } = CAPTURED();

  assert.deepEqual(facts(fields, "LBA-DROP-CE-PLAIN"), ["generic", { type: "token", value: "richtext" }]);
  assert.deepEqual(facts(fields, "LBA-DROP-CE-ROLE"), ["textbox", { type: "token", value: "richtext" }]);
  assert.deepEqual(facts(hidden, "LBA-DROP-CONTENTEDITABLE"), ["generic", { type: "token", value: "richtext" }]);
  assert.deepEqual(facts(added, "LBA-DROP-CE-PLAINONLY"), ["generic", { type: "token", value: "plaintext" }]);
});

// `contenteditable="false"` gives no entry, so only the skip of the subtree holds the island.
test("a captured island in an editable has no editable entry, and it does not leak", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = CAPTURED().fields_added;
  const island = tree.nodes.find((node: any) => node.name?.value === "LBA-DROP-CE-ISLAND" && node.role.value === "StaticText");
  assert.deepEqual(island.properties, []);

  assert.doesNotMatch(await textOf(env, tabId, tree), /LBA-DROP-CE-ISLAND/);
});

for (const [page, want] of [
  ["fields", "LBA-KEEP-FIELDS"],
  ["fields_added", "LBA-KEEP-FIELDS\nLBA-KEEP-BESIDE-BEFORE\nLBA-KEEP-BESIDE-AFTER\nLBA-KEEP-CE-FALSE"],
  ["hidden", "LBA-KEEP-VISIBLE\nLBA-KEEP-OFFSCREEN-LEFT\nLBA-KEEP-OFFSCREEN-TOP\n/\n/"],
  ["design_mode", ""],
] as const) {
  test(`the captured tree gives only its read-only text: ${page}`, async (t) => {
    const { env, chrome, tabId } = await bootText(t);
    setTree(chrome, CAPTURED()[page]);

    const response = await read(env, "read", { tab_id: tabId });

    assert.equal(response.result.page.text, want);
    assert.doesNotMatch(JSON.stringify(response), /LBA-DROP/);
    assert.deepEqual(response.cdp, [...FIRST_ATTACH, TREE]);
  });
}

test("the captured tree holds only the markers and controls of the test pages", () => {
  const allowed = /^(LBA[- ].*|\/|\d+|2187-03-29|Day|Month|Year|Show date picker|•+)$/s;
  for (const [page, tree] of Object.entries<{ nodes: any[] }>(CAPTURED())) {
    for (const node of tree.nodes) {
      for (const field of [node.name?.value, node.value?.value]) {
        if (field !== undefined && field !== "") assert.match(String(field), allowed, `${page} ${node.nodeId}`);
      }
    }
  }
});

for (const [label, role] of [
  ["no role", "generic"],
  ["a role", "textbox"],
] as const) {
  test(`a contenteditable with ${label} drops its text and keeps the text beside it`, async (t) => {
    const { env, chrome, tabId } = await bootText(t);
    const field: Shape = { role, properties: [editable("richtext")], kids: [text("LBA-DROP-CE")] };
    setTree(chrome, underRoot(text("LBA-BEFORE"), field, text("LBA-AFTER")));

    const response = await read(env, "read", { tab_id: tabId });

    assert.equal(response.result.page.text, "LBA-BEFORE\nLBA-AFTER");
    assert.doesNotMatch(JSON.stringify(response), /LBA-DROP/);
  });
}

test("an editable inside a read-only page keeps the text beside it in order", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = underRoot({
    role: "article",
    kids: [
      { role: "paragraph", kids: [text("LBA-FIRST")] },
      holder([editable("richtext")], { role: "paragraph", kids: [text("LBA-DROP-CE")] }),
      { role: "paragraph", kids: [text("LBA-SECOND")] },
      holder([editable("plaintext")], text("LBA-DROP-CE-TWO")),
      text("LBA-LAST"),
    ],
  });

  assert.equal(await textOf(env, tabId, tree), "LBA-FIRST\nLBA-SECOND\nLBA-LAST");
});

for (const [label, inner] of [
  ["a list", { role: "list", kids: [{ role: "listitem", kids: [text("LBA-DROP-CE")] }] }],
  ["a non-editable island", holder([editable(false)], text("LBA-DROP-CE"))],
] as [string, Shape][]) {
  test(`an editable drops its whole subtree: ${label}`, async (t) => {
    const { env, tabId } = await bootText(t);
    const tree = underRoot(holder([editable("richtext")], inner), text("LBA-KEPT"));

    assert.equal(await textOf(env, tabId, tree), "LBA-KEPT");
  });
}

for (const [label, entry] of [
  ...["plaintext", "richtext", "plaintextonly", "surprise-token"].map(
    (value) => [JSON.stringify(value), editable(value)] as const,
  ),
  ["no value key", { name: "editable" }],
] as const) {
  test(`an editable value drops the text: ${label}`, async (t) => {
    const { env, tabId } = await bootText(t);
    const tree = underRoot(holder([entry], text("LBA-DROP-CE")), text("LBA-KEPT"));

    assert.equal(await textOf(env, tabId, tree), "LBA-KEPT");
  });
}

for (const value of [false, "false"]) {
  test(`an editable value keeps the text: ${JSON.stringify(value)}`, async (t) => {
    const { env, tabId } = await bootText(t);

    assert.equal(await textOf(env, tabId, underRoot(holder([editable(value)], text("LBA-KEPT")))), "LBA-KEPT");
  });
}

// An absent list is the normal read-only node. A list of another type shows nothing,
// so it drops.
for (const [label, properties, want] of [
  ["absent", undefined, "LBA-CE\nLBA-KEPT"],
  ["empty", [], "LBA-CE\nLBA-KEPT"],
  ["only malformed entries", [null, 7, "editable", {}, { name: 7 }, { name: "focusable", value: { value: true } }], "LBA-CE\nLBA-KEPT"],
  ["null", null, "LBA-KEPT"],
  ["a string", "editable", "LBA-KEPT"],
  ["a malformed entry before a real one", [null, 7, { name: 7 }, editable("plaintext")], "LBA-KEPT"],
  ["a false entry before a plaintext entry", [editable(false), editable("plaintext")], "LBA-KEPT"],
] as const) {
  test(`properties, no throw: ${label}`, async (t) => {
    const { env, tabId } = await bootText(t);

    assert.equal(await textOf(env, tabId, underRoot(holder(properties, text("LBA-CE")), text("LBA-KEPT"))), want);
  });
}

// Synthetic: in the capture a StaticText carries `editable` below an editable holder, and
// no holder is ignored.
test("an editable StaticText under an ignored holder gives nothing", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = underRoot(
    { role: "none", ignored: true, kids: [{ ...text("LBA-DROP-CE"), properties: [editable("plaintext")] }] },
    text("LBA-KEPT"),
  );

  assert.equal(await textOf(env, tabId, tree), "LBA-KEPT");
});

test("an editable root gives text \"\", the known loss of a page editable as a whole", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, treeOf({ role: "RootWebArea", properties: [editable("richtext")], kids: [text("LBA-DROP-CE")] }));

  const { result } = await read(env, "read", { tab_id: tabId });

  assert.equal(result.page.text, "");
  assert.deepEqual(result.result, {});
});

// --- skipped_editable

// One read of `tree`, checked against the schema, which allows no other key in `page`.
async function signalOf(env: Env, tabId: number, tree: unknown, args: object = {}, id = "read") {
  setTree(env.chrome, tree);
  const { result } = await read(env, id, { tab_id: tabId, ...args });
  validateResult("page_text", result);
  return result.page;
}

// A captured page with the named holders taken out of their parents, so what is left is
// real nodes of a page with no editor.
function withoutHolders(tree: { nodes: any[] }, ...values: string[]) {
  for (const value of values) {
    const target = tree.nodes.find((node) => node.value?.value === value);
    assert.ok(target, `no holder of ${value}`);
    const parent = tree.nodes.find((node) => node.nodeId === target.parentId);
    parent.childIds = parent.childIds.filter((id: string) => id !== target.nodeId);
  }
  return tree;
}

for (const page of ["hidden", "fields", "fields_added", "design_mode"]) {
  test(`a captured page with an editable gives the signal and no field text: ${page}`, async (t) => {
    const { env, tabId } = await bootText(t);

    const got = await signalOf(env, tabId, CAPTURED()[page]);

    assert.equal(got.skipped_editable, true);
    assert.doesNotMatch(JSON.stringify(got), /LBA-DROP|8675309|2187/);
  });
}

test("the captured form fields of the two test pages give no signal when the editors are gone", async (t) => {
  const { env, tabId } = await bootText(t);
  const { hidden, fields } = CAPTURED();

  const form = await signalOf(env, tabId, withoutHolders(hidden, "LBA-DROP-CONTENTEDITABLE"), {}, "form");
  const others = await signalOf(env, tabId, withoutHolders(fields, "LBA-DROP-CE-PLAIN", "LBA-DROP-CE-ROLE"), {}, "others");

  for (const got of [form, others]) {
    assert.equal("skipped_editable" in got, false);
    assert.doesNotMatch(got.text, /LBA-DROP|8675309|2187/);
  }
  assert.match(form.text, /LBA-KEEP-VISIBLE/);
  assert.match(others.text, /LBA-KEEP-FIELDS/);
});

test("a page with no editable node has no skipped_editable key", async (t) => {
  const { env, tabId } = await bootText(t);

  const got = await signalOf(env, tabId, textTree(["LBA-KEPT"]));

  assert.equal(got.text, "LBA-KEPT");
  assert.equal("skipped_editable" in got, false);
});

for (const [label, properties] of [
  ["no properties", undefined],
  ["the plaintext of a native control", [editable("plaintext")]],
  ["a false entry", [editable(false)]],
  ["a new token, so it cannot mark every form", [editable("LBA-NEW-TOKEN")]],
  ["a list of another type", "editable"],
] as const) {
  test(`a form field gives no signal: ${label}`, async (t) => {
    const { env, tabId } = await bootText(t);

    const got = await signalOf(env, tabId, underRoot({ role: "textbox", properties, kids: [text("LBA-DROP-CE")] }, text("LBA-KEPT")));

    assert.equal(got.text, "LBA-KEPT");
    assert.equal("skipped_editable" in got, false);
  });
}

for (const role of ["textbox", "searchbox", "combobox", "spinbutton"]) {
  test(`richtext on a field role gives the signal, as on a contenteditable with a role: ${role}`, async (t) => {
    const { env, tabId } = await bootText(t);

    const got = await signalOf(env, tabId, underRoot({ role, properties: [editable("richtext")], kids: [text("LBA-DROP-CE")] }, text("LBA-KEPT")));

    assert.equal(got.text, "LBA-KEPT");
    assert.equal(got.skipped_editable, true);
  });
}

for (const [label, properties] of [
  ["richtext", [editable("richtext")]],
  ["plaintext, as on contenteditable=plaintext-only", [editable("plaintext")]],
  ["a list of another type", "editable"],
] as const) {
  test(`a skip on another role gives the signal: ${label}`, async (t) => {
    const { env, tabId } = await bootText(t);

    const got = await signalOf(env, tabId, underRoot(holder(properties, text("LBA-DROP-CE")), text("LBA-KEPT")));

    assert.equal(got.text, "LBA-KEPT");
    assert.equal(got.skipped_editable, true);
  });
}

test("an editable entry of false keeps the text and gives no signal", async (t) => {
  const { env, tabId } = await bootText(t);

  const got = await signalOf(env, tabId, underRoot(holder([editable(false)], text("LBA-KEPT"))));

  assert.equal(got.text, "LBA-KEPT");
  assert.equal("skipped_editable" in got, false);
});

// The role skip ends the walk first, so an editor below a field does not reach the check.
// The result has no field text either way.
test("an editor inside a role-skipped node gives no signal, and no text", async (t) => {
  const { env, tabId } = await bootText(t);
  const editor = holder([editable("richtext")], text("LBA-DROP-CE"));

  const got = await signalOf(env, tabId, underRoot({ role: "textbox", kids: [editor] }, text("LBA-KEPT")));

  assert.equal(got.text, "LBA-KEPT");
  assert.equal("skipped_editable" in got, false);
});

test("the order of an editor and a form field does not change the signal", async (t) => {
  const { env, tabId } = await bootText(t);
  const editor = holder([editable("richtext")], text("LBA-DROP-CE"));
  const field: Shape = { role: "textbox", properties: [editable("plaintext")], kids: [text("LBA-DROP-FIELD")] };

  const fieldLast = await signalOf(env, tabId, underRoot(editor, field), {}, "field-last");
  const fieldFirst = await signalOf(env, tabId, underRoot(field, editor), {}, "field-first");

  assert.equal(fieldLast.skipped_editable, true);
  assert.equal(fieldFirst.skipped_editable, true);
});

test("the signal is for the whole tree: each page of a cursor walk has it, wherever the skip sits", async (t) => {
  const { env, tabId } = await bootText(t);
  const editor = holder([editable("richtext")], text("LBA-DROP-CE"));

  for (const [label, tree] of [
    ["first", underRoot(editor, text("abcdefgh"))],
    ["last", underRoot(text("abcdefgh"), editor)],
  ] as const) {
    setTree(env.chrome, tree);
    const { result: first } = await read(env, `${label}-1`, { tab_id: tabId, max_chars: 4 });
    assert.equal(first.page.text, "abcd");
    assert.equal(first.page.skipped_editable, true);
    assert.equal(first.result.more_cursor, "4");

    const second = await signalOf(env, tabId, tree, { max_chars: 4, cursor: first.result.more_cursor }, `${label}-2`);
    assert.equal(second.text, "efgh");
    assert.equal(second.skipped_editable, true);

    const past = await signalOf(env, tabId, tree, { cursor: "99" }, `${label}-past`);
    assert.equal(past.text, "");
    assert.equal(past.skipped_editable, true);
  }
});

test("the signal follows the tree of each call, and the worker keeps no state", async (t) => {
  const { env, tabId } = await bootText(t);
  const editor = holder([editable("richtext")], text("LBA-DROP-CE"));

  const before = await signalOf(env, tabId, underRoot(editor, text("abcdefgh")), { max_chars: 4 }, "before");
  const after = await signalOf(env, tabId, textTree(["abcdefgh"]), { max_chars: 4, cursor: "4" }, "after");

  assert.equal(before.skipped_editable, true);
  assert.equal(after.text, "efgh");
  assert.equal("skipped_editable" in after, false);
});

test("the cursor counts no dropped text", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, underRoot(text("abcd"), holder([editable("plaintext")], text("LBA-DROP-CE")), text("efgh")));

  assert.deepEqual(await walk(env, tabId, 4), ["abcd", "\nefg", "h"]);
});

test("a name keeps its own spaces and line breaks", async (t) => {
  const { env, tabId } = await bootText(t);

  assert.equal(await textOf(env, tabId, textTree(["  a  b\n", "c"])), "  a  b\n\nc");
});

test("empty, whitespace-only, absent and non-string names are dropped before the join", async (t) => {
  const { env, tabId } = await bootText(t);
  const tree = textTree(["a", "", "   ", "\n\t", undefined, 7, null, { x: 1 }, "b"]);

  assert.equal(await textOf(env, tabId, tree), "a\nb");
});

test("the root is the node with no parentId, wherever it sits in nodes", async (t) => {
  const { env, tabId } = await bootText(t);
  const { nodes } = textTree(["a", "b"]);

  assert.equal(await textOf(env, tabId, { nodes: nodes.toReversed() }), "a\nb");
});

test("a childIds entry missing from nodes is skipped", async (t) => {
  const { env, tabId } = await bootText(t);
  const { nodes } = textTree(["a", "b", "c"]);
  const kept = nodes.filter((node) => node.name?.value !== "b");
  assert.equal(kept.length, nodes.length - 1);

  assert.equal(await textOf(env, tabId, { nodes: kept }), "a\nc");
});

test("a node that repeats in nodes gives its text once", async (t) => {
  const { env, tabId } = await bootText(t);
  const { nodes } = textTree(["a", "b"]);

  assert.equal(await textOf(env, tabId, { nodes: [...nodes, nodes[1]] }), "a\nb");
});

test("a node that the root cannot reach gives no text", async (t) => {
  const { env, tabId } = await bootText(t);
  const { nodes } = textTree(["a"]);
  const orphan = axNode(text("LBA-DROP-ORPHAN"), "98", "99");

  assert.equal(await textOf(env, tabId, { nodes: [...nodes, orphan] }), "a");
});

test("a tree 100,000 levels deep returns its text", async (t) => {
  const { env, tabId } = await bootText(t);
  let deep = text("LBA-DEEP");
  for (let level = 0; level < 100_000; level++) deep = { role: "generic", kids: [deep] };

  assert.equal(await textOf(env, tabId, underRoot(deep, text("LBA-SHALLOW"))), "LBA-DEEP\nLBA-SHALLOW");
});

// --- Boundaries

test("a tree of exactly max_chars gives all the text and no more_cursor", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["abcd"]));

  const { result } = await read(env, "read", { tab_id: tabId, max_chars: 4 });

  assert.equal(result.page.text, "abcd");
  assert.deepEqual(result.result, {});
});

test("a tree of max_chars + 1 gives max_chars and a more_cursor, and the next call gives the last character", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["abcde"]));

  assert.deepEqual(await walk(env, tabId, 4), ["abcd", "e"]);
});

test("a tree of exactly 20,000 with no max_chars gives no more_cursor", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  const whole = digits(DEFAULT_MAX);
  setTree(chrome, textTree([whole]));

  const { result } = await read(env, "read", { tab_id: tabId });

  assert.equal(result.page.text, whole);
  assert.deepEqual(result.result, {});
});

test("max_chars: 1 walks the whole tree one code point at a time, and a newline counts as one", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["ab", "c"]));

  assert.deepEqual(await walk(env, tabId, 1), ["a", "b", "\n", "c"]);
});

test("max_chars: 100000 is honoured above the default", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  const whole = digits(CAP + 1);
  setTree(chrome, textTree([whole]));

  const { result } = await read(env, "read", { tab_id: tabId, max_chars: CAP });

  assert.equal(result.page.text, whole.slice(0, CAP));
  assert.deepEqual(result.result, { more_cursor: String(CAP) });
});

test("a cut at a surrogate pair keeps the pair whole", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["a😀b"]));

  assert.deepEqual(await walk(env, tabId, 2), ["a😀", "b"]);

  const one = await read(env, "one", { tab_id: tabId, max_chars: 1 });
  assert.equal(one.result.page.text, "a");
  const { more_cursor: cursor } = one.result.result;
  const pair = await read(env, "pair", { tab_id: tabId, max_chars: 1, cursor });
  assert.equal(pair.result.page.text, "😀");
  assert.deepEqual(pair.result.result, { more_cursor: "2" });
});

test("a cursor walk over 1, 2, 3 and 4-byte characters returns each code point once", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  const whole = "aé漢😀".repeat(3);
  setTree(chrome, textTree([whole]));

  assert.deepEqual(await walk(env, tabId, 1), Array.from(whole));
});

test("a client can change max_chars between pages", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["abcdefghij"]));

  const first = await read(env, "first", { tab_id: tabId, max_chars: 3 });
  assert.equal(first.result.page.text, "abc");
  const second = await read(env, "second", {
    tab_id: tabId,
    max_chars: 5,
    cursor: first.result.result.more_cursor,
  });
  assert.equal(second.result.page.text, "defgh");
  const last = await read(env, "last", { tab_id: tabId, cursor: second.result.result.more_cursor });

  assert.equal(last.result.page.text, "ij");
  assert.deepEqual(last.result.result, {});
});

// --- Cursor

test("a cursor past the end gives text \"\" and no more_cursor", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["abcdefghij"]));
  const first = await read(env, "first", { tab_id: tabId, max_chars: 8 });
  const { more_cursor: cursor } = first.result.result;

  setTree(chrome, textTree(["abcd"]));
  const past = await read(env, "past", { tab_id: tabId, cursor });

  assert.equal(past.ok, true);
  assert.equal(past.result.page.text, "");
  assert.deepEqual(past.result.result, {});
});

test("each call reads the tree again", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["abcdefgh"]));
  const first = await read(env, "first", { tab_id: tabId, max_chars: 2 });
  assert.equal(first.result.page.text, "ab");

  setTree(chrome, textTree(["ABCDEFGH"]));
  const { more_cursor: cursor } = first.result.result;
  const second = await read(env, "second", { tab_id: tabId, max_chars: 2, cursor });

  assert.equal(second.result.page.text, "CD");
  assert.deepEqual(commands(chrome), [...FIRST_ATTACH, TREE, TREE]);
});

// A worker start clears the tab sets (spec 17.1, Keep-alive and link loss), so the
// old tab id ends as unknown_tab. The cursor holds no worker state, so it still
// reads on a tab opened after the start.
test("after a worker restart the old tab gives unknown_tab, and the cursor still reads on a new tab", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, textTree(["abcdefgh"]));
  const first = await read(env, "first", { tab_id: tabId, max_chars: 3 });
  const { more_cursor: cursor } = first.result.result;

  await restart(env);
  await sayHello(env, NAME);

  const gone = await read(env, "gone", { tab_id: tabId, max_chars: 3, cursor });
  assert.deepEqual(gone.error, unknownTabError(tabId));

  const newTab = await openLoaded(env, "open-new");
  const next = await read(env, "next", { tab_id: newTab, max_chars: 3, cursor });
  assert.equal(next.result.page.text, "def");
  assert.deepEqual(next.result.result, { more_cursor: "6" });
});

for (const cursor of ["abc", "0", "-1", "1.5", "1e3", " 5", "007", "99999999999999999999", ""]) {
  test(`a malformed cursor gives bad_args, repeats no value, and sends nothing: ${JSON.stringify(cursor)}`, async (t) => {
    const { env, chrome, tabId } = await bootText(t);
    setTree(chrome, textTree(["abcd"]));

    const response = await read(env, "read", { tab_id: tabId, cursor });

    assert.deepEqual(response.error, BAD_CURSOR);
    assert.equal("cdp" in response, false);
    assert.deepEqual(chrome.debugger.logged("attach"), []);
    assert.deepEqual(chrome.debugger.logged("sendCommand"), []);
  });
}

// --- Result and errors

test("the result is exactly tab_id, page with text, and result, and passes the schema", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  setTree(chrome, FIXTURE);

  const { result } = await read(env, "read", { tab_id: tabId });

  assert.deepEqual(result, {
    tab_id: tabId,
    page: { untrusted: true, url: PAGE_URL, title: TITLE, text: FIXTURE_TEXT },
    result: {},
  });
  validateResult("page_text", result);
});

test("a tree for text.html gives the schema fixture", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  const fixture = readFixture("results/page_text.json");
  const marker = fixture.page.text;
  setTree(
    chrome,
    treeOf({
      role: "RootWebArea",
      name: fixture.page.title,
      kids: [
        {
          role: "paragraph",
          kids: [{ role: "StaticText", name: marker, kids: [{ role: "InlineTextBox", name: marker }] }],
        },
      ],
    }),
  );

  const { result } = await read(env, "read", { tab_id: tabId });

  assert.deepEqual(result, { ...fixture, tab_id: tabId });
});

test("Chrome refusing the read gives cdp_error, the fixed text, and the cdp list", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  chrome.debugger.failMethod(TREE, "hunter2");

  const response = await read(env, "read", { tab_id: tabId });

  assert.deepEqual(response.error, refused(TREE));
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, TREE]);
  assert.doesNotMatch(JSON.stringify(response), /hunter2/);
});

test("an attach refusal gives not_attachable", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  chrome.debugger.failNext("attach", "Cannot attach to this target.");

  const response = await read(env, "read", { tab_id: tabId });

  assert.equal(response.error.code, "not_attachable");
  assert.equal("cdp" in response, false);
  assert.deepEqual(commands(chrome), []);
});

test("a detach during the read gives debugger_detached", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  chrome.debugger.holdMethods.add(TREE);

  env.port.deliver(request("read", "page_text", { tab_id: tabId }));
  await flush();
  assert.equal(answered(env, "read"), false);

  chrome.debugger.lose(tabId, "canceled_by_user");
  await flush();

  const response = responseTo(env.port, "read");
  assert.deepEqual(response.error, detachedError(tabId));
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, TREE]);
});

// The steps block (#253) and site (#252) of the checks each read the tab first, so the read
// after them, of the page header, fails.
function failHeaderRead(chrome: FakeChrome, text: string) {
  const real = chrome.tabs.get;
  let reads = 0;
  chrome.tabs.get = async (tabId) => {
    const tab = await real(tabId);
    if (++reads === 2) {
      chrome.tabs.get = real;
      chrome.tabs.failNext("get", text);
    }
    return tab;
  };
}

test("a failed tab read after the tree keeps the cdp list", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  const rows = [
    { id: "gone", text: `No tab with id: ${tabId}.`, error: unknownTabError(tabId) },
    { id: "failed", text: "hunter2", error: refused("the tab read") },
  ];

  const lists = [[...FIRST_ATTACH, TREE], [TREE]]; // The first call attaches.

  for (const [index, { id, text: failure, error }] of rows.entries()) {
    failHeaderRead(chrome, failure);

    const response = await read(env, id, { tab_id: tabId });

    assert.deepEqual(response.error, error, id);
    assert.deepEqual(response.cdp, lists[index], id);
  }
});

test("a tab closed during the read gives unknown_tab", async (t) => {
  const { env, chrome, tabId } = await bootText(t);
  chrome.debugger.holdMethods.add(TREE);
  env.port.deliver(request("read", "page_text", { tab_id: tabId }));
  await flush();
  assert.equal(answered(env, "read"), false);

  chrome.closeTab(tabId);
  chrome.debugger.closeTarget(tabId);
  await flush();

  const response = responseTo(env.port, "read");
  assert.deepEqual(response.error, unknownTabError(tabId));
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, TREE]);
});
