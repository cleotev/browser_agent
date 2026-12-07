// network_read in the extension (#414, with the fallback of #526; spec 17.5, network_read; plan
// D20, AM11, AM32, AM46, AM47, AM63), driven by the frames and the CDP events that reach the
// worker. A stub act sends one command and answers with its own copy of the cdp list, as in
// record_gif.test.ts, so a test can link a tab before the first network_read or unlink it through
// another call. Each expected value is literal, so a dropped value fails.
//
// The reasons for the tests past the Chain test (spec 10.1, rule 7), by section:
// - "The mask and the merge": the mask and the merge in each header place and in any order, the
//   caps, and the ring (Q27, AM46). A fake that fills one place in one order passes while Chrome
//   fills another (INV J6).
// - "The enables", the frame test of #574: a frame session whose refusal comes before its detach event
//   (J4) is a timing that a scratch Chrome does not give on demand.
// - "The ends", "The site of an entry", and "The first call": the list is state that outlives a
//   call. No other test covers its ends, and the gate rows reach only Stop and a close.
// - "The site prompt": D12 for this tool.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  answered,
  AUTO_ATTACH,
  bootWorker,
  CLIENT,
  clientGone,
  commands,
  type Env,
  FIRST_ATTACH,
  flush,
  NOT_FOUND,
  refused,
  request,
  responseTo,
  restart,
  sayHello,
  type Sites,
  stepsAfter,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { OTHER_CLIENT, own } from "./prompt_kit.ts";

const TAB = 12;
const ORIGIN = "http://127.0.0.1:8765";
const URL_A = `${ORIGIN}/m4/network.html`;
const TITLE = "LBA m4 network";
const PAGE = { untrusted: true, url: URL_A, title: TITLE };
const AUTH_URL = `${ORIGIN}/auth?page=network&ev=data`;
const B_URL = "http://localhost:8766/b.html";
const B_TITLE = "LBA m4 b";
const FRAME_URL = "http://a.example/frame.html";
const ENABLE = "Network.enable";
const DISABLE = "Network.disable";
// The three buffer parameters of each Network.enable (AM46), written out so that a dropped one
// fails.
const BUFFERS = { maxTotalBufferSize: 0, maxResourceBufferSize: 0, maxPostDataSize: 0 };
const LISTENING = { listening: true };
const FOCUS = "DOM.focus";
const CLICK = { action: "click", ref: "e1" };
const ACT_RESULT = { ok: true, page_changed: false, generation: 1 };
const NO_REQUEST = {
  code: "bad_args",
  message: "No request has this id.",
  fix: "Call network_read with no id to list the requests.",
  source: "builtin",
};

// The stub act: one command, then the answer of a handler with its own cdp list.
function stubAct(env: Env) {
  env.mods.dispatch.registerTool("act", (call: any) =>
    env.mods.cdp.withCall(call, async (session: any) => {
      await session.send(call.args.tab_id, FOCUS);
      return { tab_id: call.args.tab_id, page: PAGE, result: ACT_RESULT };
    }),
  );
}

// The tab has the title of m4/network.html, as Chrome gives it after the load.
function titled(env: Env, tabId: number) {
  env.chrome.tabs.state.set(tabId, { ...env.chrome.tabs.state.get(tabId), title: TITLE });
}

// A tab of `client` on m4/network.html, with no link.
async function ownTab(env: Env, tabId: number, client = CLIENT) {
  await own(env, client, tabId, URL_A);
  titled(env, tabId);
}

// A worker with the stub act and a tab of the client on m4/network.html that no call attached.
async function bootNetwork(t: TestContext, sites?: Sites) {
  const env = await bootWorker(t, { sites });
  await sayHello(env, "hermes");
  await ownTab(env, TAB);
  stubAct(env);
  return env;
}

let sent = 0;

// The one response to one request, after the steps of the call.
async function send(env: Env, tool: string, args: object = {}, client = CLIENT) {
  const id = `req-${++sent}`;
  env.port.deliver(request(id, tool, { tab_id: TAB, ...args }, { client }));
  for (let pass = 0; pass < 20 && !answered(env, id); pass++) await flush();
  return responseTo(env.port, id);
}

const read = (env: Env, args: object = {}, client = CLIENT) => send(env, "network_read", args, client);

// An act that links the tab, as a call before the first network_read.
async function act(env: Env) {
  const acted = await send(env, "act", CLICK);
  assert.equal(acted.ok, true, JSON.stringify(acted.error));
  return acted;
}

// The result of a call that lists `requests` on the page `page`.
function listedResult(requests: object[], tabId = TAB, page: object = PAGE) {
  return { tab_id: tabId, page: { ...page, requests }, result: LISTENING };
}

// An unknown id: bad_args with the texts of spec 17.5, network_read, item 4, and no command, so the
// error response has no cdp list.
function noRequest(response: any) {
  assert.equal(response.ok, false);
  assert.deepEqual(response.error, NO_REQUEST);
  assert.equal("cdp" in response, false, "no command");
}

// A first call that succeeds: listening true and no request.
async function first(env: Env, tabId = TAB, cdp: string[] = [...FIRST_ATTACH, ENABLE], client = CLIENT) {
  const started = await read(env, { tab_id: tabId }, client);
  assert.equal(started.ok, true, JSON.stringify(started.error));
  assert.deepEqual(started.result, listedResult([], tabId));
  assert.deepEqual(started.cdp, cdp);
  return started;
}

function emit(env: Env, method: string, params: object, sessionId?: string, tabId = TAB) {
  env.chrome.debugger.emit(tabId, method, params, sessionId);
}

type SentOptions = { type?: string; frameId?: string; method?: string; headers?: object; request?: object; extra?: object };

// A Network.requestWillBeSent as Chrome 158 gives it, with fields that the entry never reads.
function willBeSent(requestId: string, url: string, options: SentOptions = {}) {
  const { type = "Fetch", frameId = "F0", method = "GET", headers = {}, request = {}, extra = {} } = options;
  return {
    requestId,
    loaderId: "L0",
    documentURL: URL_A,
    request: { url, method, headers, initialPriority: "High", referrerPolicy: "strict-origin-when-cross-origin", ...request },
    timestamp: 1,
    wallTime: 1,
    initiator: { type: "script" },
    redirectHasExtraInfo: false,
    type,
    frameId,
    hasUserGesture: false,
    ...extra,
  };
}

// A Network.responseReceived with the response fields of `response`.
function received(requestId: string, url: string, status: number, response: object = {}, type = "Fetch") {
  return {
    requestId,
    loaderId: "L0",
    timestamp: 2,
    type,
    frameId: "F0",
    hasExtraInfo: true,
    response: { url, status, statusText: "OK", headers: {}, mimeType: "application/json", ...response },
  };
}

// A Page.frameNavigated of the top session: the top frame with no parent.
function navigated(id: string, url: string, parentId?: string) {
  const parent = parentId === undefined ? {} : { parentId };
  return { frame: { id, ...parent, loaderId: `L-${id}`, url, securityOrigin: new URL(url).origin, mimeType: "text/html" }, type: "Navigation" };
}

// A request of the page: one requestWillBeSent with no response.
function fetched(env: Env, requestId: string, url = AUTH_URL, sessionId?: string) {
  emit(env, "Network.requestWillBeSent", willBeSent(requestId, url), sessionId);
}

// The page form of a GET with no response.
function entry(id: string, url = AUTH_URL, type = "Fetch", extra: object = {}) {
  return { id, method: "GET", url, type, ...extra };
}

function networkTabs(env: Env) {
  return env.chrome.storage.session.data.network_tabs;
}

function hasKey(env: Env) {
  return "network_tabs" in env.chrome.storage.session.data;
}

// The log entry of a command to the top session (no sessionId) or to a frame session.
function sentEntry(method: string, params?: object, sessionId?: string, tabId = TAB) {
  return { op: "sendCommand", tabId, ...(sessionId === undefined ? {} : { sessionId }), method, params };
}

// A deep walk of each string, key or value, through Map, Set, array, and object, which fails on
// any marker.
function scan(value: unknown, markers: readonly string[], where: string): void {
  const seen = new Set<unknown>();
  const walk = (node: unknown, path: string): void => {
    if (typeof node === "string") {
      for (const marker of markers) assert.equal(node.includes(marker), false, `${where}${path} holds ${marker}`);
      return;
    }
    if (node === null || typeof node !== "object" || seen.has(node)) return;
    seen.add(node);
    if (node instanceof Map) {
      for (const [key, item] of node) {
        walk(key, `${path}<key>`);
        walk(item, `${path}.get(${String(key)})`);
      }
      return;
    }
    if (node instanceof Set) {
      for (const item of node) walk(item, `${path}<item>`);
      return;
    }
    for (const [key, item] of Object.entries(node)) {
      walk(key, `${path}<key>`);
      walk(item, `${path}.${key}`);
    }
  };
  walk(value, "");
}

// The memory list of the tab, each frame of each port, and both storage areas.
function scanAll(env: Env, markers: readonly string[]) {
  scan(env.mods.network.listOf(TAB), markers, "listOf");
  scan(env.chrome.ports.map((port) => port.posted), markers, "port frames");
  scan(env.chrome.storage.session.data, markers, "storage.session");
  scan(env.chrome.storage.local.data, markers, "storage.local");
}

// --- Chain

test("Chain #414: the first call sends Network.enable with the three buffer parameters and returns listening true and no request, events in any order give one request, the id call gives the merged headers with *** for the four names, client_gone sends Network.disable, and the next call starts again with no old request", async (t) => {
  const env = await bootNetwork(t);

  const started = await read(env);
  assert.equal(started.ok, true, JSON.stringify(started.error));
  assert.deepEqual(started.result, { tab_id: TAB, page: { ...PAGE, requests: [] }, result: { listening: true } });
  validateResult("network_read", started.result);
  assert.deepEqual(started.cdp, [...FIRST_ATTACH, ENABLE]);
  assert.deepEqual(env.chrome.debugger.sentTo(undefined), [
    sentEntry("Page.enable"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH),
    sentEntry(ENABLE, BUFFERS),
  ]);
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT });

  // The J6 form of one request (INV J6 of 2026-12-03): the two ExtraInfo events first.
  emit(env, "Network.requestWillBeSentExtraInfo", {
    requestId: "r1",
    associatedCookies: [{ cookie: { name: "lba_m4_in", value: "lba-cookie-in", domain: "127.0.0.1", path: "/" }, blockedReasons: [] }],
    headers: { Cookie: "lba_m4_in=lba-cookie-in", Accept: "*/*" },
    connectTiming: { requestTime: 1 },
  });
  emit(env, "Network.responseReceivedExtraInfo", {
    requestId: "r1",
    blockedCookies: [],
    headers: { "Set-Cookie": "lba_session=lba-test-token; Path=/", "Content-Type": "application/json" },
    resourceIPAddressSpace: "Local",
    statusCode: 200,
    headersText: "HTTP/1.1 200 OK\r\nSet-Cookie: lba_session=lba-test-token; Path=/\r\n",
  });
  emit(env, "Network.requestWillBeSent", willBeSent("r1", AUTH_URL, { headers: { Authorization: "Bearer lba-test-token", Accept: "*/*" } }));
  emit(env, "Network.responseReceived", received("r1", AUTH_URL, 200, {
    headers: { "Content-Type": "application/json", "Set-Cookie": "lba_session=lba-test-token; Path=/" },
  }));

  const listed = await read(env, { max: 5 });
  assert.deepEqual(listed.result, listedResult([{ id: "r1", method: "GET", url: AUTH_URL, status: 200, type: "Fetch" }]));
  validateResult("network_read", listed.result);
  assert.deepEqual(listed.cdp, []);

  const headers = await read(env, { id: "r1" });
  assert.deepEqual(headers.result, {
    tab_id: TAB,
    page: {
      ...PAGE,
      headers: {
        request: [
          { name: "Cookie", value: "***" },
          { name: "Accept", value: "*/*" },
          { name: "Authorization", value: "***" },
        ],
        response: [
          { name: "Set-Cookie", value: "***" },
          { name: "Content-Type", value: "application/json" },
        ],
      },
    },
    result: { listening: true },
  });
  validateResult("network_read", headers.result);
  assert.deepEqual(headers.cdp, []);

  const from = env.chrome.debugger.log.length;
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(env.chrome.debugger.log.slice(from), [sentEntry(DISABLE), { op: "detach", tabId: TAB }]);
  assert.equal(env.mods.network.listOf(TAB), undefined);
  assert.equal(hasKey(env), false, "the key went with the list");

  await sayHello(env, "hermes");
  await ownTab(env, TAB);
  const again = await read(env);
  assert.deepEqual(again.result, listedResult([]));
  assert.deepEqual(again.cdp, [...FIRST_ATTACH, ENABLE]);
  assert.deepEqual((await read(env)).result, listedResult([]), "no old request");
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT });

  const logged = env.chrome.storage.session.data.call_ring.filter((one: any) => one.tool === "network_read");
  assert.equal(logged.length, 5);
  assert.deepEqual(
    logged.map((one: any) => ["action" in one, one.code]),
    Array(5).fill([false, null]),
    "the call log names no action for network_read (C2)",
  );
});

// --- The enables (criterion 3; INV J5)

test("AM46 J5 the first call sends Network.enable with the three parameters in the top session and in each frame session, a second call sends no command, and a frame session that attaches while the list is on gets Network.enable once through the raw path and its requests are listed", async (t) => {
  const env = await bootNetwork(t);
  await act(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();

  await first(env, TAB, [ENABLE, ENABLE]);
  assert.deepEqual(env.chrome.debugger.sentTo(undefined).filter((one) => one.method === ENABLE), [sentEntry(ENABLE, BUFFERS)]);
  assert.deepEqual(env.chrome.debugger.sentTo("s1"), [
    sentEntry("Page.enable", undefined, "s1"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH, "s1"),
    sentEntry(ENABLE, BUFFERS, "s1"),
  ]);

  const before = env.chrome.debugger.log.length;
  const second = await read(env);
  assert.deepEqual(second.result, listedResult([]));
  assert.deepEqual(second.cdp, []);
  assert.equal(env.chrome.debugger.log.length, before, "a second call sends no command");

  const inner = "http://a.example/inner.html";
  env.chrome.debugger.attachFrame(TAB, "s2", { url: inner });
  env.chrome.debugger.attachFrame(TAB, "s2", { url: inner }); // A repeated event sends nothing twice.
  await flush();
  assert.deepEqual(env.chrome.debugger.sentTo("s2"), [
    sentEntry("Page.enable", undefined, "s2"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH, "s2"),
    sentEntry(ENABLE, BUFFERS, "s2"),
  ]);
  assert.ok(env.mods.tabState.enabledIn(TAB, "s2").has(ENABLE));

  emit(env, "Network.requestWillBeSent", willBeSent("f1", "http://a.example/data", { frameId: "S2" }), "s2");
  emit(env, "Network.responseReceived", received("f1", "http://a.example/data", 204), "s2");
  const listed = await read(env);
  assert.deepEqual(listed.result, listedResult([entry("f1", "http://a.example/data", "Fetch", { status: 204 })]));
  assert.deepEqual(listed.cdp, []);
  assert.equal(env.chrome.debugger.sentTo("s2").length, 3, "the frame session got one Network.enable");
});

// The frame test of #574. Rule 7: see the file header.
test("#574 INV J4 a frame session that goes while the first call turns Network on, whose Network.enable Chrome refuses (-32001 Session with given id not found.) before any detach event, is skipped as in console_read: the call returns listening true, the list stays, and the next call lists a request", async (t) => {
  const env = await bootNetwork(t);
  await act(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  // Chrome drops the frame session while the top session turns Network on; its detach event comes after the answer.
  env.chrome.debugger.results.set(ENABLE, (target: { sessionId?: string }) => {
    if (target.sessionId === undefined) env.chrome.debugger.frames.delete("s1");
    return {};
  });

  await first(env, TAB, [ENABLE, ENABLE]);
  assert.deepEqual(env.chrome.debugger.sentTo("s1"), [
    sentEntry("Page.enable", undefined, "s1"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH, "s1"),
    sentEntry(ENABLE, BUFFERS, "s1"), // Refused: the session is gone.
  ]);
  assert.ok(env.mods.network.listOf(TAB), "the list stays");
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT });

  env.chrome.debugger.detachFrame(TAB, "s1"); // The late event.
  await flush();
  fetched(env, "r1");
  const listed = await read(env);
  assert.deepEqual(listed.result, listedResult([entry("r1")]));
  assert.deepEqual(listed.cdp, []);
});

// --- The mask and the merge (criteria 4 to 8; #526). Rule 7: see the file header.

test("D20 Q27 AM46 Authorization, Proxy-Authorization, Cookie, and Set-Cookie in any case of the name in request.headers, requestWillBeSentExtraInfo.headers, response.requestHeaders, response.headers, and responseReceivedExtraInfo.headers are *** in the id call, Cookie of the request ExtraInfo is in request, Set-Cookie of the response ExtraInfo is in response, a pair that two maps hold shows one time, and no list entry, response, or session key holds lba-test-token, a=b, or c=d", async (t) => {
  const env = await bootNetwork(t);
  await first(env);

  emit(env, "Network.requestWillBeSent", willBeSent("r1", AUTH_URL, {
    headers: { authorization: "Bearer lba-test-token", Accept: "*/*", "X-Trace": "t1" },
  }));
  emit(env, "Network.requestWillBeSentExtraInfo", {
    requestId: "r1",
    associatedCookies: [],
    headers: { Cookie: "a=b", Accept: "*/*", "PROXY-AUTHORIZATION": "Basic lba-test-token", Host: "127.0.0.1:8765" },
  });
  emit(env, "Network.responseReceived", received("r1", AUTH_URL, 200, {
    headers: { "Content-Type": "application/json", "set-cookie": "c=d" },
    requestHeaders: { COOKIE: "a=b", Accept: "*/*", Authorization: "Bearer lba-test-token", "proxy-authorization": "Basic other" },
  }));
  emit(env, "Network.responseReceivedExtraInfo", {
    requestId: "r1",
    blockedCookies: [],
    headers: { "Set-Cookie": "lba_session=lba-test-token; Path=/", "Content-Type": "application/json", "X-Cache": "miss" },
    statusCode: 200,
  });

  const headers = await read(env, { id: "r1" });
  assert.deepEqual(headers.result.page.headers, {
    request: [
      { name: "authorization", value: "***" },
      { name: "Accept", value: "*/*" },
      { name: "X-Trace", value: "t1" },
      { name: "Cookie", value: "***" },
      { name: "PROXY-AUTHORIZATION", value: "***" },
      { name: "Host", value: "127.0.0.1:8765" },
    ],
    response: [
      { name: "Content-Type", value: "application/json" },
      { name: "set-cookie", value: "***" },
      { name: "X-Cache", value: "miss" },
    ],
  });
  assert.deepEqual(headers.cdp, []);
  const listed = await read(env);
  assert.deepEqual(listed.result, listedResult([entry("r1", AUTH_URL, "Fetch", { status: 200 })]));

  scanAll(env, ["lba-test-token", "a=b", "c=d"]);
});

test("#526 J6 the unit test of both J6 places: associatedCookies[].cookie.value of requestWillBeSentExtraInfo and headersText of responseReceivedExtraInfo, with requestHeadersText, blockedCookies, exemptedCookies, redirectResponse, and postData of a fake event, are in no entry, no response, and no store", async (t) => {
  const env = await bootNetwork(t);
  await first(env);
  const postUrl = `${ORIGIN}/auth?page=network&ev=post`;
  const cookie = (name: string, value: string) => ({ name, value, domain: "127.0.0.1", path: "/", expires: -1, size: 20, httpOnly: false, secure: false, session: true, priority: "Medium" });

  emit(env, "Network.requestWillBeSent", willBeSent("r1", postUrl, {
    method: "POST",
    headers: { "Content-Type": "text/plain" },
    request: { postData: "lba-post-body", hasPostData: true, postDataEntries: [{ bytes: "lba-post-body" }] },
  }));
  // J6, the first place: the Cookie value in associatedCookies[].cookie.value.
  emit(env, "Network.requestWillBeSentExtraInfo", {
    requestId: "r1",
    associatedCookies: [{ cookie: cookie("lba_m4_in", "lba-cookie-in"), blockedReasons: [], exemptionReason: "None" }],
    headers: { Cookie: "lba_m4_in=lba-cookie-in", "Content-Type": "text/plain" },
    connectTiming: { requestTime: 1 },
    requestHeadersText: "POST /auth HTTP/1.1\r\nCookie: lba_m4_in=lba-cookie-in\r\n",
  });
  // A redirect: the same id again, with the response of the first hop.
  emit(env, "Network.requestWillBeSent", willBeSent("r1", AUTH_URL, {
    headers: { Accept: "*/*" },
    extra: {
      redirectHasExtraInfo: true,
      redirectResponse: {
        url: postUrl,
        status: 303,
        statusText: "See Other",
        headers: { "Set-Cookie": "lba_session=lba-test-token", Location: AUTH_URL },
        headersText: "HTTP/1.1 303 See Other\r\nSet-Cookie: lba_session=lba-test-token\r\n",
        requestHeaders: { Cookie: "lba_m4_in=lba-cookie-in" },
        requestHeadersText: "POST /auth HTTP/1.1\r\nCookie: lba_m4_in=lba-cookie-in\r\n",
        mimeType: "text/html",
      },
    },
  }));
  // J6, the second place: the Set-Cookie value in headersText.
  emit(env, "Network.responseReceivedExtraInfo", {
    requestId: "r1",
    blockedCookies: [{ blockedReasons: ["SameSiteStrict"], cookieLine: "lba_blocked=lba-test-token", cookie: cookie("lba_blocked", "lba-test-token") }],
    exemptedCookies: [{ exemptionReason: "UserSetting", cookieLine: "lba_ex=lba-test-token", cookie: cookie("lba_ex", "lba-test-token") }],
    headers: { "Set-Cookie": "lba_session=lba-test-token; Path=/", "Content-Type": "application/json" },
    resourceIPAddressSpace: "Local",
    statusCode: 200,
    headersText: "HTTP/1.1 200 OK\r\nSet-Cookie: lba_session=lba-test-token; Path=/\r\n",
  });
  emit(env, "Network.responseReceived", received("r1", AUTH_URL, 200, {
    headers: { "Content-Type": "application/json", "Set-Cookie": "lba_session=lba-test-token; Path=/" },
    headersText: "HTTP/1.1 200 OK\r\nSet-Cookie: lba_session=lba-test-token; Path=/\r\n",
    requestHeaders: { Cookie: "lba_m4_in=lba-cookie-in" },
    requestHeadersText: "GET /auth HTTP/1.1\r\nCookie: lba_m4_in=lba-cookie-in\r\n",
  }));

  const listed = await read(env);
  assert.deepEqual(listed.result, listedResult([entry("r1", AUTH_URL, "Fetch", { status: 200 })]));
  const headers = await read(env, { id: "r1" });
  assert.deepEqual(headers.result.page.headers, {
    request: [
      { name: "Content-Type", value: "text/plain" },
      { name: "Cookie", value: "***" },
      { name: "Accept", value: "*/*" },
    ],
    response: [
      { name: "Set-Cookie", value: "***" },
      { name: "Content-Type", value: "application/json" },
    ],
  });

  const markers = ["lba-cookie-in", "lba-test-token", "lba-post-body"];
  assert.throws(() => scan(new Map([["r1", { request: [{ value: "x lba-test-token" }] }]]), markers, "self"), "the walk reaches a value in a Map");
  scanAll(env, markers);
});

test("AM46 requestWillBeSentExtraInfo before its requestWillBeSent gives one entry with the headers of both events, and a call lists it only after its requestWillBeSent", async (t) => {
  const env = await bootNetwork(t);
  await first(env);

  emit(env, "Network.requestWillBeSentExtraInfo", { requestId: "r1", associatedCookies: [], headers: { Cookie: "a=b", "X-Extra": "1" } });
  assert.deepEqual((await read(env)).result, listedResult([]), "no method and no URL yet");
  noRequest(await read(env, { id: "r1" }));
  assert.equal(env.mods.network.listOf(TAB).entries.size, 1);

  emit(env, "Network.requestWillBeSent", willBeSent("r1", AUTH_URL, { headers: { Accept: "*/*", "X-Extra": "1" } }));
  assert.equal(env.mods.network.listOf(TAB).entries.size, 1, "one entry");
  assert.deepEqual((await read(env)).result, listedResult([entry("r1")]));
  assert.deepEqual((await read(env, { id: "r1" })).result.page.headers, {
    request: [
      { name: "Cookie", value: "***" },
      { name: "X-Extra", value: "1" },
      { name: "Accept", value: "*/*" },
    ],
    response: [],
  });
});

test("AM46 loadingFailed gives error with its errorText, its blockedReason, and canceled, cut at 200 code points, a URL and a header value of 3,000 characters are cut at 2,000, and a data: URL keeps data:text/plain", async (t) => {
  const env = await bootNetwork(t);
  await first(env);
  const failed = (requestId: string, fields: object) =>
    emit(env, "Network.loadingFailed", { requestId, timestamp: 3, type: "Fetch", ...fields });
  // 300 code points, 450 UTF-16 units: a cut by units would end in the faces.
  const long = "🙂".repeat(150) + "x".repeat(150);
  const longUrl = `${ORIGIN}/${"a".repeat(3_000)}`;

  fetched(env, "r1");
  failed("r1", { errorText: "net::ERR_BLOCKED_BY_CLIENT", canceled: false });
  fetched(env, "r2");
  failed("r2", { errorText: "net::ERR_BLOCKED_BY_RESPONSE", blockedReason: "coep-frame-resource-needs-coep-header", canceled: true });
  fetched(env, "r3");
  failed("r3", { errorText: long });
  emit(env, "Network.requestWillBeSent", willBeSent("r4", longUrl, {
    headers: { "X-Long": "v".repeat(3_000), Authorization: "w".repeat(3_000) },
  }));
  emit(env, "Network.requestWillBeSent", willBeSent("r5", "data:text/plain;base64,bGJhLWRhdGE=", { type: "Other" }));

  const listed = await read(env);
  assert.deepEqual(listed.result, listedResult([
    entry("r1", AUTH_URL, "Fetch", { error: "net::ERR_BLOCKED_BY_CLIENT" }),
    entry("r2", AUTH_URL, "Fetch", { error: "net::ERR_BLOCKED_BY_RESPONSE; blocked: coep-frame-resource-needs-coep-header; canceled" }),
    entry("r3", AUTH_URL, "Fetch", { error: "🙂".repeat(150) + "x".repeat(50) }),
    entry("r4", longUrl.slice(0, 2_000)),
    entry("r5", "data:text/plain", "Other"),
  ]));
  validateResult("network_read", listed.result);
  assert.deepEqual((await read(env, { id: "r4" })).result.page.headers, {
    request: [
      { name: "X-Long", value: "v".repeat(2_000) },
      { name: "Authorization", value: "***" },
    ],
    response: [],
  });
});

test("D20 a tab keeps the newest 200 entries, oldest out, max gives the newest max newest last with the default 20 and the bounds 1 and 100, and the id of an entry that left the ring gives bad_args with its message and fix and no command", async (t) => {
  const env = await bootNetwork(t);
  await first(env);
  const urlOf = (n: number) => `${ORIGIN}/r${n}`;
  const entries = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => entry(`r${from + i}`, urlOf(from + i)));
  for (let n = 1; n <= 200; n++) fetched(env, `r${n}`, urlOf(n));
  assert.equal(env.mods.network.listOf(TAB).entries.size, 200, "200 fit");

  assert.deepEqual((await read(env)).result, listedResult(entries(181, 200)), "the default 20");
  assert.deepEqual((await read(env, { max: 1 })).result, listedResult(entries(200, 200)));
  assert.deepEqual((await read(env, { max: 100 })).result, listedResult(entries(101, 200)));

  fetched(env, "r201", urlOf(201));
  assert.equal(env.mods.network.listOf(TAB).entries.size, 200);
  const before = env.chrome.debugger.log.length;
  noRequest(await read(env, { id: "r1" }));
  assert.equal(env.chrome.debugger.log.length, before, "no command");
  assert.equal((await read(env, { id: "r2" })).ok, true, "the oldest kept entry");
  assert.deepEqual((await read(env)).result, listedResult(entries(182, 201)));
});

test("an id that is not in the list, and an id of an entry of another top site, give No request has this id. with its fix, and no command", async (t) => {
  const env = await bootNetwork(t);
  await first(env);
  fetched(env, "r1");
  const before = env.chrome.debugger.log.length;

  noRequest(await read(env, { id: "nope" }));

  emit(env, "Page.frameNavigated", navigated("F0", B_URL));
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), url: B_URL, title: B_TITLE });
  fetched(env, "r2", "http://localhost:8766/api");
  noRequest(await read(env, { id: "r1" }));
  assert.equal((await read(env, { id: "r2" })).ok, true);
  assert.equal(env.chrome.debugger.log.length, before, "no command");
});

// --- The ends (criteria 9 to 11; AM11, AM47). Rule 7: see the file header.

// Each end, with the id of the next call and the cdp list of that call.
const ENDS: [string, (env: Env) => Promise<number>, string[]][] = [
  [
    "Stop, then Resume",
    async (env) => {
      await env.mods.stop.stop();
      await env.mods.stop.resume();
      await flush();
      return TAB;
    },
    [...FIRST_ATTACH, ENABLE],
  ],
  [
    "a Cancel on the debugger bar",
    async (env) => {
      env.chrome.debugger.cancel();
      await tick(env, env.mods.cdp.DETACH_BATCH_MS);
      return TAB;
    },
    [...FIRST_ATTACH, ENABLE],
  ],
  [
    "a detach by Chrome (target_closed of a live tab)",
    async (env) => {
      env.chrome.debugger.closeTarget(TAB);
      await tick(env, env.mods.cdp.DETACH_BATCH_MS);
      return TAB;
    },
    [...FIRST_ATTACH, ENABLE],
  ],
  [
    "a replace, with the next call on the new id",
    async (env) => {
      const added = env.chrome.discardTab(TAB);
      await flush();
      return added;
    },
    [...FIRST_ATTACH, ENABLE],
  ],
  [
    "a port loss with the worker memory kept",
    async (env) => {
      env.port.close(NOT_FOUND);
      await flush();
      await tick(env, env.mods.native.RETRY_DELAY_MS); // A new port.
      return TAB;
    },
    [...FIRST_ATTACH, ENABLE],
  ],
  [
    "a worker restart (the teardown worker_start)",
    async (env) => {
      assert.deepEqual(networkTabs(env), { [TAB]: CLIENT }, "the stopped worker left the key");
      await restart(env);
      return TAB;
    },
    [...FIRST_ATTACH, ENABLE],
  ],
  [
    "a retry unlink by another call",
    async (env) => {
      env.chrome.debugger.attached.delete(TAB);
      const acted = await act(env);
      assert.deepEqual(acted.cdp, [FOCUS, ...FIRST_ATTACH], "the act retried on a new link");
      return TAB;
    },
    [ENABLE],
  ],
];

for (const [name, end, cdp] of ENDS) {
  test(`AM47 AM11 ${name} ends the list and its network_tabs entry with no Network.disable, and the next network_read sends Network.enable and returns listening true with no old request`, async (t) => {
    const env = await bootNetwork(t);
    await first(env);
    fetched(env, "r1");
    assert.deepEqual((await read(env)).result, listedResult([entry("r1")]));

    const next = await end(env);

    assert.equal(env.mods.network.listOf(TAB), undefined);
    assert.equal(env.mods.network.listOf(next), undefined);
    assert.equal(hasKey(env), false, "the key went with the list");
    await sayHello(env, "hermes");
    await ownTab(env, next);
    const again = await read(env, { tab_id: next });
    assert.equal(again.ok, true, JSON.stringify(again.error));
    assert.deepEqual(again.result, listedResult([], next));
    assert.deepEqual(again.cdp, cdp);
    assert.deepEqual(networkTabs(env), { [next]: CLIENT });
    assert.deepEqual((await read(env, { tab_id: next })).result, listedResult([], next), "no old request");
    assert.equal(commands(env.chrome).includes(DISABLE), false, "no Network.disable");
  });
}

test("AM47 a tab close ends the list and its network_tabs entry with no command to the closed id", async (t) => {
  const env = await bootNetwork(t);
  await first(env);
  fetched(env, "r1");
  const from = env.chrome.debugger.log.length;

  env.chrome.closeTab(TAB);
  await flush();

  assert.equal(env.mods.network.listOf(TAB), undefined);
  assert.equal(hasKey(env), false);
  assert.deepEqual(env.chrome.debugger.log.slice(from), [], "no command and no detach");
});

test("AM32 client_gone sends Network.disable through domainOff in each session of each tab of that client only, before the detach of dropClient, also when a frame session is gone (J4), and the list of another client stays", async (t) => {
  const env = await bootNetwork(t);
  const second = 13;
  const other = 14;
  await sayHello(env, "codex", OTHER_CLIENT);
  await ownTab(env, second);
  await ownTab(env, other, OTHER_CLIENT);
  await act(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  await first(env, TAB, [ENABLE, ENABLE]);
  await first(env, second);
  await first(env, other, [...FIRST_ATTACH, ENABLE], OTHER_CLIENT);
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT, [second]: CLIENT, [other]: OTHER_CLIENT });
  env.chrome.debugger.frames.delete("s1"); // Chrome dropped the frame session, and no event said so (J4).
  const from = env.chrome.debugger.log.length;

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(env.chrome.debugger.log.slice(from), [
    sentEntry(DISABLE),
    sentEntry(DISABLE, undefined, "s1"),
    sentEntry(DISABLE, undefined, undefined, second),
    { op: "detach", tabId: TAB },
    { op: "detach", tabId: second },
  ]);
  assert.deepEqual(stepsAfter(env, from), [DISABLE, DISABLE, DISABLE, "detach", "detach"]);
  assert.equal(env.mods.network.listOf(TAB), undefined);
  assert.equal(env.mods.network.listOf(second), undefined);
  assert.ok(env.mods.network.listOf(other), "the list of the other client stays");
  assert.deepEqual(networkTabs(env), { [other]: OTHER_CLIENT });
});

test("AM32 a dropTab of an open tab with a list sends Network.disable in each session and ends the list and its key, and the next call turns Network on again in each session", async (t) => {
  const env = await bootNetwork(t);
  await act(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  await first(env, TAB, [ENABLE, ENABLE]);
  fetched(env, "r1");
  const from = env.chrome.debugger.log.length;

  await env.mods.groupLost.dropTab(TAB);
  await flush();

  assert.deepEqual(env.chrome.debugger.log.slice(from), [sentEntry(DISABLE), sentEntry(DISABLE, undefined, "s1")]);
  assert.equal(env.mods.network.listOf(TAB), undefined);
  assert.equal(hasKey(env), false);

  await ownTab(env, TAB);
  const again = await read(env);
  assert.deepEqual(again.result, listedResult([]));
  assert.deepEqual(again.cdp, [ENABLE, ENABLE]);
  assert.deepEqual(env.chrome.debugger.log.slice(from + 2), [sentEntry(ENABLE, BUFFERS), sentEntry(ENABLE, BUFFERS, "s1")]);
  assert.deepEqual((await read(env)).result, listedResult([]), "no old request");
});

// --- The site of an entry and the absent lists (criteria 12 and 13; AM47, AM63)

test("AM63 AM47 a list started on a page that committed before the attach lists a fetch of that page, a child frame's Document request takes the site of the list, the Document request of B and its redirect show only on B, and after a history move back to A only the entries of A show", async (t) => {
  const env = await bootNetwork(t);
  await first(env); // No Page.frameNavigated since the attach: the top frame is not known yet.
  assert.equal(env.mods.tabState.stateOf(TAB).topFrameId, undefined);

  fetched(env, "r1");
  emit(env, "Page.frameNavigated", navigated("F1", "http://a.example/inner", "F0"));
  emit(env, "Network.requestWillBeSent", willBeSent("child", "http://a.example/inner", { type: "Document", frameId: "F1" }));
  emit(env, "Network.requestWillBeSent", willBeSent("nav1", "http://a.example/go", { type: "Document" }));
  emit(env, "Network.requestWillBeSent", willBeSent("nav1", B_URL, {
    type: "Document",
    extra: { redirectResponse: { url: "http://a.example/go", status: 302, statusText: "Found", headers: { Location: B_URL } } },
  }));
  emit(env, "Page.frameNavigated", navigated("F0", B_URL));
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), url: B_URL, title: B_TITLE });
  fetched(env, "r2", "http://localhost:8766/api");

  const onB = await read(env);
  assert.deepEqual(onB.result, listedResult([entry("nav1", B_URL, "Document"), entry("r2", "http://localhost:8766/api")], TAB, { untrusted: true, url: B_URL, title: B_TITLE }));
  assert.deepEqual(onB.cdp, []);

  // A history move back to A: the Document request of the top frame, then its commit.
  emit(env, "Network.requestWillBeSent", willBeSent("nav2", URL_A, { type: "Document" }));
  emit(env, "Page.frameNavigated", navigated("F0", URL_A));
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), url: URL_A, title: TITLE });

  const onA = await read(env);
  assert.deepEqual(onA.result, listedResult([entry("r1"), entry("child", "http://a.example/inner", "Document"), entry("nav2", URL_A, "Document")]));
  assert.deepEqual(onA.cdp, []);
});

test("AM63 the first Network.enable gets not attached one time: the retry unlink ends the list, the handler writes it again on the new link, network_tabs holds the tab, and a request after it is listed by the next call", async (t) => {
  const env = await bootNetwork(t);
  await act(env);
  env.chrome.debugger.attached.delete(TAB); // The first Network.enable then gets "not attached".

  const started = await read(env);
  assert.equal(started.ok, true, JSON.stringify(started.error));
  assert.deepEqual(started.result, listedResult([]));
  assert.deepEqual(started.cdp, [ENABLE, ...FIRST_ATTACH]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("attach"), [TAB, TAB]);
  await flush();
  assert.ok(env.mods.network.listOf(TAB), "the list is back");
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT });

  fetched(env, "r1");
  const listed = await read(env);
  assert.deepEqual(listed.result, listedResult([entry("r1")]));
  assert.deepEqual(listed.cdp, []);
});

test("AM47 while the tab is in state user an event makes no entry, an entry from before gets its response, and after the handover an event makes an entry", async (t) => {
  const env = await bootNetwork(t);
  await first(env);
  fetched(env, "r1");

  await env.mods.tabSafety.setState(TAB, "user");
  await flush();
  assert.equal(env.mods.tabSafety.isUserTab(TAB), true);
  fetched(env, "r2");
  emit(env, "Network.responseReceived", received("r2", AUTH_URL, 200));
  emit(env, "Network.responseReceived", received("r1", AUTH_URL, 201));
  assert.deepEqual([...env.mods.network.listOf(TAB).entries.keys()], ["r1"]);
  assert.deepEqual((await read(env)).result, listedResult([entry("r1", AUTH_URL, "Fetch", { status: 201 })]));

  await env.mods.tabSafety.setState(TAB, "agent");
  await flush();
  assert.equal(env.mods.tabSafety.isUserTab(TAB), false);
  fetched(env, "r3");
  assert.deepEqual((await read(env)).result, listedResult([entry("r1", AUTH_URL, "Fetch", { status: 201 }), entry("r3")]));
});

test("AM47 a list of client a is absent for a call of client b on the same tab, which starts a new list with network_tabs b", async (t) => {
  const env = await bootNetwork(t);
  await sayHello(env, "codex", OTHER_CLIENT);
  await first(env);
  fetched(env, "r1");

  await env.mods.store.removeTab(TAB); // No hook: the list of CLIENT stays.
  await ownTab(env, TAB, OTHER_CLIENT);
  assert.equal(env.mods.network.listOf(TAB).client, CLIENT);
  // Network stays on in the session of the link, so the enable of b sends no second one (18.1,
  // rule 3).
  await first(env, TAB, [], OTHER_CLIENT);
  assert.equal(env.mods.network.listOf(TAB).client, OTHER_CLIENT);
  assert.deepEqual(networkTabs(env), { [TAB]: OTHER_CLIENT });
  assert.deepEqual((await read(env, {}, OTHER_CLIENT)).result, listedResult([]), "no request of a");
  noRequest(await read(env, { id: "r1" }, OTHER_CLIENT));

  fetched(env, "r2");
  assert.deepEqual((await read(env, {}, OTHER_CLIENT)).result, listedResult([entry("r2")]));
});

// --- The first call: a Stop or a throw during it, and a held reply (criterion 14; design point 5)

test("AM47 Stop while the reply of the first Network.enable is pending leaves no list and no network_tabs entry, the end of the wait writes nothing, and a send that throws leaves none", async (t) => {
  const env = await bootNetwork(t);
  env.chrome.debugger.holdMethods.add(ENABLE);
  env.port.deliver(request("held", "network_read", { tab_id: TAB }));
  await flush();
  assert.equal(answered(env, "held"), false, "the enable waits");
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT }, "the key went before the first command");
  assert.deepEqual(commands(env.chrome), [...FIRST_ATTACH, ENABLE]);

  await env.mods.stop.stop();
  await flush();

  const stopped = responseTo(env.port, "held");
  assert.equal(stopped.error.code, "stopped");
  assert.deepEqual(stopped.cdp, [...FIRST_ATTACH, ENABLE]);
  assert.equal(env.mods.network.listOf(TAB), undefined);
  assert.equal(hasKey(env), false);
  const writes = env.chrome.storage.session.writes;
  await tick(env, env.mods.network.NETWORK_WAIT_MS);
  assert.equal(env.mods.network.listOf(TAB), undefined);
  assert.equal(hasKey(env), false);
  assert.equal(env.chrome.storage.session.writes, writes, "the end of the wait writes nothing");
  assert.equal(commands(env.chrome).includes(DISABLE), false);

  await env.mods.stop.resume();
  env.chrome.debugger.holdMethods.delete(ENABLE);
  env.chrome.debugger.failMethod(ENABLE, "Internal error");
  const failed = await read(env);
  assert.equal(failed.ok, false);
  assert.deepEqual(failed.error, refused(ENABLE));
  assert.deepEqual(failed.cdp, [...FIRST_ATTACH, ENABLE]);
  assert.equal(env.mods.network.listOf(TAB), undefined);
  assert.equal(hasKey(env), false);
});

test("#414 a held reply of the first Network.enable ends the wait after NETWORK_WAIT_MS and not the call: listening true with Network.enable on its list, the list stays, a late success turns Network on in each frame session once, and a late failure ends the list and its key", async (t) => {
  const env = await bootNetwork(t);
  await act(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  const held = Promise.withResolvers<object>();
  env.chrome.debugger.results.set(ENABLE, () => held.promise); // As Chrome holds it during a load.
  env.port.deliver(request("held", "network_read", { tab_id: TAB }));
  await flush();
  assert.equal(answered(env, "held"), false, "the enable waits");

  await tick(env, env.mods.network.NETWORK_WAIT_MS);
  const started = responseTo(env.port, "held");
  assert.equal(started.ok, true, JSON.stringify(started.error));
  assert.deepEqual(started.result, listedResult([]));
  assert.deepEqual(started.cdp, [ENABLE]);
  const list = env.mods.network.listOf(TAB);
  assert.ok(list, "the list stays");
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT });
  assert.equal(env.chrome.debugger.sentTo("s1").some((one) => one.method === ENABLE), false, "the frames wait for the top reply");

  // The late success: the frame session gets its enable through the raw path, once.
  held.resolve({});
  await flush();
  assert.deepEqual(env.chrome.debugger.sentTo("s1").filter((one) => one.method === ENABLE), [sentEntry(ENABLE, BUFFERS, "s1")]);
  await tick(env, env.mods.dispatch.CALL_LIMIT_MS);
  assert.equal(responseTo(env.port, "held").ok, true, "one response, and no timeout at the limit");
  assert.equal(env.mods.network.listOf(TAB), list);
  fetched(env, "r1");
  const listed = await read(env);
  assert.deepEqual(listed.result, listedResult([entry("r1")]));
  assert.deepEqual(listed.cdp, [], "Network is on in each session");

  // The late failure, on a second tab with no link.
  const second = 13;
  await ownTab(env, second);
  const failing = Promise.withResolvers<object>();
  env.chrome.debugger.results.set(ENABLE, () => failing.promise);
  env.port.deliver(request("late", "network_read", { tab_id: second }));
  await flush();
  await tick(env, env.mods.network.NETWORK_WAIT_MS);
  const late = responseTo(env.port, "late");
  assert.deepEqual(late.result, listedResult([], second));
  assert.deepEqual(late.cdp, [...FIRST_ATTACH, ENABLE]);
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT, [second]: CLIENT });

  failing.reject(new Error("Internal error"));
  await flush();
  assert.equal(env.mods.network.listOf(second), undefined, "a late failure ends the list");
  assert.deepEqual(networkTabs(env), { [TAB]: CLIENT }, "and its key, and only its own");
  assert.equal(env.mods.network.listOf(TAB), list);
});

// --- The site prompt (criterion 17; D12). Rule 7: see the file header.

test("D12 network_read on a site with no saved answer opens the site prompt with no handler and no command", async (t) => {
  const env = await bootNetwork(t, {});
  env.port.deliver(request("asks", "network_read", { tab_id: TAB }));
  await flush();

  const asked = responseTo(env.port, "asks");
  assert.equal(asked.ok, false);
  assert.deepEqual([asked.prompt.kind, asked.prompt.site], ["site", "127.0.0.1:8765"]);
  assert.equal(env.mods.network.listOf(TAB), undefined, "no handler ran");
  assert.equal(hasKey(env), false);
  assert.deepEqual(commands(env.chrome), []);
});
