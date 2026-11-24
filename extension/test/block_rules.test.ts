// The session rules of the block lists and the blocked load (#253, #284; spec 17.4, Policy files
// and block lists, item 9 (2); plan D45, R4; the J5 record of #244). The rule forms are a unit
// of block_rules.ts. The rebuilds run in the worker on the fake declarativeNetRequest, which
// keeps its rules through a worker restart as Chrome keeps session rules.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { rulePath, rulesOf } from "../dist/block_rules.js";
import {
  bootWorker,
  CLIENT,
  type Env,
  errorsLogged,
  FIRST_WINDOW,
  fakeChrome,
  flush,
  NO_GROUP,
  openBlank,
  request,
  responseTo,
  answered,
  restart,
  sayHello,
  sayLists,
} from "./fake_chrome.ts";
import { send } from "./prompt_kit.ts";

const TABS = [5, 7];
const PERSON_TAB = 77;
const MAIN = { resourceTypes: ["main_frame"], tabIds: TABS };

const entry = (host: string, source = "user", path?: string) => ({ host, source, ...(path === undefined ? {} : { path }) });

function blocked(source: string) {
  return {
    code: "site_blocked",
    message: `This site is blocked (source: ${source}).`,
    fix: "Do not open this site. Tell the user that it is blocked.",
    source,
  };
}

// The conditions of the rules, with the parts that each rule has checked once.
function conditions(rules: any[], tabIds = TABS) {
  return rules.map(({ id, priority, action, condition }, index) => {
    assert.equal(id, index + 1);
    assert.equal(priority, 1);
    assert.deepEqual(action, { type: "block" });
    const { resourceTypes, tabIds: tabs, ...rest } = condition;
    assert.deepEqual({ resourceTypes, tabIds: tabs }, { ...MAIN, tabIds });
    return rest;
  });
}

const stored = (env: Env) => env.chrome.declarativeNetRequest.rules;

// --- The rule forms (#284)

test("#284 an entry localhost:8080/admin gives a rule for localhost:8080/admin and one for localhost.:8080/admin, each with main_frame and the agent tab ids", () => {
  const rules = rulesOf([entry("localhost:8080", "user", "/admin")], TABS);

  assert.deepEqual(conditions(rules), [
    { urlFilter: "||localhost:8080/admin", isUrlFilterCaseSensitive: true },
    { urlFilter: "||localhost.:8080/admin", isUrlFilterCaseSensitive: true },
  ]);
});

test("#284 a host-only entry gives a requestDomains rule, which holds the host with a dot at its end (J5), and all host-only entries share it", () => {
  const rules = rulesOf([entry("blocked.example"), entry("localhost", "organization"), entry("blocked.example", "organization")], TABS);

  assert.deepEqual(conditions(rules), [{ requestDomains: ["blocked.example", "localhost"] }]);
});

test("#284 R4 a rule with a Block path is case sensitive, and a rule with a host or a port only keeps the default", () => {
  const rules = rulesOf([entry("localhost:8080"), entry("127.0.0.1:8765", "user", "/m22/Admin")], TABS);

  assert.deepEqual(conditions(rules), [
    { urlFilter: "||localhost:8080/" },
    { urlFilter: "||localhost.:8080/" },
    { urlFilter: "||127.0.0.1:8765/m22/Admin", isUrlFilterCaseSensitive: true },
  ]);
});

test("an entry with a path and no port gets the default port and any port, each with the form with a dot", () => {
  const rules = rulesOf([entry("example.com", "user", "/admin")], TABS);

  assert.deepEqual(conditions(rules).map(({ urlFilter }) => urlFilter), [
    "||example.com/admin",
    "||example.com:*/admin",
    "||example.com./admin",
    "||example.com.:*/admin",
  ]);
});

test("an IP host has no form with a dot", () => {
  const rules = rulesOf([entry("127.0.0.1:8765"), entry("[::1]:8080", "user", "/m22")], TABS);

  assert.deepEqual(conditions(rules), [
    { urlFilter: "||127.0.0.1:8765/" },
    { urlFilter: "||[::1]:8080/m22", isUrlFilterCaseSensitive: true },
  ]);
});

test("with no agent tab there is no rule, and with no entry there is no rule", () => {
  assert.deepEqual(rulesOf([entry("blocked.example")], []), []);
  assert.deepEqual(rulesOf([], TABS), []);
});

test("a rule path has the form of a request URL and no pattern character: unreserved escapes decoded, a cut at another escape or an unsafe character", () => {
  const paths: [string, string][] = [
    ["/m22/admin", "/m22/admin"],
    ["/%61dmin", "/admin"],
    ["/a%7e", "/a~"],
    ["/caf%c3%a9", "/caf"], // A request can write its hex in either case.
    ["/caf%C3%A9", "/caf"],
    ["/a%2fb", "/a"],
    ["/a/../b", "/b"],
    ["/a/./b", "/a/b"],
    ['/a"b', "/a"], // The URL parser writes %22.
    ["/a^b", "/a"],
    ["/a|b", "/a"],
    ["/a[b]", "/a"],
    ["/a%zz", "/a"],
    ["/", "/"],
  ];
  for (const [path, form] of paths) assert.equal(rulePath(path), form, path);
});

// --- The rebuilds in the worker

test("after a tab joins an agent set the session rules block main_frame for its id and each list host, a tab of the person is in no rule, and after the tab leaves no rule names it", async (t) => {
  const env = await bootWorker(t);
  env.chrome.tabs.state.set(PERSON_TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: "https://blocked.example/" });
  await sayLists(env, { block: [entry("blocked.example"), entry("localhost:8080"), entry("example.com", "user", "/admin")] });
  assert.deepEqual(stored(env), [], "no agent tab, no rule");

  const tab = await openBlank(env, "open");
  await flush();

  const found = conditions(stored(env), [tab]);
  assert.deepEqual(found[0], { requestDomains: ["passwords.google.com", "blocked.example"] });
  assert.deepEqual(found.slice(1).map(({ urlFilter }) => urlFilter), [
    "||localhost:8080/",
    "||localhost.:8080/",
    "||example.com/admin",
    "||example.com:*/admin",
    "||example.com./admin",
    "||example.com.:*/admin",
  ]);
  assert.equal(stored(env).some(({ condition }: any) => condition.tabIds.includes(PERSON_TAB)), false);

  assert.equal((await send(env, "tab_close", { tab_id: tab })).ok, true);
  await flush();
  assert.deepEqual(stored(env), []);
});

test("a tab_open writes the rules once: the rebuild of the tab_sets change and its own find the same rules", async (t) => {
  const env = await bootWorker(t);
  await sayLists(env, { block: [entry("blocked.example")] });
  assert.deepEqual(env.chrome.declarativeNetRequest.updates, [], "no tab and no old rule write nothing");

  await openBlank(env, "open");
  await flush();

  assert.equal(env.chrome.declarativeNetRequest.updates.length, 1);
});

test("the rules hold each tab of each client, and a list change writes them again", async (t) => {
  const env = await bootWorker(t);
  await sayHello(env, "hermes");
  await sayHello(env, "codex", "777");
  const first = await openBlank(env, "one");
  const second = await openBlank(env, "two", "777");
  await flush();
  assert.deepEqual(conditions(stored(env), [first, second]), [{ requestDomains: ["passwords.google.com"] }]);

  await sayLists(env, { block: [entry("later.example")] }, "777", "codex");

  assert.deepEqual(conditions(stored(env), [first, second]), [{ requestDomains: ["passwords.google.com", "later.example"] }]);
});

test("a worker start with stale session rules and no agent tab leaves no rule", async (t) => {
  const chrome = fakeChrome();
  const stale = { id: 9, priority: 1, action: { type: "block" }, condition: { requestDomains: ["old.example"], resourceTypes: ["main_frame"], tabIds: [41] } };
  chrome.declarativeNetRequest.rules = [stale];

  const env = await bootWorker(t, { chrome });

  assert.deepEqual(stored(env), []);
  assert.deepEqual(env.chrome.declarativeNetRequest.updates.at(-1), { removeRuleIds: [9], addRules: [] });
});

test("a worker restart drops the rules of the tabs of the stopped worker", async (t) => {
  const env = await bootWorker(t);
  await sayLists(env, { block: [entry("blocked.example")] });
  await openBlank(env, "open");
  await flush();
  assert.equal(stored(env).length, 1);

  await restart(env);

  assert.deepEqual(stored(env), []);
});

test("a fake updateSessionRules that fails one time is logged, and the next rebuild writes each entry", async (t) => {
  const env = await bootWorker(t);
  await sayHello(env, "hermes");
  const first = await openBlank(env, "one");
  await flush();
  const before = structuredClone(stored(env));
  env.chrome.declarativeNetRequest.failUpdates = 1;

  await sayLists(env, { block: [entry("a.example"), entry("localhost:8080", "user", "/x")] });

  assert.deepEqual(errorsLogged().map((error: Error) => error.message), ["updateSessionRules failed"]);
  assert.deepEqual(stored(env), before, "Chrome changed no rule");

  const second = await openBlank(env, "two");
  await flush();

  assert.deepEqual(conditions(stored(env), [first, second]), [
    { requestDomains: ["passwords.google.com", "a.example"] },
    { urlFilter: "||localhost:8080/x", isUrlFilterCaseSensitive: true },
    { urlFilter: "||localhost.:8080/x", isUrlFilterCaseSensitive: true },
  ]);
});

test("a hello with the hosts BÜCHER.example and example.com gives rules with ASCII hosts only, and the update succeeds", async (t) => {
  const env = await bootWorker(t);
  await sayLists(env, { block: [entry("BÜCHER.example"), entry("example.com"), entry("a b")] });
  const tab = await openBlank(env, "open");
  await flush();

  assert.deepEqual(conditions(stored(env), [tab]), [{ requestDomains: ["passwords.google.com", "xn--bcher-kva.example", "example.com"] }]);
  assert.deepEqual(errorsLogged(), []);
});

test("an entry of setCategoryBlocks with the source organization gets a rule", async (t) => {
  const env = await bootWorker(t);
  await sayHello(env, "hermes");
  const tab = await openBlank(env, "open");
  await flush();

  env.mods.lists.setCategoryBlocks([{ host: "mybank.example", source: "organization" }]);
  await flush();

  assert.deepEqual(conditions(stored(env), [tab]), [{ requestDomains: ["passwords.google.com", "mybank.example"] }]);
  assert.equal(env.mods.lists.blockOf("https://login.mybank.example/"), "organization");
});

test("the rules past the limit of Chrome go, and the write logs it", async (t) => {
  const env = await bootWorker(t);
  env.chrome.declarativeNetRequest.MAX_NUMBER_OF_SESSION_RULES = 3;
  await sayLists(env, { block: [entry("a.example", "user", "/x"), entry("b.example:81")] });
  await openBlank(env, "open");
  await flush();

  assert.equal(stored(env).length, 3);
  assert.deepEqual(new Set(errorsLogged()), new Set(["the block lists give 7 session rules, and Chrome takes 3"]));
});

// --- The blocked load (J5: webNavigation.onErrorOccurred with net::ERR_BLOCKED_BY_CLIENT)

// A worker whose act and wait_for wait until the test ends them, and whose navigate answers at
// once, on an agent tab of CLIENT after a hello with one block entry.
async function bootHeld(t: TestContext) {
  const held: (() => void)[] = [];
  const hold = () => new Promise((resolve) => held.push(() => resolve({ result: {} })));
  const env = await bootWorker(t, {
    after: ({ dispatch }) => {
      dispatch.registerTool("act", hold);
      dispatch.registerTool("wait_for", hold);
      dispatch.registerTool("navigate", async () => ({ result: { ran: true } }));
    },
  });
  await sayLists(env, { block: [entry("localhost:9001", "organization")] });
  const tab = await openBlank(env, "open");
  env.chrome.tabs.state.set(tab, { ...env.chrome.tabs.state.get(tab)!, url: "http://127.0.0.1:8765/m22/redirect.html" });
  t.after(() => {
    for (const end of held) end();
  });
  return { env, tab };
}

const ALLOWED = "http://127.0.0.1:8765/m22/redirect.html";

test("a blocked load of the top frame ends each open act and wait_for of the tab with site_blocked and the source of the entry", async (t) => {
  const { env, tab } = await bootHeld(t);
  env.port.deliver(request("act", "act", { tab_id: tab, action: "click", ref: "e1" }));
  await flush();

  env.chrome.fireBlocked(tab, "http://localhost:9001/m22/plain-a.html");
  await flush();
  assert.deepEqual(responseTo(env.port, "act").error, blocked("organization"));

  // The tab is on an allowed page again, so a wait_for with a gate passes the step.
  env.chrome.tabs.state.set(tab, { ...env.chrome.tabs.state.get(tab)!, url: ALLOWED });
  env.port.deliver(request("wait", "wait_for", { tab_id: tab, until: "idle" }));
  await flush();
  assert.equal(answered(env, "wait"), false);
  env.chrome.fireBlocked(tab, "http://localhost:9001/again.html");
  await flush();
  assert.deepEqual(responseTo(env.port, "wait").error, blocked("organization"));
});

test("a load error of a frame, another error, or a URL on no list ends no call", async (t) => {
  const { env, tab } = await bootHeld(t);
  env.port.deliver(request("act", "act", { tab_id: tab, action: "click", ref: "e1" }));
  await flush();

  env.chrome.fireBlocked(tab, "http://localhost:9001/frame.html", { frameId: 3 });
  env.chrome.fireBlocked(tab, "http://localhost:9001/x", { error: "net::ERR_ABORTED" });
  env.chrome.fireBlocked(tab, "http://localhost:9002/x");
  await flush();

  assert.equal(answered(env, "act"), false);
});

test("a call that waits behind the open call on the tab chain is not ended by the blocked load, and runs its own checks", async (t) => {
  const { env, tab } = await bootHeld(t);
  env.port.deliver(request("act", "act", { tab_id: tab, action: "click", ref: "e1" }));
  env.port.deliver(request("nav", "navigate", { tab_id: tab, url: "http://127.0.0.1:8765/m22/plain-b.html" }));
  await flush();
  assert.equal(answered(env, "nav"), false, "the navigate waits behind the act");

  env.chrome.fireBlocked(tab, "http://localhost:9001/m22/plain-a.html");
  await flush();

  assert.deepEqual(responseTo(env.port, "act").error, blocked("organization"));
  assert.deepEqual(responseTo(env.port, "nav").result, { ran: true }, "the target of the navigate is not blocked");
});

test("a blocked load does not end a wait_for with until user_done, because the person has control of the tab", async (t) => {
  const { env, tab } = await bootHeld(t);
  env.port.deliver(request("wait", "wait_for", { tab_id: tab, until: "user_done" }));
  await flush();

  env.chrome.fireBlocked(tab, "http://localhost:9001/m22/plain-a.html");
  await flush();

  assert.equal(answered(env, "wait"), false);
});
