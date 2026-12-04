// The CAPTCHA check (#257, #468; spec 17.4, Hand over and CAPTCHA, items 6 to 8; plan D62,
// A11, A28): the frame patterns and the signs of a challenge (captcha_match.ts), the check on
// the stored tree, the check after each new full tree read of read_page, find, and wait_for
// (#468), and the flag `captcha_done` of Done of a hand_over on a stored tree with a sign
// (#468). The names of the J9 cases are the live names of the J9 record of #244 (Chrome
// 158.0.8127.37, test/investigate/m22/records-m22.md). fixtures/ax_hcaptcha.json is NOT a
// live capture: it is a tree written by hand from the two frame titles of the hCaptcha vendor
// script (from general knowledge), because hCaptcha refuses loopback hosts and #244 read no
// hCaptcha tree (D66, A11). The other call places (navigate, tab_open, act, and wait_for with
// `until: user_done`) have their cases in the tests of each tool.

import assert from "node:assert/strict";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { CAPTCHA_FRAMES, CAPTCHA_SIGNS, captchaIn, vendorFrame } from "../dist/captcha_match.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { buttons, node, PAGE_URL, root, rootAt, type SessionTree, setTrees, type Shape, TREE } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  eventsNamed,
  FIRST_ATTACH,
  flush,
  request,
  responseTo,
  sayHello,
  validateResult,
} from "./fake_chrome.ts";
import { own, send, TAB } from "./prompt_kit.ts";
import { EXT_DIR, readJson } from "./support.ts";

const RECAPTCHA_ANCHOR = "https://www.google.com/recaptcha/api2/anchor";
const TURNSTILE_FRAME = "https://challenges.cloudflare.com/cdn-cgi/challenge-platform/x";

// The names of each page of the J9 record.
const J9 = {
  turnstile_ff: ["LBA m22 captcha-turnstile", "Widget containing a Cloudflare security challenge", "Cloudflare, opens in a new tab", "Cloudflare", "Verify you are human"],
  turnstile_aa: ["LBA m22 captcha-turnstile", "Widget containing a Cloudflare security challenge", "Cloudflare, opens in a new tab", "Cloudflare"],
  recaptcha: [
    "LBA m22 captcha-recaptcha",
    "reCAPTCHA",
    "reCAPTCHA",
    "This reCAPTCHA is for testing purposes only. Please report to the site admin if you are seeing this.",
    "I'm not a robot",
  ],
  badge: [
    "LBA m22 captcha-badge",
    "This site is protected by reCAPTCHA.",
    "reCAPTCHA",
    "reCAPTCHA",
    "This reCAPTCHA is for testing purposes only. Please report to the site admin if you are seeing this.",
    "reCAPTCHA",
    "Get a new challenge",
    "Get an audio challenge",
    "Get a visual challenge",
  ],
};

test("the frame patterns: the frames of reCAPTCHA, hCaptcha, and Turnstile are vendor frames, and a google.com page, a pattern in a query, a look-alike host, and a URL that does not parse are not", () => {
  assert.deepEqual(CAPTCHA_FRAMES, ["google.com/recaptcha/", "recaptcha.net/recaptcha/", "hcaptcha.com", "challenges.cloudflare.com"]);
  const rows: [string, boolean][] = [
    [RECAPTCHA_ANCHOR, true],
    ["https://www.recaptcha.net/recaptcha/api2/anchor", true],
    ["https://newassets.hcaptcha.com/captcha/v1/x/static/hcaptcha.html", true],
    [TURNSTILE_FRAME, true],
    ["https://google.com/recaptcha/api2/bframe", true],
    ["https://hcaptcha.com/", true],
    ["https://www.google.com/search", false],
    ["https://example.com/?next=hcaptcha.com", false],
    ["https://example.com/google.com/recaptcha/", false],
    ["https://nothcaptcha.com/", false],
    ["https://www.google.com/recaptchas", false],
    ["about:srcdoc", false],
    ["not a url", false],
    ["", false],
  ];
  for (const [url, vendor] of rows) assert.equal(vendorFrame(url), vendor, url);
});

test("each sign of CAPTCHA_SIGNS gives true in any case, alone and inside a longer name, with an empty frame map, and Search gives false", () => {
  assert.deepEqual(CAPTCHA_SIGNS, [
    "I'm not a robot",
    "recaptcha challenge",
    "Cloudflare security challenge",
    "hCaptcha security challenge",
    "hCaptcha challenge",
    "verify you are human",
  ]);
  for (const sign of CAPTCHA_SIGNS) {
    for (const name of [sign, sign.toUpperCase(), sign.toLowerCase(), `Widget containing ${sign}, expires soon`]) {
      assert.equal(captchaIn([], [name]), true, name);
    }
  }
  assert.equal(captchaIn([], ["Search"]), false);
  assert.equal(captchaIn([], []), false);
  assert.equal(captchaIn([], [""]), false);
});

test("A11: a reCAPTCHA frame with only the names reCAPTCHA and protected by reCAPTCHA is no match, nor is the name hCaptcha alone, and the checkbox I'm not a robot in the same tree is", () => {
  const badge = ["reCAPTCHA", "protected by reCAPTCHA", "This site is protected by reCAPTCHA."];
  assert.equal(captchaIn([RECAPTCHA_ANCHOR], badge), false);
  assert.equal(captchaIn(["https://newassets.hcaptcha.com/captcha/v1/x/static/hcaptcha.html"], ["hCaptcha"]), false);
  assert.equal(captchaIn([RECAPTCHA_ANCHOR], [...badge, "I'm not a robot"]), true);
});

test("the J9 names: the Turnstile pages and the reCAPTCHA checkbox page match, and the badge page does not, with or without its vendor frame", () => {
  assert.equal(captchaIn([TURNSTILE_FRAME], J9.turnstile_ff), true);
  assert.equal(captchaIn([TURNSTILE_FRAME], J9.turnstile_aa), true, "the frame title alone is a sign");
  assert.equal(captchaIn([RECAPTCHA_ANCHOR], J9.recaptcha), true);
  assert.equal(captchaIn([RECAPTCHA_ANCHOR], J9.badge), false);
  assert.equal(captchaIn([], J9.badge), false);
  // After the widget of the key 1x...AA went away, the frame URL stayed and no read matched.
  assert.equal(captchaIn([TURNSTILE_FRAME], ["LBA m22 captcha-turnstile"]), false);
});

test("the hand-written hCaptcha tree (not a live capture) matches by its two frame titles, with an empty frame map", () => {
  const { nodes } = readJson(join(EXT_DIR, "test", "fixtures", "ax_hcaptcha.json"));
  const names = nodes.flatMap((each: any) => (typeof each.name?.value === "string" ? [each.name.value] : []));
  assert.equal(captchaIn([], names), true);
  const titles = nodes.filter((each: any) => each.role.value === "Iframe").map((each: any) => each.name.value);
  assert.deepEqual(titles, ["Widget containing checkbox for hCaptcha security challenge", "hCaptcha challenge"]);
  for (const title of titles) assert.equal(captchaIn([], [title]), true, title);
  assert.equal(captchaIn([], names.filter((name: string) => !titles.includes(name))), false, "no other node is a sign");
});

// --- checkCaptcha on the stored tree, in a worker on the fake clock

const captchaEvents = (env: Env) => eventsNamed(env.port, "captcha_detected");
const safetyIn = (env: Env) => env.chrome.storage.session.data.tab_safety?.[TAB];
const recordOf = (env: Env) => safetyIn(env)?.handover;
const stateIn = (env: Env) => safetyIn(env)?.state ?? "agent";

// TAB of CLIENT on a loopback page, with `top` as its stored tree, stored with no check: the
// read_page runs in state `user` from hand_over, so its check starts nothing (#468), and Stop
// then ends the handover with no flag.
async function bootStored(t: TestContext, top: Shape): Promise<Env> {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, PAGE_URL);
  setTrees(env.chrome, { top });
  const handed = await send(env, "hand_over", { tab_id: TAB, reason: "Hold the tab" });
  assert.equal(handed.ok, true, JSON.stringify(handed.error));
  const read = await send(env, "read_page", { tab_id: TAB, filter: "all" });
  assert.equal(read.ok, true, JSON.stringify(read.error));
  await env.mods.handover.endHandover(TAB, "stopped");
  await flush();
  assert.equal(recordOf(env), undefined);
  assert.deepEqual(captchaEvents(env), []);
  return env;
}

async function check(env: Env) {
  await env.mods.captcha.checkCaptcha(TAB, CLIENT);
  await flush();
}

test("checkCaptcha on a stored tree with a sign starts one handover of kind captcha with no CDP command, and a second check sends no second captcha_detected", async (t) => {
  const env = await bootStored(t, root(node("Iframe", { name: "Widget containing a Cloudflare security challenge" })));
  const before = commands(env.chrome).length;

  await check(env);
  assert.deepEqual(captchaEvents(env), [{ v: PROTOCOL_VERSION, type: "event", name: "captcha_detected", client: CLIENT, tab_id: TAB }]);
  assert.equal(recordOf(env).kind, "captcha");
  await check(env);
  assert.equal(captchaEvents(env).length, 1);
  assert.deepEqual(commands(env.chrome).slice(before), [], "no Accessibility.getFullAXTree and no Page.getFrameTree");
});

test("checkCaptcha on a tab in state user from hand_over sends no captcha_detected and keeps the request record", async (t) => {
  const env = await bootStored(t, root(node("checkbox", { name: "I'm not a robot" })));
  const handed = await send(env, "hand_over", { tab_id: TAB, reason: "Pick a seat" });
  assert.equal(handed.ok, true, JSON.stringify(handed.error));

  await check(env);
  assert.deepEqual(captchaEvents(env), []);
  assert.equal(recordOf(env).kind, "request");
});

for (const [label, top] of [
  ["the names of the badge page", root(node("StaticText", { name: "This site is protected by reCAPTCHA." }), node("Iframe", { name: "reCAPTCHA" }), ...buttons("Get a new challenge"))],
  ["an ignored node with a sign, as J9 read only the nodes that are not ignored", root(node("Iframe", { name: "recaptcha challenge expires in two minutes", ignored: true }))],
] as const) {
  test(`checkCaptcha starts no handover for ${label}`, async (t) => {
    const env = await bootStored(t, top);
    await check(env);
    assert.deepEqual(captchaEvents(env), []);
    assert.equal(recordOf(env), undefined);
  });
}

test("checkCaptcha on a tab with no stored tree starts no handover and sends no command", async (t) => {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, PAGE_URL);
  await check(env);
  assert.deepEqual(captchaEvents(env), []);
  assert.equal(commands(env.chrome).filter((method) => method === TREE).length, 0);
});

test("after Done on a CAPTCHA handover, the check of the same document starts no new handover on the solved widget, and after a top-frame commit it does", async (t) => {
  const env = await bootStored(t, root(node("checkbox", { name: "I'm not a robot" })));
  await check(env);
  await env.chrome.runtime.sendMessage({ type: "handover_done", tab_id: TAB });
  await flush();
  assert.equal(recordOf(env), undefined);
  assert.equal(env.chrome.storage.session.data.tab_safety[TAB].captcha_done, true);

  // The solved checkbox keeps its name in the next stored tree.
  assert.equal((await send(env, "read_page", { tab_id: TAB, filter: "all" })).ok, true);
  await check(env);
  assert.equal(captchaEvents(env).length, 1);
  assert.equal(env.chrome.storage.session.data.tab_safety[TAB].state ?? "agent", "agent");

  env.chrome.fireCommitted(TAB);
  await flush();
  await check(env);
  assert.equal(captchaEvents(env).length, 2, "a new document checks again");
});

test("after widget_gone, a widget that shows again on the same document starts a new handover", async (t) => {
  const env = await bootStored(t, root(node("checkbox", { name: "I'm not a robot" })));
  await check(env);
  await env.mods.handover.endHandover(TAB, "widget_gone");
  await flush();
  assert.equal(env.chrome.storage.session.data.tab_safety?.[TAB]?.captcha_done, undefined);

  assert.equal((await send(env, "read_page", { tab_id: TAB, filter: "all" })).ok, true);
  await check(env);
  assert.equal(captchaEvents(env).length, 2);
});

test("widget_gone ends only a CAPTCHA record: a request record from hand_over stays, with no user_done", async (t) => {
  const env = await bootStored(t, root(...buttons("Next")));
  const handed = await send(env, "hand_over", { tab_id: TAB, reason: "Pick a seat" });
  assert.equal(handed.ok, true, JSON.stringify(handed.error));

  await env.mods.handover.endHandover(TAB, "widget_gone");
  await flush();
  assert.equal(recordOf(env).kind, "request");
  assert.deepEqual(eventsNamed(env.port, "user_done"), []);
});

// --- The check after each new full tree read (#468; spec 17.4, Hand over and CAPTCHA, item 6)
// The widget renders after the load: the frame session of the reCAPTCHA anchor attaches with
// its checkbox. The attach is a frame event, so the stored tree of the load is not fresh, and
// find reads too. Each read tool runs the check after its commit and before its response.

const FOCUS = "Emulation.setFocusEmulationEnabled";
const LOAD = root(...buttons("Add one", "Reset"));
const CHECKBOX = rootAt(RECAPTCHA_ANCHOR, node("checkbox", { name: "I'm not a robot" }));
// The names of the J9 badge page, with no sign, in a reCAPTCHA frame (A11, A28).
const BADGE = rootAt(RECAPTCHA_ANCHOR, ...J9.badge.slice(1).map((name) => node("StaticText", { name })));

// The commands of each tool (spec 18.1): the attach of the first read, the tree reads, and
// focus emulation around the wait of wait_for. The check adds none.
const READ_ROW: readonly string[] = [...FIRST_ATTACH, TREE];
const READS = [
  { tool: "read_page", args: { filter: "all" }, row: READ_ROW },
  { tool: "find", args: { query: "Add one" }, row: READ_ROW },
  { tool: "wait_for", args: { until: "text", value: "Add one", quiet_ms: 1_500 }, row: [...READ_ROW, FOCUS] },
];

type Load = Env & { trees: Record<string, SessionTree> };

let calls = 0;

// One call on TAB, and the loop runs until its response.
async function answer(env: Env, tool: string, args: object) {
  const id = `call-${++calls}`;
  env.port.deliver(request(id, tool, { tab_id: TAB, ...args }));
  for (let pass = 0; pass < 20 && !answered(env, id); pass++) await flush();
  return responseTo(env.port, id);
}

// TAB of CLIENT on a loopback page, with LOAD as its stored tree after one read_page, and no
// event.
async function bootLoad(t: TestContext): Promise<Load> {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, PAGE_URL);
  const trees: Record<string, SessionTree> = { top: LOAD };
  setTrees(env.chrome, trees);
  const read = await answer(env, "read_page", { filter: "all" });
  assert.equal(read.ok, true, JSON.stringify(read.error));
  assert.deepEqual(captchaEvents(env), []);
  return Object.assign(env, { trees });
}

// The frame session of the widget attaches, with `frame` as its tree.
async function widgetRenders(env: Load, frame: Shape = CHECKBOX) {
  env.trees.s1 = frame;
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: RECAPTCHA_ANCHOR });
  await flush();
}

// Done of the person in the alert.
async function done(env: Env) {
  await env.chrome.runtime.sendMessage({ type: "handover_done", tab_id: TAB });
  await flush();
}

const treeReads = (response: any) => response.cdp.filter((method: string) => method === TREE);

for (const { tool, args, row } of READS) {
  test(`UC34 a ${tool} that reads a late widget gives captcha_detected before its answer and the state user, a second ${tool} gives none, and after Done none`, async (t) => {
    const env = await bootLoad(t);
    await widgetRenders(env);

    const first = await answer(env, tool, args);

    assert.equal(first.ok, true, JSON.stringify(first.error));
    validateResult(tool, first.result);
    assert.deepEqual(treeReads(first), [TREE, TREE], "the top and the frame");
    assert.deepEqual(captchaEvents(env), [{ v: PROTOCOL_VERSION, type: "event", name: "captcha_detected", client: CLIENT, tab_id: TAB }]);
    assert.ok(env.port.posted.indexOf(captchaEvents(env)[0]) < env.port.posted.indexOf(first), "the event goes out before the answer");
    assert.equal(recordOf(env).kind, "captcha");
    assert.equal(stateIn(env), "user");
    assert.deepEqual(commands(env.chrome).filter((method) => !row.includes(method)), [], "each command is in the row of the tool");

    const second = await answer(env, tool, args);
    assert.equal(second.ok, true, JSON.stringify(second.error));
    assert.equal(captchaEvents(env).length, 1, "a read in state user starts nothing");

    await done(env);
    assert.equal(safetyIn(env).captcha_done, true);
    const third = await answer(env, tool, args);
    assert.equal(third.ok, true, JSON.stringify(third.error));
    assert.equal(captchaEvents(env).length, 1, "the solved widget of the document starts nothing");
    assert.equal(stateIn(env), "agent");
  });

  test(`A11 A28 a ${tool} that reads only the reCAPTCHA badge and its frame starts no handover`, async (t) => {
    const env = await bootLoad(t);
    await widgetRenders(env, BADGE);

    const response = await answer(env, tool, args);

    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.deepEqual(treeReads(response), [TREE, TREE], "the top and the frame");
    assert.deepEqual(captchaEvents(env), []);
    assert.equal(recordOf(env), undefined);
  });
}

test("a find on a fresh stored tree reads nothing and runs no check, also with a sign that no flag covers", async (t) => {
  const env = await bootLoad(t);
  await widgetRenders(env);
  const first = await answer(env, "find", { query: "Add one" });
  assert.deepEqual(first.cdp, [TREE, TREE]);
  assert.equal(captchaEvents(env).length, 1);
  // Stop ends the handover with no flag, and the stored tree stays fresh.
  await env.mods.handover.endHandover(TAB, "stopped");
  await flush();
  assert.equal(recordOf(env), undefined);

  const second = await answer(env, "find", { query: "Add one" });

  assert.equal(second.ok, true, JSON.stringify(second.error));
  assert.deepEqual(second.cdp, []);
  assert.equal(captchaEvents(env).length, 1);
  assert.equal(recordOf(env), undefined);
});

test("UC34 a read_page with a stale cursor that reads a late widget gives stale_ref with captcha_detected before it, and the state user", async (t) => {
  const env = await bootLoad(t);
  const paged = await answer(env, "read_page", { filter: "all", max_items: 1 });
  const cursor = paged.result.result.more_cursor;
  assert.equal(typeof cursor, "string");
  await widgetRenders(env);

  const response = await answer(env, "read_page", { filter: "all", cursor });

  assert.equal(response.ok, false);
  assert.equal(response.error.code, "stale_ref");
  assert.equal(captchaEvents(env).length, 1);
  assert.ok(env.port.posted.indexOf(captchaEvents(env)[0]) < env.port.posted.indexOf(response), "the event goes out before the failure");
  assert.equal(recordOf(env).kind, "captcha");
  assert.equal(stateIn(env), "user");
});

test("#468 Done of a hand_over on a stored tree with a sign sets captcha_done, and the next read_page gives user_done and no captcha_detected", async (t) => {
  const env = await bootStored(t, root(...buttons("Add one"), node("checkbox", { name: "I'm not a robot" })));
  const handed = await send(env, "hand_over", { tab_id: TAB, reason: "Solve the check" });
  assert.equal(handed.ok, true, JSON.stringify(handed.error));
  assert.equal(recordOf(env).kind, "request");

  await done(env);
  assert.equal(safetyIn(env).captcha_done, true);
  const read = await answer(env, "read_page", { filter: "all" });

  assert.equal(read.ok, true, JSON.stringify(read.error));
  const userDone = eventsNamed(env.port, "user_done");
  assert.deepEqual(userDone, [{ v: PROTOCOL_VERSION, type: "event", name: "user_done", client: CLIENT, tab_id: TAB }]);
  assert.ok(env.port.posted.indexOf(userDone[0]) < env.port.posted.indexOf(read), "the event goes out before the answer");
  assert.deepEqual(captchaEvents(env), []);
  assert.equal(stateIn(env), "agent");
});

test("#468 Done of a hand_over after a top-frame commit sets no captcha_done from the stored tree of the page that the person left", async (t) => {
  const env = await bootStored(t, root(...buttons("Add one"), node("checkbox", { name: "I'm not a robot" })));
  const handed = await send(env, "hand_over", { tab_id: TAB, reason: "Solve the check" });
  assert.equal(handed.ok, true, JSON.stringify(handed.error));
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "TOP", loaderId: "L-NEXT", url: PAGE_URL }, type: "Navigation" });
  await flush();

  await done(env);

  assert.equal(safetyIn(env)?.captcha_done, undefined);
  assert.equal(stateIn(env), "agent");
  assert.equal(eventsNamed(env.port, "user_done").length, 1);
});

test("#468 Done of a hand_over with no sign in the stored tree sets no flag, and a later read of the sign starts a CAPTCHA handover", async (t) => {
  const env = await bootLoad(t);
  const handed = await send(env, "hand_over", { tab_id: TAB, reason: "Pick a seat" });
  assert.equal(handed.ok, true, JSON.stringify(handed.error));

  await done(env);
  assert.equal(safetyIn(env)?.captcha_done, undefined);
  assert.equal(stateIn(env), "agent");
  await widgetRenders(env);
  const read = await answer(env, "read_page", { filter: "all" });

  assert.equal(read.ok, true, JSON.stringify(read.error));
  assert.equal(captchaEvents(env).length, 1);
  assert.equal(recordOf(env).kind, "captcha");
});
