// The target reader (#255; spec 17.4, Protected actions, items 4 and 12; plan D29, D35, and the
// J6 record of #244). A worker owns TAB on a loopback page, read_page stores the AX tree, and
// fake_page.ts answers DOMSnapshot.captureSnapshot from the fake documents, so readTargets runs
// on the stored tree and on a snapshot reply as Chrome gives it. The session here sends straight
// to the fake debugger.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { mapFailure } from "../dist/cdp_errors.js";
import { byFrame, FRAME_URL, NO_FRAME_TEXT, node, PAGE_URL, prop, root, rootAt, SAME_URL, type SessionTree, setTrees, TREE, treeOf } from "./ax_trees.ts";
import { bootWorker, CLIENT, type Env, flush, request, responseTo } from "./fake_chrome.ts";
import { type FakeDoc, fakePage } from "./fake_page.ts";
import { own } from "./prompt_kit.ts";

const TAB = 12;
const SNAPSHOT = "DOMSnapshot.captureSnapshot";
const SECRET = "4111 1111 1111 1111";
const BASE = "http://127.0.0.1:8765/m22/";

async function bootTarget(t: TestContext, docs: Record<string, FakeDoc>, trees: Record<string, SessionTree>) {
  const env = await bootWorker(t);
  await own(env, CLIENT, TAB, PAGE_URL);
  setTrees(env.chrome, trees);
  fakePage(env.chrome, docs);
  env.port.deliver(request("read", "read_page", { tab_id: TAB, filter: "all" }));
  await flush();
  assert.equal(responseTo(env.port, "read").ok, true);
  return env;
}

// A session that sends to the fake debugger, as the CdpSession of cdp.ts does.
function sessionOf(env: Env) {
  return {
    send: (tabId: number, method: string, params?: object, sessionId?: string) =>
      env.chrome.debugger.sendCommand(sessionId === undefined ? { tabId } : { tabId, sessionId }, method, params),
    withFocus: (_tabId: number, fn: () => Promise<unknown>) => fn(),
  };
}

// The first target of a read with no options: the node itself.
async function read(env: Env, backendNodeId: number, sessionId?: string) {
  return (await env.mods.target.readTargets(sessionOf(env), TAB, sessionId === undefined ? { backendNodeId } : { sessionId, backendNodeId }))[0];
}

function snapshots(env: Env) {
  return env.chrome.debugger.logged("sendCommand").filter(({ method }: { method: string }) => method.startsWith("DOMSnapshot."));
}

function treeReads(env: Env) {
  return env.chrome.debugger.logged("sendCommand").filter(({ method }: { method: string }) => method === "Accessibility.getFullAXTree");
}

// A card form of m22/card.html (#243): "Pay" (20) and an icon button with no name (21), a field
// with two autocomplete tokens and a typed value, a reset button, an image input, a BUTTON with
// the type button, and outside the form a field and a button that name it with `form`.
function cardDoc(formAttrs: Record<string, string> = { id: "card", action: "pay/done" }): FakeDoc {
  return {
    width: 1000,
    height: 700,
    url: `${BASE}card.html`,
    nodes: [
      { backend: 2, name: "BODY", kids: [3, 30, 31] },
      { backend: 3, name: "FORM", attrs: formAttrs, kids: [4, 20, 21, 22, 23, 24] },
      { backend: 4, name: "INPUT", attrs: { autocomplete: " Section-A\tCC-Number " }, inputValue: SECRET },
      { backend: 20, name: "BUTTON", kids: [25] },
      { backend: 21, name: "BUTTON", attrs: { type: "Submit", formaction: "https://pay.example/x?y=1" } },
      { backend: 22, name: "BUTTON", attrs: { type: "reset" } },
      { backend: 23, name: "INPUT", attrs: { type: "IMAGE" } },
      { backend: 24, name: "BUTTON", attrs: { type: "button" } },
      { backend: 25, name: "SPAN" },
      { backend: 30, name: "INPUT", attrs: { form: "card", autocomplete: "cc-csc" } },
      { backend: 31, name: "BUTTON", attrs: { form: "card", type: "bogus" } },
    ],
  };
}

const cardTree = () => root(node("button", { name: "Pay", backend: 20 }), node("button", { backend: 21 }), node("button", { name: "Clear", backend: 24 }));

test("HOP one DOMSnapshot.captureSnapshot with computedStyles [] and no enable gives the form of a button: the absolute action, each autocomplete token in lower case, and the submit controls in page order", async (t) => {
  const env = await bootTarget(t, { top: cardDoc() }, { top: cardTree() });

  const info = await read(env, 20);

  assert.deepEqual(
    snapshots(env).map(({ method, params, sessionId }: any) => ({ method, params, sessionId })),
    [{ method: SNAPSHOT, params: { computedStyles: [] }, sessionId: undefined }],
  );
  assert.deepEqual(info, {
    node: { node: 20 },
    name: "Pay",
    role: "button",
    form: {
      action: `${BASE}pay/done`,
      autocomplete: ["section-a", "cc-number", "cc-csc"],
      submit: true,
      submits: [20, 21, 23, 31],
    },
    frameUrl: PAGE_URL,
  });
  assert.equal(JSON.stringify(info).includes("4111"), false, "the reader keeps no inputValue");
});

test("a submit button takes its formaction, a BUTTON with the type button and a reset button do not submit, and a button outside the form with `form` submits it", async (t) => {
  const env = await bootTarget(t, { top: cardDoc() }, { top: cardTree() });

  const icon = await read(env, 21);
  assert.equal(icon.name, "", "no name and no named parent in the form");
  assert.deepEqual(icon.form, { action: "https://pay.example/x?y=1", autocomplete: ["section-a", "cc-number", "cc-csc"], submit: true, submits: [20, 21, 23, 31] });
  for (const backend of [22, 24]) assert.equal((await read(env, backend)).form.submit, false, String(backend));
  assert.equal((await read(env, 24)).form.action, `${BASE}pay/done`, "a control that does not submit keeps the action of the form");
  assert.equal((await read(env, 23)).form.submit, true, "an INPUT of type image");
  const outside = await read(env, 31);
  assert.equal(outside.form.submit, true, "a BUTTON with no valid type is a submit button");
  assert.equal(outside.form.action, `${BASE}pay/done`);
  assert.equal((await read(env, 2)).form, undefined, "the body is in no form");
});

test("a form with no action, an empty action, and a `form` attribute that names no form give the document URL, the document URL, and no form", async (t) => {
  const docs = { top: cardDoc() };
  const env = await bootTarget(t, docs, { top: cardTree() });
  for (const attrs of [{ id: "card" }, { id: "card", action: "  " }]) {
    docs.top = cardDoc(attrs);
    assert.equal((await read(env, 20)).form.action, `${BASE}card.html`, JSON.stringify(attrs));
  }
  docs.top = cardDoc({ id: "other" });
  assert.equal((await read(env, 31)).form, undefined, "a `form` attribute that names no form gives no form");
  assert.deepEqual((await read(env, 20)).form.autocomplete, ["section-a", "cc-number"], "the fields that name another form are not in it");
});

test("a `form` attribute names the first element with that id, so an earlier element that is not a FORM gives no form", async (t) => {
  const docs = { top: cardDoc() };
  const env = await bootTarget(t, docs, { top: cardTree() });
  const doc = cardDoc();
  doc.nodes[0] = { ...doc.nodes[0], kids: [5, 3, 30, 31] };
  doc.nodes.push({ backend: 5, name: "DIV", attrs: { id: "card" } });
  docs.top = doc;
  assert.equal((await read(env, 31)).form, undefined, "the first element with the id is a DIV");
  assert.equal((await read(env, 20)).form.submit, true, "a control inside the FORM keeps its form");
});

test("D35 a point keeps its own name and gets its nearest named parent too, and a ref with a name gets no parent", async (t) => {
  const docs = { top: linkDoc() };
  const env = await bootTarget(t, docs, { top: root(node("link", { name: "Cart", backend: 10 }), node("img", { name: "cart icon", backend: 11 })) });

  const [point] = await env.mods.target.readTargets(sessionOf(env), TAB, { backendNodeId: 11, point: true });
  assert.deepEqual([point.name, point.parent], ["cart icon", { node: { node: 10 }, name: "Cart" }]);
  const ref = await read(env, 11);
  assert.equal(ref.name, "cart icon");
  assert.equal("parent" in ref, false);
});

// A link page: "Cart" (e1, A 10 with a span 11), an A with no href (12) around a span (13), and a
// span (16) in the shadow root (15) of a host (14) inside a FORM (17).
function linkDoc(base?: string): FakeDoc {
  return {
    width: 1000,
    height: 700,
    url: `${BASE}shop/list.html`,
    ...(base === undefined ? {} : { base }),
    nodes: [
      { backend: 2, name: "BODY", kids: [10, 12, 17] },
      { backend: 10, name: "A", attrs: { href: " ../cart?x=1#y " }, kids: [11] },
      { backend: 11, name: "SPAN" },
      { backend: 12, name: "A", kids: [13] },
      { backend: 13, name: "SPAN" },
      { backend: 17, name: "FORM", attrs: { action: "/signup" }, kids: [14] },
      { backend: 14, name: "LBA-BUTTON", shadow: 15 },
      { backend: 15, name: "#document-fragment", kids: [16] },
      { backend: 16, name: "BUTTON" },
    ],
  };
}

const linkTree = () =>
  root(node("link", { name: "Cart", backend: 10, props: [prop("url", "http://127.0.0.1:8765/stale")] }), node("button", { name: "Inner", backend: 16 }));

test("the href of the node or of its nearest A parent is made absolute with the base URL, and a node with a name passes it on to a span (D35)", async (t) => {
  const docs = { top: linkDoc() };
  const env = await bootTarget(t, docs, { top: linkTree() });

  const span = await read(env, 11);
  assert.deepEqual(span, { node: { node: 11 }, parent: { node: { node: 10 }, name: "Cart" }, name: "Cart", role: "link", href: `${BASE}cart?x=1#y`, frameUrl: PAGE_URL });
  assert.equal((await read(env, 10)).href, `${BASE}cart?x=1#y`, "the DOM href of the moment of the input wins over the row url");
  assert.equal((await read(env, 13)).href, undefined, "an A with no href is no link");

  docs.top = linkDoc("https://cdn.example/base/");
  assert.equal((await read(env, 11)).href, "https://cdn.example/cart?x=1#y");
});

test("a node that the snapshot does not hold has the url of its row and no form, and a node in a shadow root inside a form has no form", async (t) => {
  const env = await bootTarget(t, { top: linkDoc() }, { top: linkTree() });
  const inner = await read(env, 16);
  assert.equal(inner.form, undefined, "a form owns no node of a shadow tree");
  assert.equal(inner.name, "Inner");

  env.chrome.debugger.results.set(SNAPSHOT, { documents: [], strings: [] });
  assert.deepEqual(await read(env, 10), { node: { node: 10 }, name: "Cart", role: "link", href: "http://127.0.0.1:8765/stale", frameUrl: PAGE_URL });
  env.chrome.debugger.results.set(SNAPSHOT, undefined);
  assert.equal((await read(env, 10)).href, "http://127.0.0.1:8765/stale", "a reply with no documents");
});

test("a node with no name up to the document takes no name, because the name of the document is the page title", async (t) => {
  const env = await bootTarget(t, { top: linkDoc() }, { top: rootAt(PAGE_URL, node("button", { name: "Other", backend: 99 })) });

  const info = await read(env, 13);

  assert.equal(info.name, "");
  assert.equal("parent" in info, false);
});

// After a new loader id the stored tree holds no node of the page, so the name comes from one
// read of the tree of the page now (#256), and not from the older document.
test("a name of an older document does not count: after a new loader id the name comes from one Accessibility.getFullAXTree of the page now", async (t) => {
  const trees: Record<string, SessionTree> = { top: cardTree() };
  const env = await bootTarget(t, { top: cardDoc() }, trees);
  assert.equal((await read(env, 20)).name, "Pay");

  env.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "TOP", loaderId: "L2", url: PAGE_URL } });
  await flush();
  trees.top = root(node("button", { name: "Next", backend: 20 })); // The tree of the new document.
  const reads = treeReads(env).length;

  assert.equal((await read(env, 20)).name, "Next");
  assert.equal(treeReads(env).length, reads + 1);
});

test("a node in a frame session reads the snapshot of that session, keys by the frame id of the session, and has the URL of its frame", async (t) => {
  const docs: Record<string, FakeDoc> = {
    top: { width: 1000, height: 700, nodes: [{ backend: 2, name: "BODY" }] },
    s1: { width: 600, height: 400, url: FRAME_URL, nodes: [{ backend: 2, name: "BODY", kids: [5] }, { backend: 5, name: "BUTTON" }] },
  };
  const env = await bootTarget(t, docs, { top: root(), s1: rootAt(FRAME_URL, node("button", { name: "Sign up", backend: 5 })) });
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  env.port.deliver(request("read-2", "read_page", { tab_id: TAB, filter: "all" }));
  await flush();

  const info = await read(env, 5, "s1");

  assert.deepEqual(snapshots(env).map(({ sessionId }: any) => sessionId), ["s1"]);
  assert.deepEqual(info, { node: { frame: "S1", node: 5 }, name: "Sign up", role: "button", frameUrl: FRAME_URL });
});

// --- The keys (#256; spec 17.4, Protected actions, items 5, 9, and 15 (3); plan Q3). With `keys`
// a field counts as a submit control of its form, and the default button of the form (the first
// submit control in page order, 20 "Pay") is a second target, from the one snapshot.

function readWith(env: Env, backendNodeId: number, options: object, session: object = sessionOf(env)) {
  return env.mods.target.readTargets(session, TAB, { backendNodeId }, options);
}

// The card tree with the field (4) named "Card number".
function keyTree() {
  const tree = cardTree();
  tree.kids!.unshift(node("textbox", { name: "Card number", backend: 4 }));
  return tree;
}

const CARD_FORM = { action: `${BASE}pay/done`, autocomplete: ["section-a", "cc-number", "cc-csc"], submit: true, submits: [20, 21, 23, 31] };

test("with keys, a text field counts as a submit control of its form with the action of the form and no formaction, and the default button is a second target with its own name, formaction, and key, from one snapshot", async (t) => {
  const docs = { top: cardDoc() };
  const env = await bootTarget(t, docs, { top: keyTree() });
  const reads = treeReads(env).length;

  const targets = await readWith(env, 4, { keys: true });

  assert.equal(snapshots(env).length, 1);
  assert.equal(treeReads(env).length, reads, "both names are in the stored tree");
  assert.deepEqual(targets, [
    { node: { node: 4 }, name: "Card number", role: "textbox", form: CARD_FORM, frameUrl: PAGE_URL },
    { node: { node: 20 }, name: "Pay", role: "button", form: CARD_FORM, frameUrl: PAGE_URL },
  ]);
  assert.equal(JSON.stringify(targets).includes("4111"), false, "the reader keeps no inputValue");

  // A formaction on the field does not count, and the default button posts to its own.
  const doc = cardDoc();
  doc.nodes[2] = { ...doc.nodes[2], attrs: { ...doc.nodes[2].attrs, formaction: "https://field.example/x" } };
  doc.nodes[3] = { ...doc.nodes[3], attrs: { formaction: "pay/now" } };
  docs.top = doc;
  const [field, button] = await readWith(env, 4, { keys: true });
  assert.deepEqual([field.node, field.form.action, field.form.submit], [{ node: 4 }, `${BASE}pay/done`, true]);
  assert.deepEqual([button.node, button.name, button.form.action, button.form.submit], [{ node: 20 }, "Pay", `${BASE}pay/now`, true]);
  assert.equal(snapshots(env).length, 2, "one snapshot for each read");
});

test("with keys, a submit control is its only target, and a BUTTON with the type button, a node in no control, and a field read with no keys give no form submit", async (t) => {
  const doc = cardDoc();
  doc.nodes[1] = { ...doc.nodes[1], kids: [...doc.nodes[1].kids!, 26] };
  doc.nodes.push({ backend: 26, name: "DIV" });
  const env = await bootTarget(t, { top: doc }, { top: keyTree() });

  const submit = await readWith(env, 21, { keys: true });
  assert.deepEqual(submit.map(({ node }: any) => node), [{ node: 21 }], "the submit control alone");
  assert.equal(submit[0].form.action, "https://pay.example/x?y=1", "with its own formaction");
  for (const [backend, what] of [
    [24, "a BUTTON with the type button"],
    [22, "a reset button"],
    [26, "a DIV of the form, in no control"],
  ] as const) {
    const targets = await readWith(env, backend, { keys: true });
    assert.deepEqual([targets.length, targets[0].form.submit, targets[0].form.action], [1, false, `${BASE}pay/done`], what);
  }
  const body = await readWith(env, 2, { keys: true });
  assert.deepEqual([body.length, body[0].form], [1, undefined], "a node in no form");
  const field = await readWith(env, 4, {});
  assert.deepEqual([field.length, field[0].form.submit, field[0].form.action], [1, false, `${BASE}pay/done`], "a field read with no keys");
});

// --- The names of a late node (#256; spec 17.4, Protected actions, item 15 (9), and Recorded
// limits, item 7; plan Q2). A node that the stored tree does not hold and the snapshot does
// takes its names from one Accessibility.getFullAXTree of its document. A node of the stored
// tree reads its stored names and no tree.

// The page after the stored tree: a dialog DIV (40) around a BUTTON with no name (41), which
// the tree of the page now names "Confirm order".
function lateDialog(docs: Record<string, FakeDoc>, trees: Record<string, SessionTree>) {
  const doc = cardDoc();
  doc.nodes[0] = { ...doc.nodes[0], kids: [...doc.nodes[0].kids!, 40] };
  doc.nodes.push({ backend: 40, name: "DIV", kids: [41] }, { backend: 41, name: "BUTTON" });
  docs.top = doc;
  const tree = cardTree();
  tree.kids!.push(node("dialog", { name: "Confirm order", backend: 40, kids: [node("button", { backend: 41 })] }));
  trees.top = tree;
  return tree;
}

test("a node that is not in the stored tree takes its name and its named parent from one Accessibility.getFullAXTree of its document, and a node of the stored tree reads none", async (t) => {
  const docs = { top: cardDoc() };
  const trees: Record<string, SessionTree> = { top: cardTree() };
  const env = await bootTarget(t, docs, trees);
  const tree = lateDialog(docs, trees); // With no read_page: the stored tree has no node 40 or 41.
  const before = env.chrome.debugger.logged("sendCommand").length;

  const late = await read(env, 41);

  assert.deepEqual(late, { node: { node: 41 }, parent: { node: { node: 40 }, name: "Confirm order" }, name: "Confirm order", role: "dialog", frameUrl: PAGE_URL });
  assert.deepEqual(
    env.chrome.debugger.logged("sendCommand").slice(before).map(({ method, sessionId, params }: any) => ({ method, sessionId, params })),
    [
      { method: SNAPSHOT, sessionId: undefined, params: { computedStyles: [] } },
      { method: TREE, sessionId: undefined, params: undefined },
    ],
  );

  // The page renames Pay after the stored tree: the node keeps its stored name, with no read.
  tree.kids![0].name = "Next";
  const reads = treeReads(env).length;
  assert.equal((await read(env, 20)).name, "Pay");
  assert.equal(treeReads(env).length, reads);
});

// A snapshot reply of the top session with a frame of its process, as Chrome gives it: the
// document of the session first, then the document of the frame with its frameId, in one table
// of strings. The fake page gives one document, so the reply is written out here: the top
// document holds a BODY (2), and the frame SAME a BODY (60) with a DIV (61) around a BUTTON (62).
function sameProcessReply() {
  const strings = ["#document", PAGE_URL, "", "BODY", SAME_URL, "SAME", "DIV", "BUTTON"];
  // A chain of nodes after the document node: each one is the child of the one before it.
  const doc = (url: number, frameId: number, names: number[], backends: number[]) => ({
    documentURL: url,
    baseURL: url,
    frameId,
    nodes: {
      parentIndex: names.map((_, at) => at - 1),
      nodeType: names.map((_, at) => (at === 0 ? 9 : 1)),
      nodeName: names,
      backendNodeId: backends,
      attributes: names.map(() => []),
    },
  });
  return { documents: [doc(1, 2, [0, 3], [1, 2]), doc(4, 5, [0, 3, 6, 7], [1, 60, 61, 62])], strings };
}

// The Page.frameNavigated of the frame SAME, which puts it in the frame map.
async function sameFrame(env: Env) {
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "SAME", parentId: "TOP", loaderId: "LS", url: SAME_URL }, type: "Navigation" });
  await flush();
}

test("a late node in a later document of the snapshot reads its names with the frameId of that document in its session", async (t) => {
  const trees: Record<string, SessionTree> = { top: byFrame(cardTree(), { SAME: rootAt(SAME_URL, node("button", { name: "Place order", backend: 62 })) }) };
  const env = await bootTarget(t, { top: cardDoc() }, trees);
  await sameFrame(env);
  env.chrome.debugger.results.set(SNAPSHOT, sameProcessReply());
  const reads = treeReads(env).length;

  const info = await read(env, 62);

  assert.deepEqual(info, { node: { node: 62 }, name: "Place order", role: "button", frameUrl: SAME_URL });
  assert.deepEqual(treeReads(env).slice(reads).map(({ sessionId, params }: any) => ({ sessionId, params })), [{ sessionId: undefined, params: { frameId: "SAME" } }]);

  // In a frame session, the read goes to that session, with the frameId of its later document.
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  trees.s1 = byFrame(rootAt(FRAME_URL), { SAME: rootAt(SAME_URL, node("button", { name: "Pay now", backend: 62 })) });

  const inFrame = await read(env, 62, "s1");

  assert.deepEqual([inFrame.node, inFrame.name], [{ frame: "S1", node: 62 }, "Pay now"]);
  assert.deepEqual(treeReads(env).slice(reads + 1).map(({ sessionId, params }: any) => ({ sessionId, params })), [{ sessionId: "s1", params: { frameId: "SAME" } }]);
});

// A session that turns a refusal of the fake debugger into the ToolError of cdp.ts, as the
// CdpSession does (mapFailure of cdp_errors.ts).
function mappedSession(env: Env) {
  const { send, withFocus } = sessionOf(env);
  return {
    withFocus,
    send: async (tabId: number, method: string, params?: object, sessionId?: string) => {
      try {
        return await send(tabId, method, params, sessionId);
      } catch (thrown) {
        const failure = mapFailure(thrown, tabId, method);
        throw typeof failure === "string" ? thrown : new env.mods.dispatch.ToolError(failure);
      }
    },
  };
}

test("a refused read of a same-process frame gives no names and no failure, and with names the reader reads that source and sends no tree read", async (t) => {
  // The top session has no tree for the frame SAME, so Chrome refuses its frameId (#164 item 3).
  const env = await bootTarget(t, { top: cardDoc() }, { top: byFrame(cardTree()) });
  await sameFrame(env);
  env.chrome.debugger.results.set(SNAPSHOT, sameProcessReply());
  const session = mappedSession(env);
  const reads = treeReads(env).length;

  const [refused] = await readWith(env, 62, {}, session);

  assert.deepEqual(refused, { node: { node: 62 }, name: "", role: "", frameUrl: SAME_URL }, "the names of the stored tree, which has no node 62");
  assert.deepEqual(treeReads(env).slice(reads).map(({ params }: any) => params), [{ frameId: "SAME" }], "the read went out, and Chrome refused it");

  // A refused read of the document of the session itself fails the read, before any input.
  env.chrome.debugger.failMethod(TREE, NO_FRAME_TEXT);
  await assert.rejects(readWith(env, 2, {}, session), (thrown: any) => thrown instanceof env.mods.dispatch.ToolError && thrown.error.code === "cdp_error");

  // With names, the reader takes the names from that source, not from the stored tree, which
  // names 20 "Pay", and it sends no tree read.
  const names = env.mods.tree.namesIn([
    { sessionId: undefined, nodes: treeOf(root(node("button", { name: "Place order", backend: 62 }), node("button", { name: "Next", backend: 20 }))).nodes },
  ]);
  const before = treeReads(env).length;
  const [named] = await readWith(env, 62, { names }, session);
  const [renamed] = await readWith(env, 20, { names }, session);
  assert.deepEqual([named.name, named.role, renamed.name], ["Place order", "button", "Next"]);
  assert.equal(treeReads(env).length, before);
});
