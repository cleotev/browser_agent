// The real navigate, driven by the frames that reach the worker. The fake never moves
// a tab to `loading` on a command, so each test sets the state that it needs.

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { detachedError } from "../dist/cdp_errors.js";
import { CALL_LIMIT_MS, RETRY_FIX, unknownTabError } from "../dist/dispatch.js";
import {
  bootWorker,
  CLIENT,
  clientGone,
  type Env,
  type FakeChrome,
  flush,
  holdFirst,
  listenerCounts,
  openBlank,
  readFixture,
  request,
  responses,
  responseTo,
  sayHello,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { EXT_DIR } from "./support.ts";

const NAME = "hermes";
const OTHER_CLIENT = "777";
const OTHER_NAME = "codex";
const NEVER_TAB = 5555;

const OLD_URL = "http://127.0.0.1:8765/old.html";
const OLD_TITLE = "LBA old";
const TARGET = "http://127.0.0.1:8765/text.html";
const TITLE = "LBA text";
const ENTRY_URL = "https://entry.example/private?token=abc";
const ENTRY_TITLE = "LBA entry";

const NAVIGATE = "Page.navigate";
const HISTORY = "Page.getNavigationHistory";
const ENTRY = "Page.navigateToHistoryEntry";

const SETTLE_MS = 5_000;
const DETACH_BATCH_MS = 100;
const FAILED_FIX = "Check the url, then call navigate again. If it fails again, tell the user.";

function failedLoad(message: string) {
  return { code: "navigate_failed", message, fix: FAILED_FIX, source: "builtin" };
}

function refused(what: string) {
  return { code: "cdp_error", message: `Chrome refused ${what}.`, fix: RETRY_FIX, source: "builtin" };
}

async function settledTab(env: Env, id: string): Promise<number> {
  const tabId = await openBlank(env, id);
  env.chrome.finishLoad(tabId, { url: OLD_URL, title: OLD_TITLE });
  await flush();
  return tabId;
}

// The tab starts settled, so a test proves that the old `complete` is not used.
async function bootNav(t: TestContext) {
  const env = await bootWorker(t);
  await sayHello(env, NAME);
  const tabId = await settledTab(env, "open");
  return { env, chrome: env.chrome, tabId, baseline: listenerCounts(env) };
}

function setLoading(chrome: FakeChrome, tabId: number) {
  chrome.tabs.state.set(tabId, { ...chrome.tabs.state.get(tabId)!, status: "loading" });
}

function commands(chrome: FakeChrome) {
  return chrome.debugger.logged("sendCommand").map((entry) => entry.method);
}

function sentAs(chrome: FakeChrome, method: string) {
  return chrome.debugger.logged("sendCommand").filter((entry) => entry.method === method);
}

// The ids are no index, so a test catches an index passed as an id.
function setHistory(chrome: FakeChrome, currentIndex: number, ids: number[]) {
  const entries = ids.map((id) => ({ id, url: `${ENTRY_URL}&id=${id}` }));
  chrome.debugger.results.set(HISTORY, { currentIndex, entries });
}

function failLoadWith(chrome: FakeChrome, errorText: string) {
  chrome.debugger.results.set(NAVIGATE, { errorText });
}

// Each call of `method` fails until a test sets another.
function failOn(chrome: FakeChrome) {
  const real = chrome.debugger.sendCommand;
  const fail = { method: "" };
  chrome.debugger.sendCommand = async (target, method, params) => {
    if (method === fail.method) chrome.debugger.failNext("sendCommand", "hunter2");
    return real(target, method, params);
  };
  return fail;
}

// The confirm read comes before the final read, so `failNext` alone would hit it.
function failSecondRead(chrome: FakeChrome, text: string) {
  const real = chrome.tabs.get;
  let reads = 0;
  chrome.tabs.get = async (tabId) => {
    if (++reads === 2) {
      chrome.tabs.get = real;
      chrome.tabs.failNext("get", text);
    }
    return real(tabId);
  };
}

async function go(env: Env, id: string, tabId: number, url: string) {
  env.port.deliver(request(id, "navigate", { tab_id: tabId, url }));
  await flush();
}

function answered(env: Env, id: string) {
  return responses(env.port).some((frame) => frame.id === id);
}

function ended(env: Env, baseline: number[]) {
  assert.deepEqual(listenerCounts(env), baseline);
}

function tabSets(env: Env) {
  return env.chrome.storage.session.data.tab_sets ?? {};
}

function ringEntry(env: Env, id: string) {
  return env.chrome.storage.session.data.call_ring.find((entry: any) => entry.id === id);
}

// --- Happy path

test("HOP navigate with only tab_id and url: the url reaches Page.navigate and the response has url, title, status, method", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);

  await go(env, "nav", tabId, TARGET);

  const [sent] = chrome.debugger.logged("sendCommand");
  assert.equal(sent.tabId, tabId);
  assert.equal(sent.method, NAVIGATE);
  assert.deepEqual(sent.params, { url: TARGET, transitionType: "typed" });

  chrome.finishLoad(tabId, { url: sent.params.url, title: TITLE });
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.result, {
    tab_id: tabId,
    page: { untrusted: true, url: TARGET, title: TITLE },
    result: { status: "complete", method: "direct" },
  });
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("the old page's complete does not end the wait", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  assert.equal(chrome.tabs.state.get(tabId)!.status, "complete");

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();

  const response = responseTo(env.port, "nav");
  assert.equal(response.result.result.status, "complete");
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("back returns method history and goes to the entry before currentIndex", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52, 63]);

  await go(env, "back", tabId, "back");
  assert.equal(answered(env, "back"), false);
  assert.deepEqual(sentAs(chrome, ENTRY)[0].params, { entryId: 41 });

  chrome.finishLoad(tabId, { url: ENTRY_URL, title: ENTRY_TITLE });
  await flush();

  const response = responseTo(env.port, "back");
  assert.deepEqual(response.result, {
    tab_id: tabId,
    page: { untrusted: true, url: ENTRY_URL, title: ENTRY_TITLE },
    result: { status: "complete", method: "history" },
  });
  assert.deepEqual(response.cdp, [HISTORY, ENTRY]);
  ended(env, baseline);
});

test("forward returns method history and goes to the entry after currentIndex", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52, 63]);

  await go(env, "forward", tabId, "forward");
  assert.equal(answered(env, "forward"), false);
  assert.deepEqual(sentAs(chrome, ENTRY)[0].params, { entryId: 63 });

  chrome.finishLoad(tabId, { url: ENTRY_URL, title: ENTRY_TITLE });
  await flush();

  const response = responseTo(env.port, "forward");
  assert.deepEqual(response.result, {
    tab_id: tabId,
    page: { untrusted: true, url: ENTRY_URL, title: ENTRY_TITLE },
    result: { status: "complete", method: "history" },
  });
  assert.deepEqual(response.cdp, [HISTORY, ENTRY]);
  ended(env, baseline);
});

test("results pass the schema for direct and for history", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52]);

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();
  validateResult("navigate", responseTo(env.port, "nav").result);
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);

  await go(env, "back", tabId, "back");
  chrome.finishLoad(tabId, { url: ENTRY_URL, title: ENTRY_TITLE });
  await flush();
  validateResult("navigate", responseTo(env.port, "back").result);
  assert.deepEqual(responseTo(env.port, "back").cdp, [HISTORY, ENTRY]);
  ended(env, baseline);
});

test("T1 navigate keeps the tab in the agent group, the badge ON, and the call in the ring", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const { groupId } = chrome.tabs.state.get(tabId)!;
  setHistory(chrome, 1, [41, 52]);

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.equal(chrome.tabs.state.get(tabId)!.groupId, groupId);
  assert.equal(chrome.tabGroups.groups.get(groupId)!.title, `agent · ${NAME}`);
  assert.equal(chrome.action.text, "ON");
  assert.equal(ringEntry(env, "nav").status, "ok");
  assert.equal(ringEntry(env, "nav").site, new URL(TARGET).host);

  await go(env, "back", tabId, "back");
  assert.equal(ringEntry(env, "back").site, "");
  chrome.finishLoad(tabId, { url: ENTRY_URL, title: ENTRY_TITLE });
  await flush();

  assert.equal(ringEntry(env, "back").status, "ok");
  assert.equal(ringEntry(env, "back").site, new URL(ENTRY_URL).host);
  assert.deepEqual(responseTo(env.port, "back").cdp, [HISTORY, ENTRY]);
  ended(env, baseline);
});

test("about:blank through navigate waits for complete", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);

  await go(env, "nav", tabId, "about:blank");
  assert.equal(answered(env, "nav"), false);

  chrome.finishLoad(tabId, { url: "about:blank", title: "" });
  await flush();

  const response = responseTo(env.port, "nav");
  assert.equal(response.result.page.url, "about:blank");
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

// --- History boundaries

test("currentIndex boundaries pick the right entry or refuse", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const three = [41, 52, 63];
  const rows = [
    { index: 0, ids: three, back: null, forward: 52 },
    { index: 1, ids: three, back: 41, forward: 63 },
    { index: 2, ids: three, back: 52, forward: null },
    { index: 0, ids: [41], back: null, forward: null },
  ];

  for (const row of rows) {
    for (const word of ["back", "forward"] as const) {
      const id = `${row.index}-of-${row.ids.length}-${word}`;
      const before = sentAs(chrome, ENTRY).length;
      setHistory(chrome, row.index, row.ids);

      await go(env, id, tabId, word);

      const want = row[word];
      if (want === null) {
        assert.equal(responseTo(env.port, id).error.code, "bad_args", id);
        assert.deepEqual(responseTo(env.port, id).cdp, [HISTORY], id);
        assert.equal(sentAs(chrome, ENTRY).length, before, id);
      } else {
        assert.deepEqual(sentAs(chrome, ENTRY).at(-1)!.params, { entryId: want }, id);
        chrome.finishLoad(tabId);
        await flush();
        assert.equal(responseTo(env.port, id).result.result.method, "history", id);
        assert.deepEqual(responseTo(env.port, id).cdp, [HISTORY, ENTRY], id);
      }
      ended(env, baseline);
    }
  }
});

async function noEntryRefused(t: TestContext, word: "back" | "forward") {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId); // A settle would hold the answer.
  setHistory(chrome, 0, [41]);

  await go(env, "nav", tabId, word);

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, {
    code: "bad_args",
    message: `This tab has no history entry to go ${word} to.`,
    fix: "Call navigate with a url.",
    source: "builtin",
  });
  assert.deepEqual(response.cdp, [HISTORY]);
  assert.deepEqual(sentAs(chrome, ENTRY), []);
  assert.equal(JSON.stringify(response.error).includes(ENTRY_URL), false);
  ended(env, baseline);
}

test("back with no entry returns a clear bad_args and starts no navigation", async (t) => {
  await noEntryRefused(t, "back");
});

test("forward with no entry returns bad_args", async (t) => {
  await noEntryRefused(t, "forward");
});

test('a history call never gives "back" as page.url', async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  chrome.tabs.state.set(tabId, { ...chrome.tabs.state.get(tabId)!, url: "", pendingUrl: undefined });
  setHistory(chrome, 1, [41, 52]);

  await go(env, "back", tabId, "back");
  chrome.finishLoad(tabId, { url: "", title: "" });
  await flush();

  const { result, cdp } = responseTo(env.port, "back");
  assert.equal(result.page.url, "");
  validateResult("navigate", result);
  assert.deepEqual(cdp, [HISTORY, ENTRY]);
  ended(env, baseline);
});

// --- Failed load

test("errorText gives navigate_failed with the net error and a fix", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const texts = [
    "net::ERR_CONNECTION_REFUSED",
    "net::ERR_NAME_NOT_RESOLVED",
    "net::ERR_HTTP2_PROTOCOL_ERROR",
  ];

  for (const text of texts) {
    failLoadWith(chrome, text);

    await go(env, text, tabId, TARGET);

    const response = responseTo(env.port, text);
    assert.deepEqual(response.error, failedLoad(`Chrome could not load the page: ${text}.`));
    assert.deepEqual(response.cdp, [NAVIGATE]);
    ended(env, baseline);
  }
});

test("errorText that is not a net error gives the fixed text", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);

  for (const text of ["hunter2", "net::ERR_X hunter2", "xnet::ERR_FOO", "net::err_foo"]) {
    failLoadWith(chrome, text);

    await go(env, text, tabId, TARGET);

    const { error, cdp } = responseTo(env.port, text);
    assert.deepEqual(error, failedLoad("Chrome could not load the page."), text);
    assert.equal(JSON.stringify(error).includes("hunter2"), false);
    assert.deepEqual(cdp, [NAVIGATE]);
    ended(env, baseline);
  }
});

test("a complete of the old page before the reply does not end the call", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const heldMs = 10_000;

  setLoading(chrome, tabId);
  const gate = holdFirst(chrome.debugger, "sendCommand");
  await go(env, "nav", tabId, TARGET);
  chrome.tabs.onUpdated.fire(tabId, { status: "complete" });
  await flush();
  gate.resolve();
  await flush();
  assert.equal(answered(env, "nav"), false);

  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();
  assert.equal(responseTo(env.port, "nav").result.page.url, TARGET);
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  ended(env, baseline);

  // The confirm read starts late here, so its own limit ends after the call limit.
  setLoading(chrome, tabId);
  const late = holdFirst(chrome.debugger, "sendCommand");
  await go(env, "stuck", tabId, TARGET);
  chrome.tabs.onUpdated.fire(tabId, { status: "complete" });
  await tick(env, heldMs);
  late.resolve();
  await flush();

  await tick(env, CALL_LIMIT_MS - heldMs - 1);
  assert.equal(answered(env, "stuck"), false);
  await tick(env, 1);
  assert.equal(responseTo(env.port, "stuck").error.code, "timeout");

  await tick(env, CALL_LIMIT_MS);
  assert.equal(responseTo(env.port, "stuck").error.code, "timeout");
  assert.deepEqual(responseTo(env.port, "stuck").cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("a reply with errorText after a complete still gives navigate_failed", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  failLoadWith(chrome, "net::ERR_FAILED");
  const gate = holdFirst(chrome.debugger, "sendCommand");

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET });
  await flush();
  assert.equal(answered(env, "nav"), false);

  gate.resolve();
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, failedLoad("Chrome could not load the page: net::ERR_FAILED."));
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("a clean reply after a complete returns direct", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const gate = holdFirst(chrome.debugger, "sendCommand");

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();
  assert.equal(answered(env, "nav"), false);

  gate.resolve();
  await flush();

  assert.equal(responseTo(env.port, "nav").result.result.method, "direct");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("empty errorText is a success", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  failLoadWith(chrome, "");

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);
  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.equal(responseTo(env.port, "nav").ok, true);
  ended(env, baseline);
});

test("the settle wait holds the answer until the error page completes", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId);
  failLoadWith(chrome, "net::ERR_CONNECTION_REFUSED");

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.finishLoad(tabId, { url: TARGET });
  await flush();

  assert.equal(responseTo(env.port, "nav").error.code, "navigate_failed");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("a tab closed during the settle wait gives unknown_tab", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId);
  failLoadWith(chrome, "net::ERR_CONNECTION_REFUSED");

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.closeTab(tabId);
  chrome.debugger.closeTarget(tabId);
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, unknownTabError(tabId));
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("a tab closed between the complete and a failed reply gives unknown_tab", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  failLoadWith(chrome, "net::ERR_CONNECTION_REFUSED");
  const gate = holdFirst(chrome.debugger, "sendCommand");

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET });
  // The session stays, so the reply still carries errorText.
  chrome.closeTab(tabId);
  await flush();
  assert.equal(answered(env, "nav"), false);

  gate.resolve();
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, unknownTabError(tabId));
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("a failed settle read keeps navigate_failed", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  failLoadWith(chrome, "net::ERR_CONNECTION_REFUSED");
  chrome.tabs.failNext("get", "hunter2");
  const reads = chrome.tabs.gets;

  await go(env, "nav", tabId, TARGET);

  const { error, cdp } = responseTo(env.port, "nav");
  assert.deepEqual(cdp, [NAVIGATE]);
  assert.equal(chrome.tabs.gets, reads + 1);
  assert.deepEqual(
    error,
    failedLoad("Chrome could not load the page: net::ERR_CONNECTION_REFUSED."),
  );
  assert.equal(JSON.stringify(error).includes("hunter2"), false);
  ended(env, baseline);
});

test("a 204 on a settled tab ends at once", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  failLoadWith(chrome, "net::ERR_ABORTED");

  await go(env, "nav", tabId, TARGET);

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, failedLoad("Chrome could not load the page: net::ERR_ABORTED."));
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("a 204 on a tab stuck in loading ends at 5 seconds with navigate_failed", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId);
  failLoadWith(chrome, "net::ERR_ABORTED");

  await go(env, "nav", tabId, TARGET);
  await tick(env, SETTLE_MS - 1);
  assert.equal(answered(env, "nav"), false);
  await tick(env, 1);

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, failedLoad("Chrome could not load the page: net::ERR_ABORTED."));
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("back right after navigate_failed still waits for its own complete", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  failLoadWith(chrome, "net::ERR_ABORTED");
  setHistory(chrome, 1, [41, 52]);

  await go(env, "nav", tabId, TARGET);
  assert.equal(responseTo(env.port, "nav").error.code, "navigate_failed");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.equal(chrome.tabs.state.get(tabId)!.status, "complete");
  ended(env, baseline);

  await go(env, "back", tabId, "back");
  assert.equal(answered(env, "back"), false);
  assert.deepEqual(sentAs(chrome, ENTRY)[0].params, { entryId: 41 });

  chrome.finishLoad(tabId, { url: ENTRY_URL, title: ENTRY_TITLE });
  await flush();

  const response = responseTo(env.port, "back");
  assert.equal(response.result.result.method, "history");
  assert.equal(response.result.page.url, ENTRY_URL);
  assert.deepEqual(response.cdp, [HISTORY, ENTRY]);
  ended(env, baseline);
});

test("a failed reply in the last 5 seconds ends as timeout at the call limit", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const replyAt = CALL_LIMIT_MS - 3_000;
  setLoading(chrome, tabId);
  failLoadWith(chrome, "net::ERR_ABORTED");
  const gate = holdFirst(chrome.debugger, "sendCommand");

  await go(env, "nav", tabId, TARGET);
  await tick(env, replyAt);
  gate.resolve();
  await flush();
  assert.equal(answered(env, "nav"), false);

  await tick(env, CALL_LIMIT_MS - replyAt);
  assert.equal(responseTo(env.port, "nav").error.code, "timeout");

  await tick(env, SETTLE_MS - (CALL_LIMIT_MS - replyAt));
  assert.equal(responseTo(env.port, "nav").error.code, "timeout");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  ended(env, baseline);
});

// --- Other endings

test("a page that never completes gives timeout at 30 seconds", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52]);
  const runs = [
    { url: TARGET, cdp: [NAVIGATE] },
    { url: "back", cdp: [HISTORY, ENTRY] },
  ];

  for (const { url, cdp } of runs) {
    await go(env, url, tabId, url);
    await tick(env, CALL_LIMIT_MS - 1);
    assert.equal(answered(env, url), false);
    await tick(env, 1);

    const response = responseTo(env.port, url);
    assert.equal(response.error.code, "timeout");
    assert.deepEqual(response.cdp, cdp);
    assert.deepEqual(tabSets(env)[CLIENT], [tabId]);
    ended(env, baseline);
  }
});

test("a tab closed during the wait returns unknown_tab at once", async (t) => {
  const { env, chrome, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52]);

  const runs = [
    { url: TARGET, cdp: [NAVIGATE] },
    { url: "back", cdp: [HISTORY, ENTRY] },
  ];

  for (const { url, cdp } of runs) {
    const tabId = await settledTab(env, `open-${url}`);
    await go(env, url, tabId, url);
    assert.equal(answered(env, url), false);

    chrome.closeTab(tabId);
    chrome.debugger.closeTarget(tabId);
    await flush();

    assert.deepEqual(responseTo(env.port, url).error, unknownTabError(tabId));
    assert.deepEqual(responseTo(env.port, url).cdp, cdp);
    await tick(env, DETACH_BATCH_MS);
    assert.deepEqual(env.port.posted.filter((frame) => frame.name === "debugger_detached"), []);
    ended(env, baseline);
  }
});

test("a tab_id outside the set returns unknown_tab and no attach is sent", async (t) => {
  const { env, chrome, baseline } = await bootNav(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const foreign = await openBlank(env, "open-other", OTHER_CLIENT);

  for (const tabId of [foreign, NEVER_TAB]) {
    const id = `nav-${tabId}`;
    await go(env, id, tabId, TARGET);

    const response = responseTo(env.port, id);
    assert.deepEqual(response.error, unknownTabError(tabId));
    assert.equal("cdp" in response, false);
    ended(env, baseline);
  }
  assert.deepEqual(chrome.debugger.logged("attach"), []);
  assert.deepEqual(chrome.debugger.logged("sendCommand"), []);
});

test("an attach failure is mapped through the session", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId); // A settle would hold the answer.
  const rows = [
    ["Host access is restricted by policy.", "policy_restricted", "organization"],
    ["Cannot attach to this target.", "not_attachable", "builtin"],
    [`Another debugger is already attached to the tab with id: ${tabId}.`, "not_attachable", "builtin"],
    ["hunter2", "cdp_error", "builtin"],
  ];

  for (const form of ["plain", "json"] as const) {
    for (const [text, code, source] of rows) {
      const id = `${form}-${code}-${text.length}`;
      chrome.debugger.failNext("attach", text, form);

      await go(env, id, tabId, TARGET);

      const response = responseTo(env.port, id);
      assert.equal(response.error.code, code, id);
      assert.equal(response.error.source, source, id);
      assert.notEqual(response.error.fix, "", id);
      if (code === "cdp_error") assert.deepEqual(response.error, refused("attach"));
      assert.equal("cdp" in response, false, id);
      assert.deepEqual(commands(chrome), [], id);
      ended(env, baseline);
    }
  }
});

test("a restricted-page text from Page.navigate gives not_attachable", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId); // A settle would hold the answer.

  for (const text of ["Cannot access a chrome:// URL", "The extensions gallery cannot be scripted."]) {
    chrome.debugger.failNext("sendCommand", text);

    await go(env, text, tabId, TARGET);

    const response = responseTo(env.port, text);
    assert.equal(response.error.code, "not_attachable");
    assert.deepEqual(response.cdp, [NAVIGATE]);
    ended(env, baseline);
  }
});

test("a refused command gives the fixed cdp_error and keeps the cdp list", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId); // A settle would hold the answer.
  setHistory(chrome, 1, [41, 52]);
  const fail = failOn(chrome);
  const rows = [
    { url: TARGET, method: NAVIGATE, cdp: [NAVIGATE] },
    { url: "back", method: HISTORY, cdp: [HISTORY] },
    { url: "back", method: ENTRY, cdp: [HISTORY, ENTRY] },
  ];

  for (const { url, method, cdp } of rows) {
    fail.method = method;

    await go(env, method, tabId, url);

    const response = responseTo(env.port, method);
    assert.deepEqual(response.error, refused(method));
    assert.deepEqual(response.cdp, cdp);
    ended(env, baseline);
  }
});

test("a detach during Page.navigate gives debugger_detached and no settle", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setLoading(chrome, tabId);
  chrome.debugger.holdCommands = true;

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.debugger.lose(tabId, "canceled_by_user");
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, detachedError(tabId));
  assert.deepEqual(response.cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("client_gone during the wait gives unknown_tab and the tab stays open", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);

  await go(env, "nav", tabId, TARGET);
  env.port.deliver(clientGone());
  await flush();
  assert.equal(answered(env, "nav"), false);

  chrome.finishLoad(tabId, { url: TARGET });
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").error, unknownTabError(tabId));
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.equal(chrome.tabs.closed.has(tabId), false);
  assert.deepEqual(chrome.tabs.removeCalls, []);
  ended(env, baseline);
});

test("a tab pulled during the wait gives unknown_tab", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const kept = await settledTab(env, "open-2");

  await go(env, "nav", tabId, TARGET);
  chrome.pullTab(tabId);
  await flush();
  chrome.finishLoad(tabId, { url: TARGET });
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").error, unknownTabError(tabId));
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.deepEqual(tabSets(env)[CLIENT], [kept]);
  ended(env, baseline);
});

test("the final read: a gone tab gives unknown_tab and a failed read gives the fixed cdp_error", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const rows = [
    { id: "gone", text: `No tab with id: ${tabId}.`, error: unknownTabError(tabId) },
    { id: "failed", text: "hunter2", error: refused("the tab read") },
  ];

  for (const { id, text, error } of rows) {
    await go(env, id, tabId, TARGET);
    failSecondRead(chrome, text);
    chrome.finishLoad(tabId, { url: TARGET });
    await flush();

    const response = responseTo(env.port, id);
    assert.deepEqual(response.error, error);
    assert.deepEqual(response.cdp, [NAVIGATE]);
    ended(env, baseline);
  }
});

test("the confirm read: a gone tab gives unknown_tab and a failed read gives the fixed cdp_error", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const rows = [
    { id: "gone", text: `No tab with id: ${tabId}.`, error: unknownTabError(tabId) },
    { id: "failed", text: "hunter2", error: refused("the page load") },
  ];

  for (const { id, text, error } of rows) {
    await go(env, id, tabId, TARGET);
    chrome.tabs.failNext("get", text);
    chrome.finishLoad(tabId, { url: TARGET });
    await flush();

    const response = responseTo(env.port, id);
    assert.deepEqual(response.error, error);
    assert.deepEqual(response.cdp, [NAVIGATE]);
    ended(env, baseline);
  }
});

test("two navigates on one tab do not overlap", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  const second = `${TARGET}?second`;

  env.port.deliver(request("one", "navigate", { tab_id: tabId, url: TARGET }));
  env.port.deliver(request("two", "navigate", { tab_id: tabId, url: second }));
  await flush();
  assert.deepEqual(commands(chrome), [NAVIGATE]);

  chrome.finishLoad(tabId, { url: TARGET });
  await flush();
  assert.equal(responseTo(env.port, "one").result.page.url, TARGET);
  assert.deepEqual(responseTo(env.port, "one").cdp, [NAVIGATE]);
  assert.deepEqual(sentAs(chrome, NAVIGATE).map((entry) => entry.params.url), [TARGET, second]);
  assert.equal(answered(env, "two"), false);

  chrome.finishLoad(tabId, { url: second });
  await flush();
  assert.equal(responseTo(env.port, "two").result.page.url, second);
  assert.deepEqual(responseTo(env.port, "two").cdp, [NAVIGATE]);
  ended(env, baseline);
});

test("no path sends Page.enable, and each sends only its own commands", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52]);

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET });
  await flush();
  assert.deepEqual(commands(chrome), [NAVIGATE]);
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);

  await go(env, "back", tabId, "back");
  chrome.finishLoad(tabId, { url: ENTRY_URL });
  await flush();
  assert.deepEqual(commands(chrome), [NAVIGATE, HISTORY, ENTRY]);
  assert.deepEqual(responseTo(env.port, "back").cdp, [HISTORY, ENTRY]);

  assert.deepEqual(chrome.debugger.forbidden, []);
  ended(env, baseline);
});

test("link_click never appears", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52]);

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET });
  await flush();
  await go(env, "back", tabId, "back");
  chrome.finishLoad(tabId, { url: ENTRY_URL });
  await flush();

  assert.equal(responseTo(env.port, "nav").result.result.method, "direct");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.equal(responseTo(env.port, "back").result.result.method, "history");
  assert.deepEqual(responseTo(env.port, "back").cdp, [HISTORY, ENTRY]);
  const fixture = readFixture("results/navigate.json");
  fixture.result.method = "link_click";
  assert.throws(() => validateResult("navigate", fixture));
  for (const file of ["nav_method.js", join("tools", "navigate.js")]) {
    assert.equal(readFileSync(join(EXT_DIR, "dist", file), "utf8").includes("link_click"), false);
  }
  ended(env, baseline);
});
