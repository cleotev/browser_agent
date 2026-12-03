// The real navigate, driven by the frames that reach the worker. The fake never moves
// a tab to `loading` on a command, so each test sets the state that it needs.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { detachedError } from "../dist/cdp_errors.js";
import { CALL_LIMIT_MS, unknownTabError } from "../dist/dispatch.js";
import { DOWNLOAD_WAIT_MS } from "../dist/downloads.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  answered,
  bootWorker,
  CLIENT,
  clientGone,
  commands,
  type Env,
  eventsNamed,
  type FakeChrome,
  finishQuiet,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  holdFirst,
  listenerCounts,
  LOAD_READS,
  openBlank,
  openPromptPage,
  readFixture,
  refused,
  request,
  responses,
  responseTo,
  retryHasNoResponse,
  sayHello,
  sayLists,
  QUIET_PAUSE_MS,
  tabSets,
  TEST_SITES,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { textsOf } from "./fake_dom.ts";
import { answer, promptOf, records, responded, siteGrant } from "./prompt_kit.ts";
import { buttons, node, rootAt, setTrees, type Shape, TREE } from "./ax_trees.ts";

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

const PATHS = [
  { url: TARGET, cdp: [NAVIGATE] },
  { url: "back", cdp: [HISTORY, ENTRY] },
];

const SETTLE_MS = 5_000;
const FAILED_FIX = "Check the url, then call navigate again. If it fails again, tell the user.";

function failedLoad(message: string) {
  return { code: "navigate_failed", message, fix: FAILED_FIX, source: "builtin" };
}

async function settledTab(env: Env, id: string): Promise<number> {
  const tabId = await openBlank(env, id);
  env.chrome.finishLoad(tabId, { url: OLD_URL, title: OLD_TITLE });
  await flush();
  return tabId;
}

// The tab starts settled, so a test proves that the old `complete` is not used. It
// starts attached too, as after an earlier call, so the lists hold only the commands
// of navigate. The first commands of an attach have their own test below.
// `sites` is the list site_always (#252); with none, bootWorker stores the sites of the M1
// and M2.1 tests.
async function bootNav(t: TestContext, { attached = true, sites }: { attached?: boolean; sites?: string[] } = {}) {
  const env = await bootWorker(t, { sites: sites === undefined ? undefined : { always: sites } });
  await sayHello(env, NAME);
  const tabId = await settledTab(env, "open");
  if (attached) {
    await env.mods.cdp.attach(CLIENT, tabId);
    env.chrome.debugger.log.length = 0;
  }
  const baseline = listenerCounts(env);
  t.after(() => ended(env, baseline));
  return { env, chrome: env.chrome, tabId, baseline };
}

function setLoading(chrome: FakeChrome, tabId: number) {
  chrome.tabs.state.set(tabId, { ...chrome.tabs.state.get(tabId)!, status: "loading" });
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

// A url, then back, each to its load: `nav` and `back` are the ids.
async function driveBoth(env: Env, tabId: number) {
  setHistory(env.chrome, 1, [41, 52]);
  await go(env, "nav", tabId, TARGET);
  await finishQuiet(env, tabId, { url: TARGET, title: TITLE });
  await go(env, "back", tabId, "back");
  await finishQuiet(env, tabId, { url: ENTRY_URL, title: ENTRY_TITLE });
}

function ended(env: Env, baseline: number[]) {
  assert.deepEqual(listenerCounts(env), baseline);
}

function ringEntry(env: Env, id: string) {
  return env.chrome.storage.session.data.call_ring.find((entry: any) => entry.id === id);
}

// --- Happy path

test("HOP navigate with only tab_id and url: the url reaches Page.navigate and the response has url, title, status, method", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);

  await go(env, "nav", tabId, TARGET);

  const [sent] = chrome.debugger.logged("sendCommand");
  assert.equal(sent.tabId, tabId);
  assert.equal(sent.method, NAVIGATE);
  assert.deepEqual(sent.params, { url: TARGET, transitionType: "typed" });

  await finishQuiet(env, tabId, { url: sent.params.url, title: TITLE });

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.result, {
    tab_id: tabId,
    page: { untrusted: true, url: TARGET, title: TITLE },
    result: { status: "complete", method: "direct" },
  });
  assert.deepEqual(response.cdp, [NAVIGATE, ...LOAD_READS]);
});

test("the old page's complete does not end the wait", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  assert.equal(chrome.tabs.state.get(tabId)!.status, "complete");

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  await finishQuiet(env, tabId, { url: TARGET, title: TITLE });

  const response = responseTo(env.port, "nav");
  assert.equal(response.result.result.status, "complete");
  assert.deepEqual(response.cdp, [NAVIGATE, ...LOAD_READS]);
});

for (const [word, entryId, side] of [
  ["back", 41, "before"],
  ["forward", 63, "after"],
] as const) {
  test(`${word} returns method history and goes to the entry ${side} currentIndex`, async (t) => {
    const { env, chrome, tabId } = await bootNav(t);
    setHistory(chrome, 1, [41, 52, 63]);

    await go(env, word, tabId, word);
    assert.equal(answered(env, word), false);
    assert.deepEqual(sentAs(chrome, ENTRY)[0].params, { entryId });

    await finishQuiet(env, tabId, { url: ENTRY_URL, title: ENTRY_TITLE });

    const response = responseTo(env.port, word);
    assert.deepEqual(response.result, {
      tab_id: tabId,
      page: { untrusted: true, url: ENTRY_URL, title: ENTRY_TITLE },
      result: { status: "complete", method: "history" },
    });
    assert.deepEqual(response.cdp, [HISTORY, ENTRY, ...LOAD_READS]);
  });
}

test("results pass the schema for direct and for history", async (t) => {
  const { env, tabId } = await bootNav(t);
  await driveBoth(env, tabId);
  validateResult("navigate", responseTo(env.port, "nav").result);
  validateResult("navigate", responseTo(env.port, "back").result);
});

test("T1 navigate keeps the tab in the agent group, the badge ON, and the call in the ring", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  const { groupId } = chrome.tabs.state.get(tabId)!;
  setHistory(chrome, 1, [41, 52]);

  await go(env, "nav", tabId, TARGET);
  await finishQuiet(env, tabId, { url: TARGET, title: TITLE });

  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE, ...LOAD_READS]);
  assert.equal(chrome.tabs.state.get(tabId)!.groupId, groupId);
  assert.equal(chrome.tabGroups.groups.get(groupId)!.title, `agent · ${NAME}`);
  assert.equal(chrome.action.text, "ON");
  assert.equal(ringEntry(env, "nav").status, "ok");
  assert.equal(ringEntry(env, "nav").site, new URL(TARGET).host);

  await go(env, "back", tabId, "back");
  assert.equal(ringEntry(env, "back").site, "");
  await finishQuiet(env, tabId, { url: ENTRY_URL, title: ENTRY_TITLE });

  assert.equal(ringEntry(env, "back").status, "ok");
  assert.equal(ringEntry(env, "back").site, new URL(ENTRY_URL).host);
  assert.deepEqual(responseTo(env.port, "back").cdp, [HISTORY, ENTRY, ...LOAD_READS]);
});

test("about:blank through navigate waits for complete", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);

  await go(env, "nav", tabId, "about:blank");
  assert.equal(answered(env, "nav"), false);

  await finishQuiet(env, tabId, { url: "about:blank", title: "" });

  const response = responseTo(env.port, "nav");
  assert.equal(response.result.page.url, "about:blank");
  assert.deepEqual(response.cdp, [NAVIGATE, ...LOAD_READS]);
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
        await finishQuiet(env, tabId);
        assert.equal(responseTo(env.port, id).result.result.method, "history", id);
        assert.deepEqual(responseTo(env.port, id).cdp, [HISTORY, ENTRY, ...LOAD_READS], id);
      }
      ended(env, baseline);
    }
  }
});

for (const word of ["back", "forward"] as const) {
  test(`${word} with no entry returns a clear bad_args and starts no navigation`, async (t) => {
    const { env, chrome, tabId } = await bootNav(t);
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
  });
}

test('a history call never gives "back" as page.url', async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  chrome.tabs.state.set(tabId, { ...chrome.tabs.state.get(tabId)!, url: "", pendingUrl: undefined });
  setHistory(chrome, 1, [41, 52]);

  await go(env, "back", tabId, "back");
  await finishQuiet(env, tabId, { url: "", title: "" });

  const { result, cdp } = responseTo(env.port, "back");
  assert.equal(result.page.url, "");
  validateResult("navigate", result);
  assert.deepEqual(cdp, [HISTORY, ENTRY, ...LOAD_READS]);
});

// --- The block lists (#253; spec 17.4, Policy files and block lists, item 9; the J5 record)

const BLOCKED_PAGE = "http://localhost:9001/m22/plain-a.html";
const BLOCKED_BY_CLIENT = "net::ERR_BLOCKED_BY_CLIENT";

function siteBlocked(source: string) {
  return {
    code: "site_blocked",
    message: `This site is blocked (source: ${source}).`,
    fix: "Do not open this site. Tell the user that it is blocked.",
    source,
  };
}

test("UC31 a blocked load of the tab during an open navigate ends that call with site_blocked and the source of the entry, not with navigate_failed", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  await sayLists(env, { block: [{ host: "localhost:9001", source: "user" }] });
  // A rule stops the redirect of the load: the error event of the tab, and the reply with its
  // error text.
  chrome.debugger.results.set(NAVIGATE, () => {
    chrome.fireBlocked(tabId, BLOCKED_PAGE);
    return { errorText: BLOCKED_BY_CLIENT };
  });

  await go(env, "nav", tabId, `http://127.0.0.1:8765/redirect?to=${encodeURIComponent(BLOCKED_PAGE)}`);

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, siteBlocked("user"));
  assert.deepEqual(response.cdp, [NAVIGATE]);
});

test("a blocked load that comes during the settle wait of the failed reply gives site_blocked", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  await sayLists(env, { block: [{ host: "localhost:9001", source: "organization" }] });
  setLoading(chrome, tabId); // The error page still loads.
  failLoadWith(chrome, BLOCKED_BY_CLIENT);

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false, "the settle wait");
  chrome.fireBlocked(tabId, BLOCKED_PAGE);
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").error, siteBlocked("organization"));
  await tick(env, SETTLE_MS); // The handler ends its wait, and nothing more goes out.
  assert.equal(responses(env.port).filter(({ id }: any) => id === "nav").length, 1);
});

test("a load that ends on a blocked site with no blocked load, as after a redirect that no rule stopped, gives site_blocked and no page", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  await sayLists(env, { block: [{ host: "localhost:9001", source: "user" }] });

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: BLOCKED_PAGE, title: "LBA plain a" });
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, siteBlocked("user"));
  assert.equal(JSON.stringify(response).includes("LBA plain a"), false);
});

test("navigate back to a blocked history entry returns site_blocked, and no move goes out", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  await sayLists(env, { block: [{ host: "entry.example", source: "user" }] });
  setHistory(chrome, 1, [41, 52]);

  await go(env, "back", tabId, "back");

  const response = await responded(env, "back");
  assert.deepEqual(response.error, siteBlocked("user"));
  assert.deepEqual(response.cdp, [HISTORY]);
  assert.deepEqual(sentAs(chrome, ENTRY), []);
});

// --- The site permission (spec 17.4, Site permission, items 1 and 2; D19, R6)

const REDIRECTED = "http://localhost:8765/m22/plain-b.html";
const REDIRECTED_TITLE = "LBA plain b";

test("HOP navigate back asks for the site of the history entry, and Page.navigateToHistoryEntry goes out only after the answer", async (t) => {
  const { env, chrome, tabId } = await bootNav(t, { sites: ["127.0.0.1:8765"] });
  setHistory(chrome, 1, [41, 52]);

  await go(env, "back-1", tabId, "back");
  const asked = await responded(env, "back-1");
  assert.deepEqual({ ...promptOf(asked), id: "id" }, { id: "id", ...siteGrant("entry.example") });
  assert.deepEqual(asked.cdp, [HISTORY]);
  assert.deepEqual(sentAs(chrome, ENTRY), []);

  await answer(env, asked.prompt.id, "allow", { choice: "once" });
  await go(env, "back-2", tabId, "back");
  // The check hashes the call off the loop, so the move can take more than one flush.
  for (let round = 0; round < 50 && sentAs(chrome, ENTRY).length === 0; round++) await flush();
  assert.deepEqual(sentAs(chrome, ENTRY).map(({ params }) => params), [{ entryId: 41 }]);
  await finishQuiet(env, tabId, { url: `${ENTRY_URL}&id=41`, title: ENTRY_TITLE });
  const ran = responseTo(env.port, "back-2");
  assert.equal(ran.result.result.method, "history");
  assert.equal(ran.grant.site, "entry.example");
});

test("R6 the result of navigate has no items and no more_cursor, also after a redirect to a site with no answer, and its header has the URL of that site", async (t) => {
  const { env, chrome, tabId } = await bootNav(t, { sites: ["127.0.0.1:8765"] });

  await go(env, "nav", tabId, TARGET);
  await finishQuiet(env, tabId, { url: REDIRECTED, title: REDIRECTED_TITLE });

  assert.deepEqual(responseTo(env.port, "nav").result, {
    tab_id: tabId,
    page: { untrusted: true, url: REDIRECTED, title: REDIRECTED_TITLE },
    result: { status: "complete", method: "direct" },
  });
});

test("R6 the result of tab_open has no items and no more_cursor, also after a redirect to a site with no answer, and its header has the URL of that site", async (t) => {
  const { env, chrome } = await bootNav(t, { sites: ["127.0.0.1:8765"] });

  env.port.deliver(request("open-url", "tab_open", { url: TARGET }));
  await flush();
  const tabId = [...chrome.tabs.state.keys()].at(-1) as number;
  await finishQuiet(env, tabId, { url: REDIRECTED, title: REDIRECTED_TITLE });

  assert.deepEqual(responseTo(env.port, "open-url").result, {
    tab_id: tabId,
    page: { untrusted: true, url: REDIRECTED, title: REDIRECTED_TITLE },
    result: {},
  });
});

// --- The declined target (#256; spec 17.4, Protected actions, items 8 and 15 (6) and (7), and
// Recorded limits, item 9; plan D33, R4). A decline on a link keeps its key in declined_targets
// (#255), and the step `protected` of the pipeline asks for the url of a navigate with that key,
// before the handler. The site of the target has an answer, so the step `site` passes first.

const DECLINED = "https://shop.example/item/7";
const DECLINED_SITES = [...TEST_SITES, "shop.example"];
const ITEM_TITLE = "LBA item";
// The fields of the prompt of a declined target and of its grant, with no id.
const DECLINED_ASK = { kind: "protected", rules: ["declined_target"], source: "builtin", site: "shop.example" };

function declineTargets(env: Env, keys = [DECLINED]) {
  env.chrome.storage.session.data.declined_targets = keys;
}

// The flushes until `count` commands of `method` are out: the step hashes the call off the loop.
async function sentCount(chrome: FakeChrome, method: string, count: number) {
  for (let round = 0; round < 50 && sentAs(chrome, method).length < count; round++) await flush();
  return sentAs(chrome, method);
}

test("HOP UC21 navigate to a declined target with a query gives declined_target with the site of the URL and sends no Page.navigate", async (t) => {
  const { env, chrome, tabId } = await bootNav(t, { sites: DECLINED_SITES });
  declineTargets(env);

  await go(env, "nav", tabId, `${DECLINED}?ref=1`);

  const asked = await responded(env, "nav");
  assert.deepEqual({ ...promptOf(asked), id: "id" }, { id: "id", ...DECLINED_ASK });
  assert.deepEqual(commands(chrome), [], "no Page.navigate and no other command: the step asks before the handler");
  assert.deepEqual(
    records(env).map(({ key, show }) => [key, show]),
    [[`protected:${DECLINED}`, { action: "navigate", target: "shop.example/item/7", target_key: DECLINED }]],
  );
  const window = await openPromptPage(env);
  const texts = textsOf(window.doc.body);
  assert.ok(texts.includes(`${NAME} wants to open shop.example/item/7.`), texts.join(" | "));
  assert.ok(texts.includes("You declined this before."), texts.join(" | "));
});

test("UC21 another path, another port, or another scheme of a declined target loads with no prompt", async (t) => {
  const { env, chrome, tabId } = await bootNav(t, { sites: DECLINED_SITES });
  declineTargets(env);

  for (const [at, url] of ["https://shop.example/item/8", "https://shop.example:8443/item/7", "http://shop.example/item/7"].entries()) {
    await go(env, `nav-${at}`, tabId, url);
    assert.deepEqual((await sentCount(chrome, NAVIGATE, at + 1)).at(-1)!.params, { url, transitionType: "typed" }, url);
    await finishQuiet(env, tabId, { url, title: ITEM_TITLE });
    const response = responseTo(env.port, `nav-${at}`);
    assert.equal(response.ok, true, `${url}: ${JSON.stringify(response.error)}`);
    assert.equal("prompt" in response, false, url);
    assert.equal(response.result.result.method, "direct", url);
  }
  assert.deepEqual(records(env), [], "no prompt");
});

test("R4 navigate to the declined target spelled https://Shop.Example./item/7 or https://shop.example/%69tem/7 gives declined_target", async (t) => {
  const { env, chrome, tabId } = await bootNav(t, { sites: DECLINED_SITES });
  declineTargets(env);

  const prompts = [];
  for (const [at, url] of ["https://Shop.Example./item/7", "https://shop.example/%69tem/7"].entries()) {
    await go(env, `nav-${at}`, tabId, url);
    prompts.push(promptOf(await responded(env, `nav-${at}`)));
  }

  for (const prompt of prompts) assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...DECLINED_ASK });
  assert.equal(prompts[1].id, prompts[0].id, "both spellings have the one key, so the second joins the open prompt");
  assert.deepEqual(records(env).map(({ key }) => key), [`protected:${DECLINED}`]);
  assert.deepEqual(commands(chrome), []);
});

test("Chain UC21 a navigate request alone to a declined target gives the protected prompt with declined_target and no load, after an allow the same request loads direct with grant declined_target, and the next navigate to it asks again", async (t) => {
  const { env, chrome, tabId } = await bootNav(t, { sites: DECLINED_SITES });
  declineTargets(env);
  const url = `${DECLINED}?ref=1`;

  // Receives: a navigate request with a url, and the entry of declined_targets that #255 wrote.
  env.port.deliver(request("nav-1", "navigate", { tab_id: tabId, url }));
  const asked = await responded(env, "nav-1");

  // Hands on: the protected prompt with declined_target, and no load.
  const prompt = promptOf(asked);
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...DECLINED_ASK });
  assert.deepEqual(sentAs(chrome, NAVIGATE), []);

  await answer(env, prompt.id, "allow");
  env.port.deliver(request("nav-2", "navigate", { tab_id: tabId, url }));

  assert.deepEqual((await sentCount(chrome, NAVIGATE, 1)).map(({ params }) => params), [{ url, transitionType: "typed" }]);
  await finishQuiet(env, tabId, { url, title: ITEM_TITLE });
  const ran = responseTo(env.port, "nav-2");
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, DECLINED_ASK);
  assert.deepEqual(ran.result, { tab_id: tabId, page: { untrusted: true, url, title: ITEM_TITLE }, result: { status: "complete", method: "direct" } });

  // D33: an allow keeps the entry, so the next navigate to the URL asks again.
  assert.deepEqual(env.chrome.storage.session.data.declined_targets, [DECLINED]);
  env.port.deliver(request("nav-3", "navigate", { tab_id: tabId, url }));
  const again = promptOf(await responded(env, "nav-3"));
  assert.deepEqual({ ...again, id: "id" }, { id: "id", ...DECLINED_ASK });
  assert.equal(sentAs(chrome, NAVIGATE).length, 1, "no second load");
});

test("navigate back to a declined history entry gets no declined check (recorded limit 9)", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  declineTargets(env, ["https://entry.example/private"]); // The declined key of each entry of setHistory.
  setHistory(chrome, 1, [41, 52]);

  await go(env, "back", tabId, "back");

  assert.deepEqual((await sentCount(chrome, ENTRY, 1)).map(({ params }) => params), [{ entryId: 41 }]);
  await finishQuiet(env, tabId, { url: `${ENTRY_URL}&id=41`, title: ENTRY_TITLE });
  const back = responseTo(env.port, "back");
  assert.equal(back.ok, true, JSON.stringify(back.error));
  assert.equal(back.result.result.method, "history");
  assert.deepEqual(records(env), [], "no prompt");

  // The same URL by navigate asks, so the entry is a declined target.
  await go(env, "nav", tabId, `${ENTRY_URL}&id=41`);
  const asked = promptOf(await responded(env, "nav"));
  assert.deepEqual([asked.rules, asked.site], [["declined_target"], "entry.example"]);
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
  const { env, chrome, tabId } = await bootNav(t);
  const heldMs = 10_000;

  setLoading(chrome, tabId);
  const gate = holdFirst(chrome.debugger, "sendCommand");
  await go(env, "nav", tabId, TARGET);
  chrome.tabs.onUpdated.fire(tabId, { status: "complete" });
  await flush();
  gate.resolve();
  await flush();
  assert.equal(answered(env, "nav"), false);

  await finishQuiet(env, tabId, { url: TARGET, title: TITLE });
  assert.equal(responseTo(env.port, "nav").result.page.url, TARGET);
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE, ...LOAD_READS]);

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
});

test("a reply with errorText after a complete still gives navigate_failed", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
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
});

test("a clean reply after a complete returns direct", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  const gate = holdFirst(chrome.debugger, "sendCommand");

  await go(env, "nav", tabId, TARGET);
  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();
  assert.equal(answered(env, "nav"), false);

  gate.resolve();
  await flush();
  await tick(env, QUIET_PAUSE_MS);

  assert.equal(responseTo(env.port, "nav").result.result.method, "direct");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE, ...LOAD_READS]);
});

test("empty errorText is a success", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  failLoadWith(chrome, "");

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);
  await finishQuiet(env, tabId, { url: TARGET, title: TITLE });

  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE, ...LOAD_READS]);
  assert.equal(responseTo(env.port, "nav").ok, true);
});

test("the settle wait holds the answer until the error page completes", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  setLoading(chrome, tabId);
  failLoadWith(chrome, "net::ERR_CONNECTION_REFUSED");

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.finishLoad(tabId, { url: TARGET });
  await flush();

  assert.equal(responseTo(env.port, "nav").error.code, "navigate_failed");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
});

test("a tab closed during the settle wait gives unknown_tab", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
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
});

test("a tab closed between the complete and a failed reply gives unknown_tab", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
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
});

test("a failed settle read keeps navigate_failed", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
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
});

// A reply with net::ERR_ABORTED can be a load that became a download, so navigate waits
// DOWNLOAD_WAIT_MS for its hold first (ruling R1, #283; downloads.test.ts has the download).
test("a 204 on a settled tab ends after the download wait", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  failLoadWith(chrome, "net::ERR_ABORTED");

  await go(env, "nav", tabId, TARGET);
  await tick(env, DOWNLOAD_WAIT_MS - 1);
  assert.equal(answered(env, "nav"), false);
  await tick(env, 1);

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, failedLoad("Chrome could not load the page: net::ERR_ABORTED."));
  assert.deepEqual(response.cdp, [NAVIGATE]);
});

test("a 204 on a tab stuck in loading ends 5 seconds after the download wait with navigate_failed", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  setLoading(chrome, tabId);
  failLoadWith(chrome, "net::ERR_ABORTED");

  await go(env, "nav", tabId, TARGET);
  await tick(env, DOWNLOAD_WAIT_MS);
  await tick(env, SETTLE_MS - 1);
  assert.equal(answered(env, "nav"), false);
  await tick(env, 1);

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, failedLoad("Chrome could not load the page: net::ERR_ABORTED."));
  assert.deepEqual(response.cdp, [NAVIGATE]);
});

test("back right after navigate_failed still waits for its own complete", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  failLoadWith(chrome, "net::ERR_ABORTED");
  setHistory(chrome, 1, [41, 52]);

  await go(env, "nav", tabId, TARGET);
  await tick(env, DOWNLOAD_WAIT_MS);
  assert.equal(responseTo(env.port, "nav").error.code, "navigate_failed");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.equal(chrome.tabs.state.get(tabId)!.status, "complete");

  await go(env, "back", tabId, "back");
  assert.equal(answered(env, "back"), false);
  assert.deepEqual(sentAs(chrome, ENTRY)[0].params, { entryId: 41 });

  await finishQuiet(env, tabId, { url: ENTRY_URL, title: ENTRY_TITLE });

  const response = responseTo(env.port, "back");
  assert.equal(response.result.result.method, "history");
  assert.equal(response.result.page.url, ENTRY_URL);
  assert.deepEqual(response.cdp, [HISTORY, ENTRY, ...LOAD_READS]);
});

test("a failed reply in the last 5 seconds ends as timeout at the call limit", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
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

  // The download wait ended within the call limit, and the settle wait after it ends here.
  await tick(env, SETTLE_MS);
  assert.equal(responseTo(env.port, "nav").error.code, "timeout");
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
});

// --- Other endings

test("a page that never completes gives timeout at 30 seconds", async (t) => {
  const { env, chrome, tabId, baseline } = await bootNav(t);
  setHistory(chrome, 1, [41, 52]);

  for (const { url, cdp } of PATHS) {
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

  for (const { url, cdp } of PATHS) {
    const tabId = await settledTab(env, `open-${url}`);
    await go(env, url, tabId, url);
    assert.equal(answered(env, url), false);

    chrome.closeTab(tabId);
    chrome.debugger.closeTarget(tabId);
    await flush();

    assert.deepEqual(responseTo(env.port, url).error, unknownTabError(tabId));
    assert.deepEqual(responseTo(env.port, url).cdp, [...FIRST_ATTACH, ...cdp]); // A new tab.
    await tick(env, env.mods.cdp.DETACH_BATCH_MS);
    assert.deepEqual(env.port.posted.filter((frame) => frame.name === "debugger_detached"), []);
    ended(env, baseline);
  }
});

// Spec 17.3, Dialogs, item 6 (#135): the router of #126 gives the answer, and the real
// handler ends at the load with no second answer.
test("a navigate that meets a beforeunload dialog gives dialog_open with the fix that names navigate", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  setLoading(chrome, tabId);
  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  const opening = { url: OLD_URL, message: "", type: "beforeunload", hasBrowserHandler: false };
  chrome.debugger.emit(tabId, "Page.javascriptDialogOpening", opening);
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, {
    code: "dialog_open",
    message: `A beforeunload dialog is open on tab ${tabId}.`,
    fix: "Call act with action dialog, then call navigate again.",
    source: "builtin",
  });
  assert.deepEqual(response.page, { untrusted: true, dialog: { type: "beforeunload", message: "" } });
  assert.deepEqual(response.cdp, [NAVIGATE]);

  // The person leaves the page.
  chrome.debugger.emit(tabId, "Page.javascriptDialogClosed", { result: true, userInput: "" });
  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();
  assert.equal(responseTo(env.port, "nav").error.code, "dialog_open");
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
  const { env, chrome, tabId, baseline } = await bootNav(t, { attached: false });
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
  const { env, chrome, tabId } = await bootNav(t);
  setLoading(chrome, tabId);
  chrome.debugger.holdCommands = true;

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.debugger.lose(tabId, "canceled_by_user");
  await flush();

  const response = responseTo(env.port, "nav");
  assert.deepEqual(response.error, detachedError(tabId));
  assert.deepEqual(response.cdp, [NAVIGATE]);
});

test("client_gone during the wait gives unknown_tab and the tab stays open", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);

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
});

test("a tab pulled during the wait gives unknown_tab", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  const kept = await settledTab(env, "open-2");

  await go(env, "nav", tabId, TARGET);
  chrome.pullTab(tabId);
  await flush();
  chrome.finishLoad(tabId, { url: TARGET });
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").error, unknownTabError(tabId));
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.deepEqual(tabSets(env)[CLIENT], [kept]);
});

for (const { read, what, arm } of [
  { read: "final", what: "the tab read", arm: failSecondRead },
  {
    read: "confirm",
    what: "the page load",
    arm: (chrome: FakeChrome, text: string) => chrome.tabs.failNext("get", text),
  },
]) {
  test(`the ${read} read: a gone tab gives unknown_tab and a failed read gives the fixed cdp_error`, async (t) => {
    const { env, chrome, tabId, baseline } = await bootNav(t);
    const rows = [
      { id: "gone", text: `No tab with id: ${tabId}.`, error: unknownTabError(tabId) },
      { id: "failed", text: "hunter2", error: refused(what) },
    ];

    for (const { id, text, error } of rows) {
      await go(env, id, tabId, TARGET);
      arm(chrome, text);
      chrome.finishLoad(tabId, { url: TARGET });
      await flush();

      const response = responseTo(env.port, id);
      assert.deepEqual(response.error, error);
      assert.deepEqual(response.cdp, [NAVIGATE]);
      ended(env, baseline);
    }
  });
}

test("two navigates on one tab do not overlap", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  const second = `${TARGET}?second`;

  env.port.deliver(request("one", "navigate", { tab_id: tabId, url: TARGET }));
  env.port.deliver(request("two", "navigate", { tab_id: tabId, url: second }));
  await flush();
  assert.deepEqual(commands(chrome), [NAVIGATE]);

  await finishQuiet(env, tabId, { url: TARGET });
  assert.equal(responseTo(env.port, "one").result.page.url, TARGET);
  assert.deepEqual(responseTo(env.port, "one").cdp, [NAVIGATE, ...LOAD_READS]);
  assert.deepEqual(sentAs(chrome, NAVIGATE).map((entry) => entry.params.url), [TARGET, second]);
  assert.equal(answered(env, "two"), false);

  await finishQuiet(env, tabId, { url: second });
  assert.equal(responseTo(env.port, "two").result.page.url, second);
  assert.deepEqual(responseTo(env.port, "two").cdp, [NAVIGATE, ...LOAD_READS]);
});

// Spec 17.3, CDP: the first call on a tab also sends Page.enable and auto-attach, and
// each later call sends only its own commands.
test("only the first call sends the commands of the attach, and each sends only its own commands", async (t) => {
  const { env, chrome, tabId } = await bootNav(t, { attached: false });
  await driveBoth(env, tabId);
  assert.deepEqual(commands(chrome), [...FIRST_ATTACH, NAVIGATE, ...LOAD_READS, HISTORY, ENTRY, ...LOAD_READS]);
  assert.deepEqual(responseTo(env.port, "nav").cdp, [...FIRST_ATTACH, NAVIGATE, ...LOAD_READS]);
  assert.deepEqual(responseTo(env.port, "back").cdp, [HISTORY, ENTRY, ...LOAD_READS]);
});

// The link_click path (#137) matches links of the stored tree only, and act.test.ts has
// its cases. With no link of the target in the stored tree, a loopback page goes direct
// with the M1 commands and the reads of the load (#257).
test("with no link of the target in the stored tree, navigate on a loopback page sends the M1 commands and the reads of the load, and the schema accepts link_click", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  assert.equal(new URL(OLD_URL).hostname, "127.0.0.1");
  await driveBoth(env, tabId);
  assert.equal(responseTo(env.port, "nav").result.result.method, "direct");
  assert.equal(responseTo(env.port, "back").result.result.method, "history");
  assert.deepEqual(commands(chrome), [NAVIGATE, ...LOAD_READS, HISTORY, ENTRY, ...LOAD_READS]);
  const fixture = readFixture("results/navigate.json");
  fixture.result.method = "link_click";
  validateResult("navigate", fixture);
});

// --- Tab close, detach, and port close orders. The daemon holds a tab-lost answer for its link
// (spec 17.1, Keep-alive and link loss), so these pin what it gets from this side.

test("a tab close with any removeInfo gives the same unknown_tab at once", async (t) => {
  const { env, chrome, baseline } = await bootNav(t);
  const infos = [
    null,
    { isWindowClosing: true },
  ];

  for (const info of infos) {
    const id = JSON.stringify(info);
    const tabId = await settledTab(env, `open-${id}`);
    await go(env, id, tabId, TARGET);
    assert.equal(answered(env, id), false);
    const seen: unknown[][] = [];
    const spy = (...args: unknown[]) => void seen.push(args);
    chrome.tabs.onRemoved.addListener(spy);

    chrome.closeTab(tabId, info);
    chrome.debugger.closeTarget(tabId);
    await flush();
    chrome.tabs.onRemoved.removeListener(spy);

    // The fake passed the value on, so that no row is the default again.
    const fired = info === null ? [tabId] : [tabId, { windowId: FIRST_WINDOW, ...info }];
    assert.deepEqual(seen, [fired]);
    assert.deepEqual(responseTo(env.port, id).error, unknownTabError(tabId));
    assert.deepEqual(responseTo(env.port, id).cdp, [...FIRST_ATTACH, NAVIGATE]); // A new tab.
    ended(env, baseline);
  }
});

test("a tab close, then a port close: the answer is out first, once", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  const old = env.port;

  await go(env, "nav", tabId, TARGET);
  chrome.closeTab(tabId);
  chrome.debugger.closeTarget(tabId);
  await flush();

  assert.deepEqual(responseTo(old, "nav").error, unknownTabError(tabId));
  assert.deepEqual(responseTo(old, "nav").cdp, [NAVIGATE]);

  old.close();
  await flush();
  // The ring and the client can differ at a quit: the daemon says no_browser for
  // the link, and this says what the extension answered about the tab.
  assert.equal(ringEntry(env, "nav").status, "error");
  assert.equal(ringEntry(env, "nav").code, "unknown_tab");

  await retryHasNoResponse(env);
  assert.equal(responseTo(old, "nav").error.code, "unknown_tab");
  assert.equal(ringEntry(env, "nav").status, "error");
});

// The daemon half of this order is lcWalkLinkLoss in test/acceptance/lifecycle_test.go.
test("a tab close and a port close in one turn post nothing, and the ring says lost", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  const old = env.port;

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.closeTab(tabId);
  chrome.debugger.closeTarget(tabId);
  old.close();
  await flush();

  assert.equal(old.posted.some((frame) => frame.id === "nav"), false);
  assert.equal(ringEntry(env, "nav").status, "lost");
  assert.equal(ringEntry(env, "nav").code, null);

  await retryHasNoResponse(env);
  assert.equal(old.posted.some((frame) => frame.id === "nav"), false);
  assert.equal(ringEntry(env, "nav").status, "lost");
});

test("with Page.navigate pending, a tab close and a debugger.lose right after give one unknown_tab", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  chrome.debugger.holdCommands = true;

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.closeTab(tabId);
  chrome.debugger.lose(tabId, "target_closed");
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").error, unknownTabError(tabId));
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);

  await tick(env, CALL_LIMIT_MS);
  assert.equal(responseTo(env.port, "nav").error.code, "unknown_tab");
  assert.deepEqual(env.port.posted.filter((frame) => frame.name === "debugger_detached"), []);
});

test("with Page.navigate pending, a detach with the tab gone gives one unknown_tab, and a later onRemoved adds nothing", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  chrome.debugger.holdCommands = true;

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.tabs.closed.add(tabId);
  chrome.debugger.closeTarget(tabId);
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").error, unknownTabError(tabId));
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);

  chrome.closeTab(tabId);
  await tick(env, CALL_LIMIT_MS);
  assert.equal(responseTo(env.port, "nav").error.code, "unknown_tab");
  assert.deepEqual(env.port.posted.filter((frame) => frame.name === "debugger_detached"), []);
  assert.deepEqual(tabSets(env), {});
});

test("with Page.navigate pending, a detach with the tab alive gives one debugger_detached", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  chrome.debugger.holdCommands = true;

  await go(env, "nav", tabId, TARGET);
  assert.equal(answered(env, "nav"), false);

  chrome.debugger.closeTarget(tabId);
  await flush();

  assert.deepEqual(responseTo(env.port, "nav").error, detachedError(tabId));
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);

  await tick(env, CALL_LIMIT_MS);
  assert.equal(responseTo(env.port, "nav").error.code, "debugger_detached");
  assert.deepEqual(tabSets(env)[CLIENT], [tabId]);
});

// --- The tree read after the load and the CAPTCHA check (#257; spec 17.4, Hand over and
// CAPTCHA, item 6; D62, A11, A28; the J9 record of #244). The Turnstile widget is a frame
// from another site, with its own session, as J9 read it.

const TURNSTILE_PAGE = "http://127.0.0.1:8765/m22/captcha-turnstile.html?key=3x00000000000000000000FF";
const TURNSTILE_FRAME = "https://challenges.cloudflare.com/cdn-cgi/challenge-platform/x";
const BADGE_PAGE = "http://127.0.0.1:8765/m22/captcha-badge.html";
const RECAPTCHA_ANCHOR = "https://www.google.com/recaptcha/api2/anchor";
const FOCUS = "Emulation.setFocusEmulationEnabled";
const FRAME_TREE = "Page.getFrameTree";
const WIDGET_SESSION = "widget-1";
// The commands of the rows navigate and CAPTCHA check of spec 18.1 for a direct navigate.
const NAVIGATE_ROW = new Set([NAVIGATE, HISTORY, ENTRY, TREE]);

const captchaEvents = (env: Env) => eventsNamed(env.port, "captcha_detected");
const stateOfTab = (env: Env, tabId: number) => env.chrome.storage.session.data.tab_safety?.[tabId]?.state ?? "agent";

// A frame of another site at `url` with its session in the frame map, and the trees of the
// top document and of that frame.
async function framed(env: Env, tabId: number, url: string, top: Shape, frame: Shape) {
  env.chrome.debugger.attachFrame(tabId, WIDGET_SESSION, { url });
  setTrees(env.chrome, { top, [WIDGET_SESSION]: frame });
  await flush();
}

test("HOP a navigate to a page with a Turnstile widget returns status complete, sends one captcha_detected with client and tab_id inside the call, and the next act returns user_has_control, with no Page.getFrameTree", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  await framed(
    env,
    tabId,
    TURNSTILE_FRAME,
    rootAt(TURNSTILE_PAGE, node("Iframe", { name: "Widget containing a Cloudflare security challenge" })),
    rootAt(TURNSTILE_FRAME, node("checkbox", { name: "Verify you are human" })),
  );

  await go(env, "nav", tabId, TURNSTILE_PAGE);
  assert.deepEqual(captchaEvents(env), [], "no check before the load");
  await finishQuiet(env, tabId, { url: TURNSTILE_PAGE, title: "LBA m22 captcha-turnstile" });

  const response = responseTo(env.port, "nav");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
  assert.deepEqual(captchaEvents(env), [{ v: PROTOCOL_VERSION, type: "event", name: "captcha_detected", client: CLIENT, tab_id: tabId }]);
  assert.equal(stateOfTab(env, tabId), "user");
  assert.equal(env.port.posted.indexOf(captchaEvents(env)[0]) < env.port.posted.indexOf(response), true, "the event goes out before the answer");
  assert.deepEqual(response.cdp.filter((method: string) => !NAVIGATE_ROW.has(method)), [], "each command is in its row of spec 18.1");
  assert.ok(response.cdp.includes(TREE));

  env.port.deliver(request("act", "act", { tab_id: tabId, action: "click", ref: "e1", quiet_ms: 0 }));
  const refused = await responded(env, "act");
  assert.equal(refused.error.code, "user_has_control");
  assert.deepEqual(sentAs(chrome, FRAME_TREE), []);
  assert.equal(captchaEvents(env).length, 1);
});

test("A11 a navigate to a page with only the reCAPTCHA badge stores its tree and starts no handover", async (t) => {
  const { env, tabId } = await bootNav(t);
  await framed(
    env,
    tabId,
    RECAPTCHA_ANCHOR,
    rootAt(BADGE_PAGE, node("StaticText", { name: "This site is protected by reCAPTCHA." }), node("IframePresentational", { name: "reCAPTCHA" })),
    rootAt(RECAPTCHA_ANCHOR, node("StaticText", { name: "reCAPTCHA" }), ...buttons("Get a new challenge", "Get an audio challenge")),
  );

  await go(env, "nav", tabId, BADGE_PAGE);
  await finishQuiet(env, tabId, { url: BADGE_PAGE, title: "LBA m22 captcha-badge" });

  assert.equal(responseTo(env.port, "nav").result.result.status, "complete");
  assert.deepEqual(captchaEvents(env), []);
  assert.equal(stateOfTab(env, tabId), "agent");
  const names = env.mods.tree.tableOf(tabId).rows.map(({ name }: { name: string }) => name);
  assert.ok(names.includes("Get a new challenge"), "the stored tree has the frame");
});

test("a direct navigate on a quiet page sends Page.navigate, then two Accessibility.getFullAXTree, and no focus emulation, and a find after it sends no command", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  setTrees(chrome, { top: rootAt(TARGET, ...buttons("Buy now", "Add")) });

  await go(env, "nav", tabId, TARGET);
  await finishQuiet(env, tabId, { url: TARGET, title: TITLE });

  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE, TREE, TREE]);
  assert.deepEqual(commands(chrome), [NAVIGATE, TREE, TREE]);
  assert.deepEqual(sentAs(chrome, FOCUS), []);

  env.port.deliver(request("find", "find", { tab_id: tabId, query: "Buy" }));
  const found = await responded(env, "find");
  assert.equal(found.ok, true, JSON.stringify(found.error));
  assert.deepEqual(found.result.page.matches.map(({ name }: { name: string }) => name), ["Buy now"]);
  assert.deepEqual(found.cdp, []);
  assert.deepEqual(commands(chrome), [NAVIGATE, TREE, TREE], "the find used the stored tree");
});

test("with quiet_ms 600 and a node count that changes on each read, the wait after the load ends at 600 ms on the fake clock", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  let count = 0;
  setTrees(chrome, { top: () => rootAt(TARGET, ...buttons(...Array.from({ length: ++count }, (_, index) => `B${index}`))) });

  env.port.deliver(request("nav", "navigate", { tab_id: tabId, url: TARGET, quiet_ms: 600 }));
  await flush();
  chrome.finishLoad(tabId, { url: TARGET, title: TITLE });
  await flush();
  await tick(env, 599);
  assert.equal(answered(env, "nav"), false, "the tree still changes");
  await tick(env, 1);

  const response = responseTo(env.port, "nav");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  // Reads at 0 and 300 ms. The limit and the next pause end at 600 ms, and no read starts
  // after the limit.
  assert.deepEqual(response.cdp, [NAVIGATE, TREE, TREE]);
  assert.equal(env.mods.tree.tableOf(tabId).rows.length, 2, "the last completed read is the stored tree");
});

test("a dialog that opens in the load ends navigate with dialog_open, sends no tree read, and starts no handover", async (t) => {
  const { env, chrome, tabId } = await bootNav(t);
  setTrees(chrome, { top: rootAt(TURNSTILE_PAGE, node("checkbox", { name: "Verify you are human" })) });
  setLoading(chrome, tabId);

  await go(env, "nav", tabId, TURNSTILE_PAGE);
  chrome.debugger.emit(tabId, "Page.javascriptDialogOpening", { url: TURNSTILE_PAGE, message: "LBA-ONLOAD-1", type: "alert", hasBrowserHandler: false });
  await flush();
  assert.equal(responseTo(env.port, "nav").error.code, "dialog_open");

  // The person answers it, and the load ends: the answered call reads nothing.
  chrome.debugger.emit(tabId, "Page.javascriptDialogClosed", { result: true, userInput: "" });
  await finishQuiet(env, tabId, { url: TURNSTILE_PAGE, title: "LBA m22 captcha-turnstile" });
  await tick(env, QUIET_PAUSE_MS);
  assert.deepEqual(responseTo(env.port, "nav").cdp, [NAVIGATE]);
  assert.deepEqual(sentAs(chrome, TREE), []);
  assert.deepEqual(captchaEvents(env), []);
  assert.equal(stateOfTab(env, tabId), "agent");
});
