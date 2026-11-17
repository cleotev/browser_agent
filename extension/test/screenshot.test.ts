// The real screenshot, driven by the frames that reach the worker. The layout metrics
// are hand-written from the CDP docs (spec 17.3, Screenshots), and gate G1 reads a real
// page. A fake viewport gives `cssVisualViewport` in CSS pixels and the deprecated
// `visualViewport` in device pixels, so the ratio of the two widths is the dpr.

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { RETRY_FIX } from "../dist/dispatch.js";
import {
  bootWorker,
  commands,
  type Env,
  type FakeChrome,
  FIRST_ATTACH,
  flush,
  openBlank,
  readFixture,
  request,
  responseTo,
  sayHello,
  validateResult,
} from "./fake_chrome.ts";
import { EXT_DIR } from "./support.ts";

const NAME = "hermes";
const METRICS = "Page.getLayoutMetrics";
const CAPTURE = "Page.captureScreenshot";

const FIXTURE = readFixture("results/screenshot.json");
const PAGE = FIXTURE.page;
const PNG: string = FIXTURE.result.data;

function noAnswer(what: string) {
  return { code: "cdp_error", message: `Chrome gave no ${what} for the screenshot.`, fix: RETRY_FIX, source: "builtin" };
}

function metrics(width: number, height: number, dpr: number, pageX = 0, pageY = 0) {
  const zoom = { offsetX: 0, offsetY: 0, scale: 1, zoom: 1 };
  return {
    cssVisualViewport: { ...zoom, pageX, pageY, clientWidth: width, clientHeight: height },
    visualViewport: { ...zoom, pageX, pageY, clientWidth: width * dpr, clientHeight: height * dpr },
  };
}

function setView(chrome: FakeChrome, view: unknown) {
  chrome.debugger.results.set(METRICS, view);
  chrome.debugger.results.set(CAPTURE, { data: PNG });
}

async function bootShot(t: TestContext) {
  const env = await bootWorker(t);
  await sayHello(env, NAME);
  const tabId = await openBlank(env, "open");
  env.chrome.finishLoad(tabId, { url: PAGE.url, title: PAGE.title });
  await flush();
  return { env, chrome: env.chrome, tabId };
}

async function shoot(env: Env, id: string, args: object) {
  env.port.deliver(request(id, "screenshot", args));
  await flush();
  return responseTo(env.port, id);
}

function captures(chrome: FakeChrome) {
  return chrome.debugger.logged("sendCommand").filter((entry) => entry.method === CAPTURE);
}

function shotOf(env: Env, tabId: number) {
  return env.mods.tabState.shotOf(tabId);
}

function navigated(env: Env, tabId: number, frame: object) {
  env.chrome.debugger.emit(tabId, "Page.frameNavigated", { frame: { url: PAGE.url, ...frame }, type: "Navigation" });
}

// --- Chain

test("HOP screenshot with tab_id and max_width 1280 on 1600 CSS px at dpr 2: clip scale 0.4, a 1280-px image in the response, and a kept s of 0.8", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1600, 900, 2, 0, 300));

  const response = await shoot(env, "shot", { tab_id: tabId, max_width: 1280 });

  assert.equal(response.ok, true);
  assert.deepEqual(captures(chrome).map((entry) => entry.params), [
    { format: "png", fromSurface: true, clip: { x: 0, y: 300, width: 1600, height: 900, scale: 0.4 } },
  ]);
  assert.deepEqual(response.result, { tab_id: tabId, page: PAGE, result: { width: 1280, height: 720, data: PNG } });
  validateResult("screenshot", response.result);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METRICS, CAPTURE]);
  assert.deepEqual(shotOf(env, tabId), { scale: 0.8, width: 1280, height: 720, loaderId: undefined });
});

// --- The clip and the size

test("1000 CSS px at dpr 2 with no max_width (default 1280): clip scale 0.5, width 1000, and a kept s of 1", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1000, 700, 2));

  const response = await shoot(env, "shot", { tab_id: tabId });

  assert.equal(response.ok, true);
  assert.deepEqual(captures(chrome).map((entry) => entry.params.clip), [
    { x: 0, y: 0, width: 1000, height: 700, scale: 0.5 },
  ]);
  assert.deepEqual(response.result.result, { width: 1000, height: 700, data: PNG });
  validateResult("screenshot", response.result);
  assert.equal(shotOf(env, tabId).scale, 1);
});

test("the result of a 1 x 1 CSS px viewport is the fixture of schema/fixtures/valid/results/screenshot.json", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1, 1, 1));

  const response = await shoot(env, "shot", { tab_id: tabId });

  assert.deepEqual(response.result, { ...FIXTURE, tab_id: tabId });
  validateResult("screenshot", response.result);
});

test("a call on an attached tab sends only Page.getLayoutMetrics and Page.captureScreenshot, to the top session", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1600, 900, 2));

  const first = await shoot(env, "first", { tab_id: tabId });
  const second = await shoot(env, "second", { tab_id: tabId });

  assert.deepEqual(first.cdp, [...FIRST_ATTACH, METRICS, CAPTURE]);
  assert.deepEqual(second.cdp, [METRICS, CAPTURE]);
  assert.deepEqual(commands(chrome), [...FIRST_ATTACH, METRICS, CAPTURE, METRICS, CAPTURE]);
  assert.equal(chrome.debugger.sentTo().length, commands(chrome).length);
});

test("max_width at its bounds, and a CSS size that is not whole, give an image within max_width", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  const cases = [
    { css: [1600, 900, 2], max_width: 320, clip: 0.1, size: { width: 320, height: 180 }, s: 0.2 },
    { css: [1600, 900, 2], max_width: 2560, clip: 0.5, size: { width: 1600, height: 900 }, s: 1 },
    // A page zoom of 110% on a 1280-px window at dpr 2.2.
    { css: [1280 / 1.1, 800 / 1.1, 2.2], max_width: 1280, clip: 1 / 2.2, size: { width: 1164, height: 727 }, s: 1 },
  ];
  for (const [index, { css, max_width, clip, size, s }] of cases.entries()) {
    const [width, height, dpr] = css;
    setView(chrome, metrics(width, height, dpr));
    const response = await shoot(env, `shot-${index}`, { tab_id: tabId, max_width });
    const sent = captures(chrome).at(-1)?.params.clip;
    assert.equal(response.ok, true, `case ${index}`);
    assert.deepEqual({ ...sent, scale: undefined }, { x: 0, y: 0, width, height, scale: undefined }, `case ${index}`);
    assert.ok(Math.abs(sent.scale - clip) < 1e-12, `case ${index}: clip scale ${sent.scale}`);
    assert.deepEqual(response.result.result, { ...size, data: PNG }, `case ${index}`);
    assert.ok(response.result.result.width <= max_width, `case ${index}`);
    assert.ok(Math.abs(shotOf(env, tabId).scale - s) < 1e-12, `case ${index}`);
  }
});

// --- Failures

test("a viewport with no size or no device width gives cdp_error before any capture, and keeps no shot", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  const { cssVisualViewport, visualViewport } = metrics(1600, 900, 2);
  const views = [metrics(0, 900, 2), metrics(1600, 0, 2), { cssVisualViewport }, { visualViewport }, {}];
  for (const [index, view] of views.entries()) {
    setView(chrome, view);
    const response = await shoot(env, `shot-${index}`, { tab_id: tabId });
    assert.equal(response.ok, false, `case ${index}`);
    assert.deepEqual(response.error, noAnswer("viewport size"), `case ${index}`);
    assert.equal(response.cdp.at(-1), METRICS, `case ${index}`);
  }
  assert.deepEqual(captures(chrome), []);
  assert.equal(shotOf(env, tabId), undefined);
});

test("a capture with no image data gives cdp_error and keeps no shot", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1600, 900, 2));
  for (const [index, answer] of [{}, { data: "" }, { data: 7 }].entries()) {
    chrome.debugger.results.set(CAPTURE, answer);
    const response = await shoot(env, `shot-${index}`, { tab_id: tabId });
    assert.deepEqual(response.error, noAnswer("image"), `case ${index}`);
  }
  assert.equal(shotOf(env, tabId), undefined);
});

test("the DisableScreenshots policy text on the capture gives policy_restricted with the source organization", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1600, 900, 2));
  chrome.debugger.failMethod(CAPTURE, "Screenshot capture is restricted by policy.");

  const response = await shoot(env, "shot", { tab_id: tabId });

  assert.equal(response.error.code, "policy_restricted");
  assert.equal(response.error.source, "organization");
  assert.match(response.error.fix, /DisableScreenshots/);
  assert.equal(shotOf(env, tabId), undefined);
});

// --- The kept shot (D42)

test("the shot holds for its document: a frame navigation keeps it, a top navigation or a detach drops it", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1600, 900, 2));
  await shoot(env, "first", { tab_id: tabId, max_width: 1280 });
  assert.equal(shotOf(env, tabId).scale, 0.8);

  navigated(env, tabId, { id: "CHILD", parentId: "TOP", loaderId: "C1" });
  assert.equal(shotOf(env, tabId).scale, 0.8, "a child frame keeps the shot");

  navigated(env, tabId, { id: "TOP", loaderId: "L1" });
  assert.equal(shotOf(env, tabId), undefined, "a new top document has no shot");

  await shoot(env, "second", { tab_id: tabId, max_width: 320 });
  assert.deepEqual(shotOf(env, tabId), { scale: 0.2, width: 320, height: 180, loaderId: "L1" });

  chrome.debugger.cancel();
  await flush();
  assert.equal(shotOf(env, tabId), undefined, "a detach drops the shot");
});

test("the newest top frame names the document, also when an old top frame stays in the frame map", async (t) => {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1600, 900, 2));
  await shoot(env, "attach", { tab_id: tabId });
  navigated(env, tabId, { id: "TOP", loaderId: "L1" });
  navigated(env, tabId, { id: "TOP-2", loaderId: "L2" });

  await shoot(env, "shot", { tab_id: tabId });
  assert.equal(env.mods.tabState.topLoaderId(tabId), "L2");
  assert.equal(shotOf(env, tabId)?.loaderId, "L2");

  navigated(env, tabId, { id: "TOP-2", loaderId: "L3" });
  assert.equal(shotOf(env, tabId), undefined, "a navigation of the newest top frame drops the shot");
});

// The capture waits until `change` has run, then the call ends.
async function duringCapture(t: TestContext, change: (env: Env, tabId: number) => void) {
  const { env, chrome, tabId } = await bootShot(t);
  setView(chrome, metrics(1600, 900, 2));
  const gate = Promise.withResolvers<void>();
  const real = chrome.debugger.sendCommand;
  chrome.debugger.sendCommand = async (target, method, params) => {
    if (method === CAPTURE) await gate.promise;
    return real(target, method, params);
  };
  env.port.deliver(request("shot", "screenshot", { tab_id: tabId }));
  await flush();
  change(env, tabId);
  gate.resolve();
  await flush();
  assert.equal(responseTo(env.port, "shot").ok, true);
  return { env, chrome, tabId };
}

test("a top navigation during the call leaves no shot for the new document", async (t) => {
  const { env, tabId } = await duringCapture(t, (env, tabId) => navigated(env, tabId, { id: "TOP", loaderId: "L1" }));
  assert.equal(shotOf(env, tabId), undefined);
});

// Chrome rejects with "Debugger is not attached" and fires no onDetach, so the call
// attaches again and retries the capture on a new link.
test("a new link during the call keeps no shot, also with no loader id", async (t) => {
  const { env, chrome, tabId } = await duringCapture(t, (env, tabId) => env.chrome.debugger.attached.delete(tabId));
  assert.equal(chrome.debugger.loggedTabs("attach").length, 2, "the retry attached again");
  assert.equal(shotOf(env, tabId), undefined);
});

// --- The source

test("no file of the extension names captureVisibleTab", () => {
  for (const dir of ["src", "dist"]) {
    const files = readdirSync(join(EXT_DIR, dir), { recursive: true, encoding: "utf8" }).filter((file) =>
      /\.(ts|js)$/.test(file),
    );
    assert.ok(files.some((file) => file.startsWith("tools")), `${dir} has the tools`);
    for (const file of files) {
      assert.doesNotMatch(readFileSync(join(EXT_DIR, dir, file), "utf8"), /captureVisibleTab/, `${dir}/${file}`);
    }
  }
});
