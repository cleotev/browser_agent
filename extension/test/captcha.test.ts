// The CAPTCHA check (#257; spec 17.4, Hand over and CAPTCHA, items 6 to 8; plan D62, A11,
// A28): the frame patterns, the signs of a challenge, and the check on the stored tree. The
// names of the J9 cases are the live names of the J9 record of #244 (Chrome 158.0.8127.37,
// test/investigate/m22/records-m22.md). fixtures/ax_hcaptcha.json is NOT a live capture: it
// is a tree written by hand from the two frame titles of the hCaptcha vendor script (from
// general knowledge), because hCaptcha refuses loopback hosts and #244 read no hCaptcha tree
// (D66, A11). The call places (navigate, tab_open, act, wait_for) have their cases in the
// tests of each tool.

import assert from "node:assert/strict";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { CAPTCHA_FRAMES, CAPTCHA_SIGNS, captchaIn, vendorFrame } from "../dist/captcha.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { buttons, node, PAGE_URL, root, setTrees, type Shape, TREE } from "./ax_trees.ts";
import { bootWorker, CLIENT, commands, type Env, eventsNamed, flush, sayHello } from "./fake_chrome.ts";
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
const recordOf = (env: Env) => env.chrome.storage.session.data.tab_safety?.[TAB]?.handover;

// TAB of CLIENT on a loopback page, with `top` as its stored tree after one read_page.
async function bootStored(t: TestContext, top: Shape): Promise<Env> {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, PAGE_URL);
  setTrees(env.chrome, { top });
  const read = await send(env, "read_page", { tab_id: TAB, filter: "all" });
  assert.equal(read.ok, true, JSON.stringify(read.error));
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
