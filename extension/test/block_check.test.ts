// The step `block` of the pipeline (#253; spec 17.4, Policy files and block lists, items 1 to 3,
// 9 (1), and 10, and Order of the checks, step 5; plan D41, D42, D45, R4): the lists of the
// daemon hello reach the step in the turn of the frame, and a call on a blocked site ends with
// site_blocked and the source of the rule before any request. lists.test.ts has the matcher.

import assert from "node:assert/strict";
import { test } from "node:test";
import { bootWorker, CLIENT, clientGone, commands, flush, sayHello, sayLists } from "./fake_chrome.ts";
import {
  bootPrompts,
  LOCAL_URL,
  OTHER_CLIENT,
  OTHER_TAB,
  own,
  promptOf,
  records,
  send,
  TAB,
} from "./prompt_kit.ts";

const BLOCKED_URL = "https://www.blocked.example/x";
const FIX = "Do not open this site. Tell the user that it is blocked.";

function blocked(source: string) {
  return { code: "site_blocked", message: `This site is blocked (source: ${source}).`, fix: FIX, source };
}

const entry = (host: string, source = "user", path?: string) => ({ host, source, ...(path === undefined ? {} : { path }) });

async function code(env: any, tool: string, args: object, client = CLIENT) {
  const response = await send(env, tool, args, client);
  return response.ok ? "ok" : (response.error?.code ?? "prompt");
}

test("HOP a hello with lists.block makes navigate and tab_open to a subdomain return site_blocked with the source user, with no tab made and no CDP command", async (t) => {
  const env = await bootWorker(t);
  await sayLists(env, { block: [entry("blocked.example")] });
  await own(env, CLIENT, TAB);

  const navigated = await send(env, "navigate", { tab_id: TAB, url: BLOCKED_URL });
  const opened = await send(env, "tab_open", { url: BLOCKED_URL });

  assert.deepEqual(navigated.error, blocked("user"));
  assert.deepEqual(opened.error, blocked("user"));
  assert.deepEqual(env.chrome.tabs.createCalls, [], "no tab was made");
  assert.deepEqual(env.chrome.debugger.logged("attach"), []);
  assert.deepEqual(commands(env.chrome), [], "no CDP command went out");
});

test("D41 the lists of a hello are in no storage key", async (t) => {
  const env = await bootWorker(t);
  await sayLists(env, { block: [entry("blocked.example", "user", "/admin")], names: [{ text: "confirm booking", source: "user" }] });

  for (const area of [env.chrome.storage.session.data, env.chrome.storage.local.data]) {
    const text = JSON.stringify(area);
    assert.equal(text.includes("blocked.example") || text.includes("confirm booking"), false);
  }
});

test("D42 navigate and tab_open to passwords.google.com return site_blocked with the source builtin, with no hello list", async (t) => {
  const env = await bootWorker(t);
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB);

  assert.deepEqual((await send(env, "navigate", { tab_id: TAB, url: "https://passwords.google.com/" })).error, blocked("builtin"));
  assert.deepEqual((await send(env, "tab_open", { url: "https://passwords.google.com/" })).error, blocked("builtin"));
  assert.deepEqual(env.chrome.tabs.createCalls, []);
});

test("no text of the message or the fix has the host, the word policy, or a path, for each source", async (t) => {
  const env = await bootWorker(t);
  await sayLists(env, { block: [entry("blocked.example", "user", "/admin"), entry("org.example", "organization")] });
  await own(env, CLIENT, TAB);
  const urls = ["https://blocked.example/admin/x", "https://org.example/", "https://passwords.google.com/"];

  const errors = [];
  for (const url of urls) errors.push((await send(env, "navigate", { tab_id: TAB, url })).error);

  assert.deepEqual(errors, [blocked("user"), blocked("organization"), blocked("builtin")]);
  for (const { message, fix } of errors) {
    for (const text of [message, fix]) {
      assert.equal(/blocked\.example|org\.example|google|policy|block list|\//i.test(text), false, text);
    }
  }
});

test("read_page, act, and the other page tools on a blocked tab return site_blocked, and navigate to an allowed URL, wait_for user_done, and tab_close run", async (t) => {
  const env = await bootPrompts(t);
  await sayLists(env, { block: [entry("blocked.example")] });
  await own(env, CLIENT, TAB, BLOCKED_URL);
  const refused: [string, object][] = [
    ["read_page", {}],
    ["page_text", {}],
    ["find", { query: "a" }],
    ["screenshot", {}],
    ["wait_for", { until: "text", value: "a" }],
    ["wait_for", { until: "ref", value: "e1" }],
    ["wait_for", { until: "idle" }],
    ["act", { action: "click", ref: "e1" }],
    ["secret_site", { ref: "e1" }],
  ];

  for (const [tool, args] of refused) {
    assert.deepEqual((await send(env, tool, { tab_id: TAB, ...args })).error, blocked("user"), tool);
  }
  assert.equal(env.handled.length, 0, "no handler ran");

  assert.equal(await code(env, "wait_for", { tab_id: TAB, until: "user_done" }), "ok");
  assert.equal(await code(env, "navigate", { tab_id: TAB, url: LOCAL_URL }), "ok", "the agent can leave a blocked page");
  assert.deepEqual(env.handled.map(({ tool }: any) => tool), ["wait_for", "navigate"]);
  assert.equal(await code(env, "tab_close", { tab_id: TAB }), "ok");
});

test("an entry with a path blocks only that path prefix, an entry with a port blocks only that port, and notblocked.example does not match blocked.example", async (t) => {
  const env = await bootPrompts(t);
  await sayLists(env, { block: [entry("example.com", "user", "/admin"), entry("localhost:8080"), entry("blocked.example")] });
  const go = (url: string) => code(env, "navigate", { tab_id: TAB, url });

  assert.equal(await go("https://example.com/admin/x"), "site_blocked");
  assert.equal(await go("https://example.com/other"), "ok", "example.com has a saved answer in the tests");
  assert.equal(await go("http://localhost:8080/x"), "site_blocked");
  assert.notEqual(await go("http://localhost:8081/x"), "site_blocked");
  assert.notEqual(await go("https://notblocked.example/"), "site_blocked");
});

test("R4 another spelling of a blocked site does not pass: a dot at the end, upper case, and a percent escape, and the path keeps its case", async (t) => {
  const env = await bootPrompts(t);
  await sayLists(env, { block: [entry("blocked.example"), entry("example.com", "user", "/admin")] });
  const go = (url: string) => code(env, "navigate", { tab_id: TAB, url });

  assert.equal(await go("https://www.blocked.example./x"), "site_blocked");
  assert.equal(await go("https://BLOCKED.example/"), "site_blocked");
  assert.equal(await go("https://example.com/%61dmin"), "site_blocked");
  assert.equal(await go("https://example.com/Admin"), "ok", "the path keeps its case, and example.com has a saved answer");
});

for (const host of ["xn--bcher-kva.example", "BÜCHER.example"]) {
  test(`a hello entry with the host ${host} blocks https://bücher.example/, and the other entries of the hello stay`, async (t) => {
    const env = await bootPrompts(t);
    await sayLists(env, { block: [entry(host), entry("example.com")] });

    assert.equal(await code(env, "navigate", { tab_id: TAB, url: "https://bücher.example/" }), "site_blocked");
    assert.equal(await code(env, "navigate", { tab_id: TAB, url: "https://example.com/" }), "site_blocked");
  });
}

test("with the step site of #252 in place, a blocked target and a blocked tab return site_blocked and open no prompt", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  await sayLists(env, { block: [entry("blocked.example")] });
  await own(env, CLIENT, TAB, BLOCKED_URL);

  assert.deepEqual((await send(env, "navigate", { tab_id: OTHER_TAB, url: BLOCKED_URL }, OTHER_CLIENT)).error, blocked("user"));
  assert.deepEqual((await send(env, "tab_open", { url: BLOCKED_URL })).error, blocked("user"));
  assert.deepEqual((await send(env, "read_page", { tab_id: TAB })).error, blocked("user"));
  assert.deepEqual(records(env), [], "no prompt");

  promptOf(await send(env, "navigate", { tab_id: OTHER_TAB, url: "https://open.example/" }, OTHER_CLIENT));
});

test("a blocked site of one client blocks the calls of each client, and after client_gone the entries of that client block nothing while a second live client still blocks", async (t) => {
  const env = await bootPrompts(t);
  await sayLists(env, { block: [entry("gone.example")] });
  await sayLists(env, { block: [entry("live.example")] }, OTHER_CLIENT, "codex");
  const go = (url: string) => code(env, "navigate", { tab_id: OTHER_TAB, url }, OTHER_CLIENT);

  assert.equal(await go("https://gone.example/"), "site_blocked", "the union holds for each client");

  env.port.deliver(clientGone(CLIENT));
  await flush();

  assert.notEqual(await go("https://gone.example/"), "site_blocked");
  assert.equal(await go("https://live.example/"), "site_blocked");
});

test("a second hello of a client replaces its lists, and a hello with {} blocks only the built-in entry", async (t) => {
  const env = await bootPrompts(t);
  await sayLists(env, { block: [entry("first.example")] });
  await sayLists(env, { block: [entry("second.example")] });
  const go = (url: string) => code(env, "navigate", { tab_id: TAB, url });

  assert.notEqual(await go("https://first.example/"), "site_blocked");
  assert.equal(await go("https://second.example/"), "site_blocked");
  await sayLists(env, {});
  assert.notEqual(await go("https://second.example/"), "site_blocked");
  assert.equal(await go("https://passwords.google.com/"), "site_blocked");
});
