import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { REPO_DIR } from "./support.ts";
import {
  bootWorker,
  CLIENT,
  daemonHello,
  type Env,
  fakeChrome,
  fireAlarm,
  flush,
  hellos,
  never,
  NOT_FOUND,
  okTool,
  ping,
  readFixture,
  request,
  responses,
  responseTo,
  tabOpenTool,
  tick,
} from "./fake_chrome.ts";

// attemptSeconds runs 10 minutes in steps of 1 second, with an alarm each 30
// seconds, and returns the second of each connectNative call.
async function attemptSeconds(env: Env) {
  const attempts = env.chrome.connects.map(() => 0);
  for (let second = 1; second <= 600; second++) {
    const before = env.chrome.connects.length;
    await tick(env, 1_000);
    if (second % 30 === 0) await fireAlarm(env);
    for (let i = before; i < env.chrome.connects.length; i++) attempts.push(second);
  }
  return attempts;
}

const EVERY_ALARM = Array.from({ length: 20 }, (_, i) => (i + 1) * 30);

test("HOST_NAME equals HostName in internal/install", async (t) => {
  const go = readFileSync(join(REPO_DIR, "internal", "install", "install.go"), "utf8");
  const match = /\bHostName\s*=\s*"([^"]+)"/.exec(go);
  assert.ok(match, "HostName constant not found in install.go");
  const { mods } = await bootWorker(t);
  assert.equal(mods.native.HOST_NAME, match[1]);
});

test("port open sends one hello with three fields", async (t) => {
  const { chrome, port } = await bootWorker(t);
  assert.equal(port.posted.length, 1);
  assert.deepEqual(port.posted[0], {
    v: PROTOCOL_VERSION,
    type: "event",
    name: "hello",
    from: "extension",
    protocol_version: PROTOCOL_VERSION,
    browser_id: chrome.storage.local.data.browser_id,
    extension_version: chrome.runtime.getManifest().version,
  });
  assert.equal(typeof port.posted[0].browser_id, "string");
});

test("connectNative is called with lba.host", async (t) => {
  const { chrome } = await bootWorker(t);
  assert.deepEqual(chrome.connects, ["lba.host"]);
});

test("onStartup, onInstalled, and the top-level start open one port and one hello", async (t) => {
  const chrome = fakeChrome();
  const env = await bootWorker(t, { chrome, settle: false });
  chrome.runtime.onStartup.fire();
  chrome.runtime.onInstalled.fire({ reason: "install" });
  await flush();
  assert.equal(chrome.ports.length, 1);
  assert.equal(hellos(env.port).length, 1);

  chrome.runtime.onStartup.fire();
  chrome.runtime.onInstalled.fire({ reason: "update" });
  await flush();
  assert.equal(chrome.ports.length, 1);
  assert.equal(hellos(env.port).length, 1);
});

test("disconnect retries once after 1 second, then the alarm retries", async (t) => {
  const env = await bootWorker(t);
  const { chrome } = env;
  env.port.close("Native host has exited.");
  await tick(env, 999);
  assert.equal(chrome.connects.length, 1);
  await tick(env, 1);
  assert.equal(chrome.connects.length, 2);

  env.port.close("Native host has exited.");
  await tick(env, 120_000);
  assert.equal(chrome.connects.length, 2, "the second loss waits for the alarm");
  await fireAlarm(env);
  assert.equal(chrome.connects.length, 3);
  assert.equal(hellos(env.port).length, 1);
});

test("missing registration makes no tight loop", async (t) => {
  const chrome = fakeChrome({ hostMissing: NOT_FOUND });
  const env = await bootWorker(t, { chrome });
  assert.deepEqual(await attemptSeconds(env), [0, 1, ...EVERY_ALARM]);
  assert.equal(chrome.storage.session.data.host_error.message, NOT_FOUND);
});

test("connectNative that throws makes no tight loop", async (t) => {
  const chrome = fakeChrome({ connectThrows: "no host" });
  const env = await bootWorker(t, { chrome });
  assert.deepEqual(await attemptSeconds(env), [0, 1, ...EVERY_ALARM]);
  assert.equal(chrome.storage.session.data.host_error.message, "no host");
});

test("onDisconnect stores lastError.message", async (t) => {
  const before = Date.now();
  const env = await bootWorker(t);
  env.port.close(NOT_FOUND);
  await flush();
  const stored = env.chrome.storage.session.data.host_error;
  assert.equal(stored.message, NOT_FOUND);
  assert.ok(stored.at >= before);
  assert.equal(env.chrome.runtime.lastError, undefined);
});

test("disconnect with no lastError stores the fallback text", async (t) => {
  const env = await bootWorker(t);
  env.port.close();
  await flush();
  assert.equal(env.chrome.storage.session.data.host_error.message, "The native host closed.");
});

test("a port open at an alarm tick clears the host error", async (t) => {
  const env = await bootWorker(t);
  env.port.close(NOT_FOUND);
  await tick(env, 1_000);
  assert.equal("host_error" in env.chrome.storage.session.data, true, "a new port does not clear it");
  await fireAlarm(env);
  assert.equal("host_error" in env.chrome.storage.session.data, false);
});

test("an open port that sent no frame earns a new retry after an alarm tick", async (t) => {
  const env = await bootWorker(t);
  env.port.close();
  await tick(env, 1_000);
  assert.equal(env.chrome.connects.length, 2);
  await fireAlarm(env);
  env.port.close();
  await tick(env, 1_000);
  assert.equal(env.chrome.connects.length, 3);
});

test("a frame earns a new retry", async (t) => {
  const env = await bootWorker(t);
  env.port.close();
  await tick(env, 1_000);
  assert.equal(env.chrome.connects.length, 2);
  env.port.deliver(ping("p"));
  env.port.close();
  await tick(env, 1_000);
  assert.equal(env.chrome.connects.length, 3);
});

test("an alarm during the retry wait opens one port", async (t) => {
  const env = await bootWorker(t);
  env.port.close();
  await flush();
  await fireAlarm(env);
  assert.equal(env.chrome.connects.length, 2);
  await tick(env, 1_000);
  assert.equal(env.chrome.connects.length, 2);
  assert.equal(hellos(env.port).length, 1);
});

test("an alarm tick with an open port does not connect", async (t) => {
  const env = await bootWorker(t);
  await fireAlarm(env);
  await fireAlarm(env);
  assert.equal(env.chrome.connects.length, 1);
  assert.equal(hellos(env.port).length, 1);
});

test("an alarm with another name does nothing", async (t) => {
  const env = await bootWorker(t);
  env.port.close();
  await flush();
  await fireAlarm(env, "other");
  assert.equal(env.chrome.connects.length, 1);
});

test("a storage failure at connect leaves the alarm retry working", async (t) => {
  const chrome = fakeChrome();
  chrome.storage.local.failGets = Infinity;
  const env = await bootWorker(t, { chrome });
  assert.equal(chrome.connects.length, 0);
  assert.equal(chrome.storage.session.data.host_error.message, "storage read failed");

  await tick(env, 1_000);
  assert.equal(chrome.connects.length, 0);

  chrome.storage.local.failGets = 0;
  await fireAlarm(env);
  assert.equal(chrome.connects.length, 1);
  assert.equal(hellos(env.port).length, 1);
});

test("a response from an old link does not reach the new port", async (t) => {
  const gate = Promise.withResolvers<{ result: object }>();
  const env = await bootWorker(t, {
    before: ({ dispatch }) => dispatch.registerTool("slow", () => gate.promise),
  });
  const oldPort = env.port;
  oldPort.deliver(request("r", "slow"));
  await flush();
  oldPort.close();
  await tick(env, 1_000);
  assert.notEqual(env.port, oldPort);

  gate.resolve({ result: {} });
  await flush();
  assert.deepEqual(responses(oldPort), []);
  assert.deepEqual(responses(env.port), []);
});

test("a call queued on a lost link does not run during teardown", async (t) => {
  const first = Promise.withResolvers<{ result: object }>();
  const hook = Promise.withResolvers<void>();
  const ran: string[] = [];
  const ends: any[] = [];
  let hookEnded = false;
  const env = await bootWorker(t, {
    before: ({ dispatch, native }) => {
      dispatch.registerTool("first", () => first.promise);
      dispatch.registerTool("second", async () => {
        ran.push("second");
        return { result: {} };
      });
      dispatch.onCall((event: any) => {
        if (event.phase === "end") ends.push(event.response);
      });
      native.onTeardown(async (reason: string) => {
        if (reason !== "port_lost") return;
        await hook.promise;
        hookEnded = true;
      });
    },
  });
  await env.mods.store.addTab(CLIENT, 12);
  const oldPort = env.port;
  oldPort.deliver(request("a", "first", { tab_id: 12 }));
  oldPort.deliver(request("b", "second", { tab_id: 12 }));
  await flush();
  oldPort.close();
  await flush();

  // No timer moves here, so the refusal cannot come from the 30-second limit.
  first.resolve({ result: {} });
  await flush();
  assert.equal(hookEnded, false, "the hook is still in progress");
  assert.deepEqual(ran, []);
  assert.deepEqual(ends.map((response) => [response.id, response.ok]), [
    ["a", true],
    ["b", false],
  ]);
  assert.equal(ends[1].error.code, "unknown_tab");
  assert.deepEqual(responses(oldPort), []);

  hook.resolve();
  await flush();
  assert.equal(hookEnded, true);
  assert.deepEqual(ran, []);
  assert.equal(ends.length, 2);
});

test("link loss marks every client gone", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello());
  env.port.deliver(daemonHello({ client: "777" }));
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.gone, []);

  env.port.close();
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.gone, ["777", CLIENT]);
});

test("a tab write after link loss is refused until the next hello", async (t) => {
  const gate = Promise.withResolvers<void>();
  const wrote: boolean[] = [];
  const env = await bootWorker(t, {
    after: ({ dispatch, store }) => {
      dispatch.registerTool("tab_open", async (call: any) => {
        await gate.promise;
        wrote.push(await store.addTab(call.client, 20));
        return { result: {} };
      });
    },
  });
  env.port.deliver(daemonHello());
  env.port.deliver(request("r", "tab_open"));
  await flush();
  env.port.close();
  await flush();

  gate.resolve();
  await flush();
  assert.deepEqual(wrote, [false]);
  assert.deepEqual(await env.mods.store.getTabSets(), {});

  await tick(env, 1_000);
  assert.equal(env.chrome.ports.length, 2);
  assert.equal(await env.mods.store.addTab(CLIENT, 21), false, "a new port is not a hello");
  assert.deepEqual(await env.mods.store.getTabSets(), {});
});

test("a daemon hello on the new link takes the client off the gone list", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello());
  env.port.deliver(daemonHello({ client: "777" }));
  await flush();
  env.port.close();
  await tick(env, 1_000);
  assert.deepEqual(env.chrome.storage.session.data.gone, ["777", CLIENT]);

  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.gone, ["777"]);
  assert.equal(await env.mods.store.addTab(CLIENT, 12), true);
  assert.equal(await env.mods.store.addTab("777", 13), false);
  assert.deepEqual(await env.mods.store.getTabSets(), { [CLIENT]: [12] });
});

test("sendEvent with no port returns false", async (t) => {
  const env = await bootWorker(t);
  const { port } = env;
  const event = { name: "group_lost", client: CLIENT, tab_ids: [12] };
  assert.equal(env.mods.native.sendEvent(event), true);
  port.close();
  assert.equal(env.mods.native.sendEvent(event), false);
  assert.equal(port.posted.filter((frame) => frame.name === "group_lost").length, 1);
});

test("a postMessage that throws does not stop the read site", async (t) => {
  const env = await bootWorker(t);
  env.port.failPosts = 1;
  env.port.deliver(ping("lost"));
  env.port.deliver(ping("kept"));
  assert.deepEqual(responses(env.port).map((r) => r.id), ["kept"]);
  assert.equal(env.chrome.connects.length, 1);
});

test("a throwing teardown hook does not block connect", async (t) => {
  const reasons: string[] = [];
  const env = await bootWorker(t, {
    before: ({ native }) => {
      native.onTeardown(() => {
        throw new Error("hook failed");
      });
      native.onTeardown(async () => {
        throw new Error("hook rejected");
      });
      native.onTeardown((reason: string) => void reasons.push(reason));
    },
  });
  assert.equal(env.chrome.connects.length, 1);
  env.port.close();
  await tick(env, 1_000);
  assert.equal(env.chrome.connects.length, 2);
  assert.deepEqual(reasons, ["worker_start", "port_lost"]);
});

test("a hanging teardown hook delays connect by the hook limit only", async (t) => {
  const others: string[] = [];
  const env = await bootWorker(t, {
    before: ({ native }) => {
      native.onTeardown(never);
      native.onTeardown((reason: string) => void others.push(reason));
    },
  });
  const { chrome } = env;
  assert.deepEqual(others, ["worker_start"], "one hang delays no other hook");
  await tick(env, 1_999);
  assert.equal(chrome.connects.length, 0);
  await tick(env, 1);
  assert.equal(chrome.connects.length, 1);

  // At port loss the 1-second retry waits on the same limit.
  env.port.close();
  await tick(env, 1_000);
  assert.equal(chrome.connects.length, 1);
  await tick(env, 999);
  assert.equal(chrome.connects.length, 1);
  await tick(env, 1);
  assert.equal(chrome.connects.length, 2);
});

test("a hook that reads the sets before its first await sees them", async (t) => {
  const seen: unknown[] = [];
  const chrome = fakeChrome({ storage: { session: { tab_sets: { [CLIENT]: [12] } } } });
  const env = await bootWorker(t, {
    chrome,
    before: ({ native, store }) => {
      native.onTeardown(async (reason: string) => {
        const before = await store.getTabSets();
        seen.push([reason, before, await store.getTabSets()]);
      });
    },
  });
  assert.deepEqual(seen, [["worker_start", { [CLIENT]: [12] }, {}]]);
  assert.equal("tab_sets" in chrome.storage.session.data, false);

  await env.mods.store.addTab(CLIENT, 13);
  env.port.close();
  await flush();
  assert.deepEqual(seen[1], ["port_lost", { [CLIENT]: [13] }, {}]);
  assert.equal("tab_sets" in chrome.storage.session.data, false);
});

test("HOP port loss reaches teardown hooks with reason port_lost", async (t) => {
  const reasons: string[][] = [[], []];
  const env = await bootWorker(t, {
    before: ({ native }) => {
      native.onTeardown((reason: string) => void reasons[0].push(reason));
      native.onTeardown((reason: string) => void reasons[1].push(reason));
    },
  });
  assert.deepEqual(reasons, [["worker_start"], ["worker_start"]]);
  env.port.close(NOT_FOUND);
  assert.deepEqual(reasons, [
    ["worker_start", "port_lost"],
    ["worker_start", "port_lost"],
  ]);
});

test("HOP debugger_detached event reaches the host frame", async (t) => {
  const env = await bootWorker(t);
  const { v, type, ...event } = readFixture("event_debugger_detached.json");
  assert.equal(env.mods.native.sendEvent({ ...event, client: CLIENT }), true);
  assert.deepEqual(env.port.posted.at(-1), {
    v,
    type,
    name: "debugger_detached",
    client: CLIENT,
    tab_ids: [12],
    reason: "canceled_by_user",
  });
});

test("HOP bind_result event reaches the host frame", async (t) => {
  const env = await bootWorker(t);
  const { v, type, ...event } = readFixture("event_bind_result_confirmed.json");
  assert.equal(env.mods.native.sendEvent({ ...event, client: CLIENT }), true);
  assert.deepEqual(env.port.posted.at(-1), { v, type, ...event, client: CLIENT });
  assert.equal(env.port.posted.at(-1).name, "bind_result");
});

test("after port loss and a new hello the old tab_id gets unknown_tab, and tab_open works", async (t) => {
  const env = await bootWorker(t, {
    after: ({ dispatch, store }) => {
      dispatch.registerTool("tab_open", tabOpenTool(store, 20));
      dispatch.registerTool("navigate", okTool);
    },
  });
  env.port.deliver(daemonHello());
  env.port.deliver(request("open-1", "tab_open"));
  await flush();
  const oldTab = responseTo(env.port, "open-1").result.tab_id;
  env.port.deliver(request("nav-1", "navigate", { tab_id: oldTab }));
  await flush();
  assert.equal(responseTo(env.port, "nav-1").ok, true);

  env.port.close();
  await tick(env, 1_000);
  env.port.deliver(daemonHello());
  env.port.deliver(request("nav-2", "navigate", { tab_id: oldTab }));
  await flush();
  assert.equal(responseTo(env.port, "nav-2").error.code, "unknown_tab");

  env.port.deliver(request("open-2", "tab_open"));
  await flush();
  const newTab = responseTo(env.port, "open-2").result.tab_id;
  env.port.deliver(request("nav-3", "navigate", { tab_id: newTab }));
  await flush();
  assert.equal(responseTo(env.port, "nav-3").ok, true);
});

test("the fake port collects a frame that breaks the schema", async (t) => {
  const { chrome, port } = await bootWorker(t);
  port.postMessage({ v: PROTOCOL_VERSION, type: "notify" });
  assert.equal(chrome.badFrames.length, 1);
  chrome.badFrames.length = 0;
});

// --- "Try again" of the block "LBA program" (#486; plan 7.2, rule E11)

const RETRY = { type: "host_retry" };

// A worker with no registration, after the two tries of the start. `options` stays the
// options object of the fake, which reads hostMissing at each connectNative call.
async function bootUnregistered(t: TestContext) {
  const options: { hostMissing?: string } = { hostMissing: NOT_FOUND };
  const chrome = fakeChrome(options);
  const env = await bootWorker(t, { chrome });
  await tick(env, 1_000);
  assert.equal(chrome.connects.length, 2, "the two tries of the start");
  assert.deepEqual(Object.keys(chrome.storage.session.data.host_error).sort(), ["at", "message"]);
  return { env, chrome, options };
}

test("a host_retry message connects one more time at once, host_error has trying until the fake reports the fault, then the fault text with no trying, and no connect follows before the next alarm", async (t) => {
  const { env, chrome } = await bootUnregistered(t);
  // The stored fault at the moment of each connectNative call from here.
  const atConnect: any[] = [];
  const connectNative = chrome.runtime.connectNative;
  chrome.runtime.connectNative = (name: string) => {
    atConnect.push(structuredClone(chrome.storage.session.data.host_error));
    return connectNative(name);
  };

  await chrome.runtime.sendMessage(RETRY);
  // No timer moves here. The fake closes the port one pass after the call, and the fault
  // write takes one more, so the pass that shows the call still has the mark.
  for (let pass = 0; pass < 64 && chrome.connects.length < 3; pass++) await flush(1);
  assert.equal(chrome.connects.length, 3);
  assert.equal(atConnect.length, 1);
  assert.equal(atConnect[0].message, NOT_FOUND);
  assert.equal(atConnect[0].trying, true);
  assert.equal(chrome.storage.session.data.host_error.trying, true);

  await flush();
  const stored = chrome.storage.session.data.host_error;
  assert.equal(stored.message, NOT_FOUND);
  assert.equal("trying" in stored, false);
  assert.ok(stored.at >= atConnect[0].at);

  // The timer of the try finds no port and writes nothing, and the try earns no retry.
  await tick(env, 120_000);
  assert.equal(chrome.connects.length, 3);
  assert.deepEqual(chrome.storage.session.data.host_error, stored);
  await fireAlarm(env);
  assert.equal(chrome.connects.length, 4);
});

test("a pressed try whose port stays open keeps host_error with trying before TRY_WAIT_MS and clears it at TRY_WAIT_MS", async (t) => {
  const { env, chrome, options } = await bootUnregistered(t);
  const { TRY_WAIT_MS } = env.mods.native;
  delete options.hostMissing; // The registration is there from here.

  await chrome.runtime.sendMessage(RETRY);
  await flush();
  assert.equal(chrome.connects.length, 3);
  assert.equal(env.port.closed, false);
  assert.equal(hellos(env.port).length, 1);

  await tick(env, TRY_WAIT_MS - 1);
  assert.equal(chrome.storage.session.data.host_error.message, NOT_FOUND);
  assert.equal(chrome.storage.session.data.host_error.trying, true);
  await tick(env, 1);
  assert.equal("host_error" in chrome.storage.session.data, false);
  assert.equal(chrome.connects.length, 3, "no Chrome start and no second port");
});

test("a second press owns the wait: the timer of the first press does not end it", async (t) => {
  const { env, chrome, options } = await bootUnregistered(t);
  const { TRY_WAIT_MS } = env.mods.native;
  delete options.hostMissing;

  await chrome.runtime.sendMessage(RETRY);
  await flush();
  await tick(env, TRY_WAIT_MS - 1);
  await chrome.runtime.sendMessage(RETRY);
  await flush();
  assert.equal(chrome.connects.length, 3, "a press with an open port connects nothing");

  await tick(env, 1); // The time of the first timer.
  assert.equal(chrome.storage.session.data.host_error.trying, true);
  await tick(env, TRY_WAIT_MS - 2);
  assert.equal(chrome.storage.session.data.host_error.trying, true);
  await tick(env, 1);
  assert.equal("host_error" in chrome.storage.session.data, false);
});

test("the timer of a failed try does not clear the fault for a port that the alarm opened inside the wait", async (t) => {
  const { env, chrome, options } = await bootUnregistered(t);
  const { TRY_WAIT_MS } = env.mods.native;

  await chrome.runtime.sendMessage(RETRY);
  await flush();
  assert.equal(chrome.connects.length, 3);
  assert.equal("trying" in chrome.storage.session.data.host_error, false);

  delete options.hostMissing; // The registration is there from here.
  await tick(env, TRY_WAIT_MS - 1);
  await fireAlarm(env);
  assert.equal(chrome.connects.length, 4, "the alarm opens a port 1 ms before the timer of the try");
  await tick(env, 1);
  assert.equal(chrome.storage.session.data.host_error.message, NOT_FOUND, "that port has not stayed open for the wait");
  await fireAlarm(env);
  assert.equal("host_error" in chrome.storage.session.data, false, "the rule of the alarm tick with an open port");
});
