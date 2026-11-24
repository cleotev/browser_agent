import assert from "node:assert/strict";
import { test } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  BIND_ARGS,
  bindPicks,
  bindPrompt,
  bindResult,
  bindResults,
  bootPicker,
  bootWorker,
  BROWSER,
  CLIENT,
  clientGone,
  connectPanel,
  daemonHello,
  type Env,
  EXTENSION_ORIGIN,
  fakeChrome,
  type FakeChrome,
  flush,
  FIRST_WINDOW,
  holdFirst,
  responseTo,
  restart,
  tick,
  WAITER,
} from "./fake_chrome.ts";

const OTHER_BROWSER = "browser-2";
const OTHER_CLIENT = "777";
const OTHER_WINDOW = 2;
const WORK = { label: "Work", profile_directory: "Profile 1" };
const OTHER_ARGS = { client_name: "codex", client_path: "/bin/codex" };
const OTHER_WAITER = { client: OTHER_CLIENT, ...OTHER_ARGS };
const RECONNECT_MS = 1_000;
const GRACE_MS = 2_000;
const FAILED = "the call failed";

const data = (env: Env) => env.chrome.storage.session.data;
const stored = (env: Env, id = BROWSER) => data(env).prompts?.[`bind:${id}`];
// The fields of a bind record that M1 had, so the M1 asserts keep their form. The record of
// M2.2 holds label and profile_directory in `show` (spec 17.4, Storage).
function m1Form(full: any) {
  if (full === undefined) return undefined;
  const { show, waiters, surface, panel_window_id } = full;
  return { ...show, waiters, surface, ...(panel_window_id === undefined ? {} : { panel_window_id }) };
}
const record = (env: Env, id = BROWSER) => m1Form(stored(env, id));
async function bound(env: Env, id = "bind-1", client = CLIENT, args: object = {}) {
  env.port.deliver(bindPrompt(id, client, args));
  await flush();
  return responseTo(env.port, id);
}

// A press of the person on the bind prompt of browser_id: allow is Confirm.
async function answered(env: Env, answer: "allow" | "decline", browser_id = BROWSER) {
  const id = stored(env, browser_id)?.id ?? "no-record";
  await env.chrome.runtime.sendMessage({ type: "prompt_answer", id, answer });
  await flush();
}

async function bootBound(t: any) {
  const env = await bootWorker(t);
  await bound(env);
  return env;
}

async function bootOnPanel(t: any) {
  const env = await bootWorker(t);
  await connectPanel(env.chrome);
  await bound(env);
  return env;
}

test("bind_prompt gets the generic ok response", async (t) => {
  const env = await bootWorker(t);
  assert.deepEqual(await bound(env), {
    v: PROTOCOL_VERSION,
    type: "response",
    ok: true,
    id: "bind-1",
    client: CLIENT,
    result: {},
  });
});

test("with no panel context bind_prompt opens a window and the badge shows ?", async (t) => {
  const env = await bootBound(t);
  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.deepEqual(record(env), { ...WORK, waiters: [WAITER], surface: "window" });
  assert.equal(env.chrome.windows.has(data(env).prompt_window), true);
  assert.equal(env.chrome.action.text, "?");
});

test("the window has type popup, size 420 by 320, and the page url", async (t) => {
  const env = await bootBound(t);
  assert.deepEqual(env.chrome.windows.createCalls, [
    { type: "popup", url: `${EXTENSION_ORIGIN}/prompt.html`, width: 420, height: 320 },
  ]);
});

test("the record is written before windows.create", async (t) => {
  const env = await bootWorker(t);
  const { windows } = env.chrome;
  const real = windows.create;
  const seen: unknown[] = [];
  windows.create = (options) => {
    seen.push(structuredClone(record(env)));
    return real(options);
  };
  await bound(env);
  assert.deepEqual(seen, [{ ...WORK, waiters: [WAITER], surface: "window" }]);
});

test("the handler returns with the prompt open and no answer", async (t) => {
  const env = await bootBound(t);
  assert.equal(responseTo(env.port, "bind-1").ok, true);
  assert.deepEqual(bindResults(env.port), []);
  await tick(env, 30_000);
  assert.equal(responseTo(env.port, "bind-1").ok, true, "no timeout follows");
  assert.ok(record(env));
});

test("with a panel in the last-focused window no window opens and the badge shows ?", async (t) => {
  const env = await bootOnPanel(t);
  assert.deepEqual(env.chrome.windows.createCalls, []);
  assert.deepEqual(record(env), {
    ...WORK,
    waiters: [WAITER],
    surface: "panel",
    panel_window_id: FIRST_WINDOW,
  });
  assert.equal(env.chrome.action.text, "?");
});

test("a panel in another window does not take the prompt", async (t) => {
  const env = await bootWorker(t);
  env.chrome.windows.addNormal(OTHER_WINDOW);
  await connectPanel(env.chrome, OTHER_WINDOW);
  await bound(env);
  assert.equal(record(env).surface, "window");
  assert.equal(env.chrome.windows.createCalls.length, 1);
});

test("a context with no port for the focused window takes the window path", async (t) => {
  const env = await bootWorker(t);
  env.chrome.panels.add(FIRST_WINDOW);
  await bound(env);
  assert.equal(record(env).surface, "window");
});

test("a port whose context is gone takes the window path", async (t) => {
  const env = await bootWorker(t);
  await connectPanel(env.chrome);
  env.chrome.panels.clear();
  await bound(env);
  assert.equal(record(env).surface, "window");
});

test("two bind_prompt calls in one turn give one window and two waiters", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(bindPrompt("one"));
  env.port.deliver(bindPrompt("two", OTHER_CLIENT, OTHER_ARGS));
  await flush();
  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.deepEqual(record(env).waiters, [WAITER, OTHER_WAITER]);
  assert.equal(responseTo(env.port, "one").ok, true);
  assert.equal(responseTo(env.port, "two").ok, true);
});

test("a second client on a panel prompt joins with no window", async (t) => {
  const env = await bootOnPanel(t);
  await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);
  assert.deepEqual(record(env).waiters, [WAITER, OTHER_WAITER]);
  assert.deepEqual(env.chrome.windows.createCalls, []);
  assert.deepEqual(env.chrome.windows.updates, []);
});

test("a repeat from one client adds no waiter", async (t) => {
  const env = await bootBound(t);
  await bound(env, "again");
  assert.deepEqual(record(env).waiters, [WAITER]);
  assert.equal(env.chrome.windows.createCalls.length, 1);
});

const HOME = { label: "Home", profile_directory: "Default" };
const OTHER_DIR_ERROR = {
  code: "ambiguous_browser",
  message: 'the browser has an open prompt for another profile: "Work" in profile "Profile 1"',
  fix: 'Ask the user to answer the prompt for profile "Profile 1" in Chrome, then call browser_launch again.',
  source: "builtin",
};

test("a second client for another directory is refused, and the prompt stays", async (t) => {
  const env = await bootBound(t);
  const before = record(env);
  const reply = await bound(env, "two", OTHER_CLIENT, { ...OTHER_ARGS, ...HOME });
  assert.equal(reply.ok, false);
  assert.deepEqual(reply.error, OTHER_DIR_ERROR);
  assert.deepEqual(record(env), before);
  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.deepEqual(env.chrome.windows.updates, []);
});

// A closed link ends the wait of a daemon and the prompt stays, so its next call can
// name another directory (Bind item 7).
test("the waiter of a prompt is also refused for another directory", async (t) => {
  const env = await bootBound(t);
  const before = record(env);
  const reply = await bound(env, "again", CLIENT, HOME);
  assert.deepEqual(reply.error, OTHER_DIR_ERROR);
  assert.deepEqual(record(env), before);
});

test("a refused bind_prompt leaves the answer to the open prompt", async (t) => {
  const env = await bootBound(t);
  await bound(env, "two", OTHER_CLIENT, { ...OTHER_ARGS, ...HOME });
  await answered(env, "allow");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
  assert.equal(record(env), undefined);
});

test("after the answer another directory opens its own prompt", async (t) => {
  const env = await bootBound(t);
  await answered(env, "decline");
  const reply = await bound(env, "two", OTHER_CLIENT, { ...OTHER_ARGS, ...HOME });
  assert.equal(reply.ok, true);
  assert.deepEqual(record(env), { ...HOME, waiters: [OTHER_WAITER], surface: "window" });
});

test("a bind_result names the directory of its prompt", async (t) => {
  const env = await bootWorker(t);
  await bound(env, "one", CLIENT, HOME);
  await answered(env, "allow");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed", BROWSER, "Default")]);
});

test("another browser has its own prompt for another directory", async (t) => {
  const env = await bootBound(t);
  const args = { ...OTHER_ARGS, ...HOME, browser_id: OTHER_BROWSER };
  const reply = await bound(env, "two", OTHER_CLIENT, args);
  assert.equal(reply.ok, true);
  assert.deepEqual(record(env, OTHER_BROWSER), { ...HOME, waiters: [OTHER_WAITER], surface: "window" });
});

test("closing the window sends bind_result declined", async (t) => {
  const env = await bootBound(t);
  env.chrome.closeWindow(data(env).prompt_window);
  await flush();
  assert.deepEqual(bindResults(env.port), [bindResult("declined")]);
  assert.deepEqual(data(env).prompts, {});
  assert.equal("prompt_window" in data(env), false);
  assert.equal(env.chrome.action.text, "");
});

test("closing an unrelated window sends and writes nothing", async (t) => {
  const env = await bootBound(t);
  env.chrome.windows.addNormal(OTHER_WINDOW);
  const { writes } = env.chrome.storage.session;
  env.chrome.closeWindow(OTHER_WINDOW);
  await flush();
  assert.deepEqual(bindResults(env.port), []);
  assert.equal(env.chrome.storage.session.writes, writes);
  assert.ok(record(env));
});

test("closing the panel opens the window and sends no decline", async (t) => {
  const env = await bootOnPanel(t);
  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  assert.deepEqual(bindResults(env.port), []);
  assert.deepEqual(record(env), { ...WORK, waiters: [WAITER], surface: "window" });
  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.equal(env.chrome.action.text, "?");
});

test("closing the panel during a prompt still gets an answer", async (t) => {
  const env = await bootOnPanel(t);
  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  await answered(env, "allow");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
});

test("closing the panel leaves another window's panel prompt in place", async (t) => {
  const env = await bootOnPanel(t);
  env.chrome.windows.addNormal(OTHER_WINDOW);
  await connectPanel(env.chrome, OTHER_WINDOW);
  env.chrome.windows.lastFocused = OTHER_WINDOW;
  await bound(env, "two", CLIENT, { browser_id: OTHER_BROWSER });

  env.chrome.closePanel(FIRST_WINDOW);
  await flush();

  assert.equal(record(env).surface, "window");
  assert.equal(record(env, OTHER_BROWSER).surface, "panel");
});

test("a newer port for a window keeps the prompt when the old port closes", async (t) => {
  const env = await bootWorker(t);
  const old = await connectPanel(env.chrome);
  await connectPanel(env.chrome);
  await bound(env);

  old.disconnect();
  await flush();

  assert.equal(record(env).surface, "panel");
  assert.deepEqual(env.chrome.windows.createCalls, []);
});

test("a port that arrives before the move step keeps the prompt on the panel", async (t) => {
  const env = await bootWorker(t);
  const old = await connectPanel(env.chrome);
  await bound(env);

  env.chrome.runtime.connect({ name: `lba-panel:${FIRST_WINDOW}` });
  old.disconnect();
  await flush();

  assert.equal(record(env).surface, "panel");
  assert.deepEqual(env.chrome.windows.createCalls, []);
});

test("client_gone with one waiter withdraws and clears ?", async (t) => {
  const env = await bootBound(t);
  const { prompt_window } = data(env);
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(data(env).prompts, {});
  assert.equal(data(env).prompt_window, prompt_window, "the window stays to show the state");
  assert.deepEqual(bindResults(env.port), []);
  assert.equal(env.chrome.action.text, "");
});

test("client_gone with two waiters keeps the prompt and names the second", async (t) => {
  const env = await bootBound(t);
  await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(record(env).waiters, [OTHER_WAITER]);
  assert.equal(env.chrome.action.text, "?");
  assert.deepEqual(bindResults(env.port), []);
});

test("client_gone with no prompt writes no prompts", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(clientGone());
  await flush();
  assert.equal("prompts" in data(env), false);
});

test("client_gone withdraws a panel prompt", async (t) => {
  const env = await bootOnPanel(t);
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(data(env).prompts, {});
  assert.deepEqual(env.chrome.windows.createCalls, []);
});

test("closing a withdrawn window sends nothing", async (t) => {
  const env = await bootBound(t);
  env.port.deliver(clientGone());
  await flush();
  env.chrome.closeWindow(data(env).prompt_window);
  await flush();
  assert.deepEqual(bindResults(env.port), []);
  assert.equal("prompt_window" in data(env), false);
});

test("a new prompt reuses and focuses a withdrawn window", async (t) => {
  const env = await bootBound(t);
  const { prompt_window } = data(env);
  env.port.deliver(clientGone());
  await flush();
  env.chrome.windows.lastFocused = FIRST_WINDOW;

  await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);

  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.deepEqual(env.chrome.windows.updates, [
    { windowId: prompt_window, properties: { focused: true } },
  ]);
  assert.equal(env.chrome.windows.lastFocused, prompt_window);
  assert.deepEqual(record(env).waiters, [OTHER_WAITER]);
});

test("closing a reused window declines the new prompt", async (t) => {
  const env = await bootBound(t);
  env.port.deliver(clientGone());
  await flush();
  await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);

  env.chrome.closeWindow(data(env).prompt_window);
  await flush();

  assert.deepEqual(bindResults(env.port), [bindResult("declined")]);
});

test("an answer removes the record and closes the window, with one bind_result", async (t) => {
  const env = await bootBound(t);
  const { prompt_window } = data(env);
  await answered(env, "allow");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
  assert.deepEqual(data(env).prompts, {});
  assert.equal("prompt_window" in data(env), false);
  assert.equal(env.chrome.windows.has(prompt_window), false);
  assert.equal(env.chrome.action.text, "");
});

test("a bind between windows.remove and onRemoved opens a new window", async (t) => {
  const env = await bootBound(t);
  const gate = holdFirst(env.chrome.windows, "remove");
  await answered(env, "allow");

  await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);
  assert.equal(env.chrome.windows.createCalls.length, 2);

  gate.resolve();
  await flush();
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
  assert.deepEqual(record(env).waiters, [OTHER_WAITER]);
  assert.equal(env.chrome.windows.has(data(env).prompt_window), true);
});

test("a decline sends declined", async (t) => {
  const env = await bootOnPanel(t);
  await answered(env, "decline");
  assert.deepEqual(bindResults(env.port), [bindResult("declined")]);
});

test("an answer on the panel leaves a withdrawn window open", async (t) => {
  const env = await bootBound(t);
  const { prompt_window } = data(env);
  env.port.deliver(clientGone());
  await flush();
  await connectPanel(env.chrome);
  env.chrome.windows.lastFocused = FIRST_WINDOW;
  await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);
  assert.equal(record(env).surface, "panel");

  await answered(env, "allow");

  assert.equal(env.chrome.windows.has(prompt_window), true);
  assert.equal(data(env).prompt_window, prompt_window);
});

test("an answer keeps the window while another window prompt is open", async (t) => {
  const env = await bootBound(t);
  await bound(env, "two", OTHER_CLIENT, { ...OTHER_ARGS, browser_id: OTHER_BROWSER });
  const { prompt_window } = data(env);

  await answered(env, "allow");

  assert.equal(env.chrome.windows.has(prompt_window), true);
  assert.deepEqual(Object.keys(data(env).prompts), [`bind:${OTHER_BROWSER}`]);
});

test("first answer wins", async (t) => {
  const env = await bootBound(t);
  const first = env.chrome.runtime.sendMessage({
    type: "prompt_answer",
    id: stored(env).id,
    answer: "allow",
  });
  await answered(env, "decline");
  await first;
  await answered(env, "decline");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
});

test("a port loss keeps the prompt", async (t) => {
  const env = await bootBound(t);
  const before = structuredClone(data(env).prompts);
  env.port.close("Native host has exited.");
  await flush();
  assert.deepEqual(data(env).prompts, before);
  assert.equal(env.chrome.action.text, "?");
  assert.equal(env.chrome.windows.has(data(env).prompt_window), true);
});

test("windows.create rejecting gives cdp_error, no record, and no ?", async (t) => {
  const env = await bootWorker(t);
  env.chrome.windows.failNext("create", FAILED);
  const { ok, error } = await bound(env);
  assert.equal(ok, false);
  assert.deepEqual([error.code, error.message], ["cdp_error", FAILED]);
  assert.deepEqual(data(env).prompts, {});
  assert.equal("prompt_window" in data(env), false);
  assert.equal(env.chrome.action.text, "");
});

test("windows.update rejecting on a new prompt gives cdp_error and no record", async (t) => {
  const env = await bootBound(t);
  env.port.deliver(clientGone());
  await flush();
  env.chrome.windows.failNext("update", FAILED);
  const { error } = await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);
  assert.deepEqual([error.code, error.message], ["cdp_error", FAILED]);
  assert.deepEqual(data(env).prompts, {});
});

test("a create failure on a move keeps the record and the next join opens the window", async (t) => {
  const env = await bootOnPanel(t);
  env.chrome.windows.failNext("create", FAILED);
  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  assert.equal(record(env).surface, "window");
  assert.equal("prompt_window" in data(env), false);
  assert.equal(env.chrome.action.text, "?");

  await bound(env, "two", OTHER_CLIENT, OTHER_ARGS);

  assert.equal(env.chrome.windows.has(data(env).prompt_window), true);
  assert.deepEqual(record(env).waiters, [WAITER, OTHER_WAITER]);
});

test("getLastFocused rejecting takes the window path", async (t) => {
  const env = await bootWorker(t);
  await connectPanel(env.chrome);
  env.chrome.windows.failNext("getLastFocused", FAILED);
  await bound(env);
  assert.equal(record(env).surface, "window");
});

test("getContexts rejecting takes the window path", async (t) => {
  const env = await bootWorker(t);
  await connectPanel(env.chrome);
  env.chrome.runtime.failNext("getContexts", FAILED);
  await bound(env);
  assert.equal(record(env).surface, "window");
});

test("sendEvent false on Confirm keeps the record and a later answer goes through", async (t) => {
  const env = await bootBound(t);
  env.port.close("Native host has exited.");
  await flush();

  await answered(env, "allow");
  assert.ok(record(env));

  await tick(env, RECONNECT_MS);
  await answered(env, "allow");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
  assert.deepEqual(data(env).prompts, {});
});

test("closing the window with no port removes the record and sends nothing", async (t) => {
  const env = await bootBound(t);
  const port = env.port;
  port.close("Native host has exited.");
  await flush();
  env.chrome.closeWindow(data(env).prompt_window);
  await flush();
  assert.deepEqual(data(env).prompts, {});
  assert.deepEqual(bindResults(port), []);
});

const BAD_ARGS: [string, string, object][] = [
  ["no browser_id", CLIENT, { browser_id: undefined }],
  ["no label", CLIENT, { label: undefined }],
  ["no profile_directory", CLIENT, { profile_directory: undefined }],
  ["no client_name", CLIENT, { client_name: undefined }],
  ["no client_path", CLIENT, { client_path: undefined }],
  ["a numeric browser_id", CLIENT, { browser_id: 7 }],
  ["a numeric label", CLIENT, { label: 7 }],
  ["a null profile_directory", CLIENT, { profile_directory: null }],
  ["an object client_name", CLIENT, { client_name: {} }],
  ["a list client_path", CLIENT, { client_path: [] }],
  ["an empty browser_id", CLIENT, { browser_id: "" }],
  ["no client", "", {}],
];

test("malformed bind_prompt args give bad_args and no record", async (t) => {
  const env = await bootWorker(t);
  for (const [name, client, args] of BAD_ARGS) {
    const { ok, error } = await bound(env, name, client, args);
    assert.equal(ok, false, name);
    assert.equal(error.code, "bad_args", name);
    assert.equal(error.source, "builtin", name);
    assert.ok(error.fix, name);
  }
  assert.equal("prompts" in data(env), false);
  assert.deepEqual(env.chrome.windows.createCalls, []);
});

// The forms of M1, and the forms of M2.2 that a bind record does not take: a choice is
// only for a site record and a pick only for a tab_add record.
const badMessages = (id: string): unknown[] => [
  undefined,
  null,
  "text",
  {},
  { type: "prompt_answer", id },
  { type: "prompt_answer", id, answer: "maybe" },
  { type: "prompt_answer", id: 7, answer: "allow" },
  { type: "prompt_answer", id: "", answer: "allow" },
  { type: "other", id, answer: "allow" },
  { type: "prompt_answer", browser_id: BROWSER, answer: "confirmed" },
  { type: "prompt_answer", id, answer: "confirmed" },
  { type: "prompt_answer", id, answer: "allow", choice: "once" },
  { type: "prompt_answer", id, answer: "allow", pick: 7 },
];

test("malformed messages change nothing", async (t) => {
  const env = await bootBound(t);
  const { writes } = env.chrome.storage.session;
  for (const message of badMessages(stored(env).id)) {
    await env.chrome.runtime.sendMessage(message);
    await flush();
  }
  assert.deepEqual(bindResults(env.port), []);
  assert.equal(env.chrome.storage.session.writes, writes);
});

test("a listener returns nothing, so no message channel stays open", async (t) => {
  const env = await bootBound(t);
  const [listener] = env.chrome.runtime.onMessage.listeners;
  const returned = listener({ type: "prompt_answer", id: stored(env).id, answer: "allow" });
  assert.equal(returned, undefined);
});

test("an answer for an unknown browser sends nothing", async (t) => {
  const env = await bootBound(t);
  await answered(env, "allow", OTHER_BROWSER);
  assert.deepEqual(bindResults(env.port), []);
  assert.ok(record(env));
});

test("a bad port name adds no panel", async (t) => {
  const env = await bootWorker(t);
  env.chrome.panels.add(FIRST_WINDOW);
  for (const name of ["lba-panel:", "lba-panel:x", "lba-panel:-1", "lba-panel:1.5", "other:1", ""]) {
    env.chrome.runtime.connect({ name });
  }
  await flush();
  await bound(env);
  assert.equal(record(env).surface, "window");
});

test("a restart with the panel open keeps the prompt on the panel", async (t) => {
  const env = await bootOnPanel(t);

  await restart(env);
  await tick(env, RECONNECT_MS);
  await connectPanel(env.chrome); // What the page does after its 1 second wait.
  await tick(env, GRACE_MS);

  assert.equal(record(env).surface, "panel");
  assert.deepEqual(env.chrome.windows.createCalls, []);
  assert.equal(env.chrome.action.text, "?");
});

test("no panel context at start moves the prompt at once", async (t) => {
  const env = await bootOnPanel(t);
  env.chrome.panels.clear();

  await restart(env);

  assert.deepEqual(record(env), { ...WORK, waiters: [WAITER], surface: "window" });
  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.deepEqual(bindResults(env.port), []);
});

test("another window's panel open at start moves the prompt after the grace", async (t) => {
  const env = await bootOnPanel(t);
  env.chrome.windows.addNormal(OTHER_WINDOW);
  env.chrome.panels.clear();
  env.chrome.panels.add(OTHER_WINDOW);

  await restart(env);
  await connectPanel(env.chrome, OTHER_WINDOW);
  await tick(env, GRACE_MS - 1);
  assert.equal(record(env).surface, "panel");

  await tick(env, 1);
  assert.equal(record(env).surface, "window");
  assert.equal(env.chrome.windows.createCalls.length, 1);
});

test("a rejected getContexts at start waits the grace", async (t) => {
  const env = await bootOnPanel(t);
  env.chrome.runtime.failNext("getContexts", FAILED);

  await restart(env);
  await tick(env, GRACE_MS - 1);
  assert.equal(record(env).surface, "panel");

  await tick(env, 1);
  assert.equal(record(env).surface, "window");
});

test("a restart does not refocus a live window", async (t) => {
  const env = await bootBound(t);
  await restart(env);
  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.deepEqual(env.chrome.windows.updates, []);
  assert.ok(record(env));
});

test("a restart with no prompt window reopens it", async (t) => {
  const env = await bootBound(t);
  env.chrome.windows.list.pop();

  await restart(env);
  await tick(env, GRACE_MS - 1);
  assert.equal(env.chrome.windows.createCalls.length, 1);

  await tick(env, 1);
  assert.equal(env.chrome.windows.createCalls.length, 2);
  assert.equal(env.chrome.windows.has(data(env).prompt_window), true);
  assert.deepEqual(bindResults(env.port), []);
});

test("a close that wakes the worker removes the prompt and opens no window", async (t) => {
  const env = await bootBound(t);
  const { prompt_window } = data(env);
  env.chrome.windows.list.pop();

  await restart(env);
  env.chrome.windows.onRemoved.fire(prompt_window);
  await flush();
  await tick(env, GRACE_MS);

  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.deepEqual(data(env).prompts, {});
  assert.equal("prompt_window" in data(env), false);
});

test("a worker start with no prompts writes no prompt state and opens no window", async (t) => {
  const env = await bootWorker(t);
  assert.equal("prompts" in data(env), false);
  assert.equal("prompt_window" in data(env), false);
  assert.deepEqual(env.chrome.windows.createCalls, []);
});

test("an answer after a restart goes through", async (t) => {
  const env = await bootBound(t);
  await restart(env);
  await answered(env, "allow");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
  assert.deepEqual(data(env).prompts, {});
});

const PICK = { type: "bind_pick", profile_directory: "Profile 1", label: "Work-2" };

async function picked(env: Env, message: unknown) {
  await env.chrome.runtime.sendMessage(message);
  await flush();
}

test("a bind_pick message sends one bind_pick with the stored browser_id and no client", async (t) => {
  const env = await bootPicker(t);
  env.port.deliver(daemonHello());
  await flush();

  await picked(env, { ...PICK, client: CLIENT });

  assert.deepEqual(bindPicks(env.port), [
    {
      v: PROTOCOL_VERSION,
      type: "event",
      name: "bind_pick",
      browser_id: BROWSER,
      profile_directory: "Profile 1",
      label: "Work-2",
    },
  ]);
});

test("a bind_pick with no live client sends nothing", async (t) => {
  const env = await bootPicker(t);
  await picked(env, PICK);
  assert.deepEqual(bindPicks(env.port), []);

  env.port.deliver(daemonHello());
  await flush();
  env.port.deliver(clientGone());
  await flush();
  await picked(env, PICK);
  assert.deepEqual(bindPicks(env.port), []);
});

const BAD_PICKS: unknown[] = [
  { type: "bind_pick", label: "Work-2" },
  { ...PICK, profile_directory: "" },
  { ...PICK, profile_directory: 7 },
  { ...PICK, label: "" },
  { ...PICK, label: "a".repeat(41) },
  { ...PICK, label: 7 },
  { profile_directory: "Profile 1", label: "Work-2" },
];

test("malformed bind_pick messages send nothing", async (t) => {
  const env = await bootPicker(t);
  env.port.deliver(daemonHello());
  await flush();
  const { writes } = env.chrome.storage.session;
  for (const message of BAD_PICKS) await picked(env, message);
  assert.deepEqual(bindPicks(env.port), []);
  assert.equal(env.chrome.storage.session.writes, writes);
});

test("the bind prompt is a record of the kind bind under the key bind:<browser_id>", async (t) => {
  const env = await bootBound(t);
  const full = stored(env);
  assert.match(full.id, /^[0-9a-f-]{36}$/);
  assert.equal(typeof full.opened_at, "number");
  assert.deepEqual(
    { ...full, id: "id", opened_at: 0 },
    {
      id: "id",
      kind: "bind",
      key: `bind:${BROWSER}`,
      opened_at: 0,
      rules: [],
      source: "builtin",
      show: WORK,
      waiters: [WAITER],
      surface: "window",
    },
  );
});
