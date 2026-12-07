import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { DETACHED_TEXT, EXT_DIR, notAttachedText } from "./support.ts";
import {
  answered,
  AUTO_ATTACH,
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  type DebuggerOp,
  type Env,
  fakeChrome,
  type FakeChrome,
  type FakePort,
  fireAlarm,
  FIRST_ATTACH,
  flush,
  FORBIDDEN_METHODS,
  hellos,
  never,
  readFixture,
  request,
  responseTo,
  restart,
  stepsAfter,
  tick,
  errorsLogged,
} from "./fake_chrome.ts";

const TAB = 12;
const OTHER_CLIENT = "777";
const METHOD = "Accessibility.getFullAXTree";
const BATCH_MS = 100;
const LIMIT_MS = 30_000;
const RETRY_DELAY_MS = 1_000;
const PAGE_TEXT = "the page says hunter2";
const RESTRICTED_FIX = "Call tab_open with an http or https url.";
const RESTRICTED_PAGE = {
  code: "not_attachable",
  message: "Chrome does not allow the debugger on this page.",
  fix: RESTRICTED_FIX,
  source: "builtin",
};

function detached(tabId: number) {
  return {
    code: "debugger_detached",
    message: `The debugger was detached from tab ${tabId}.`,
    fix: "Ask the user whether to go on, then call again.",
    source: "builtin",
  };
}

function unknownTab(tabId: number) {
  return {
    code: "unknown_tab",
    message: `tab ${tabId} is not in this client's agent tab set`,
    fix: "Call tab_open to get a new tab.",
    source: "builtin",
  };
}

type Session = {
  send(tabId: number, method: string, params?: object): Promise<any>;
  withDomain(tabId: number, domain: string, fn: () => Promise<any>, sessionId?: string): Promise<any>;
  withIntercept(tabId: number, fn: () => Promise<any>, sessionId?: string): Promise<any>;
};
type Probe = (session: Session, call: any) => Promise<any>;

const sendOne: Probe = async (session) => session.send(TAB, METHOD);

function sendTwice(go: Promise<void>): Probe {
  return async (session) => {
    await session.send(TAB, METHOD);
    await go;
    return session.send(TAB, METHOD);
  };
}

// bootCdp starts a worker that owns TAB, with each probe as a tool in a withCall.
// `send` is the default tool.
async function bootCdp(
  t: TestContext,
  probes: Record<string, Probe> = {},
  chrome: FakeChrome = fakeChrome(),
) {
  const env = await bootWorker(t, {
    chrome,
    before: ({ cdp, dispatch }) => {
      for (const [name, probe] of Object.entries({ send: sendOne, ...probes })) {
        dispatch.registerTool(name, (call: any) =>
          cdp.withCall(call, (session: Session) => probe(session, call)),
        );
      }
    },
  });
  await env.mods.store.addTab(CLIENT, TAB);
  return env;
}

// call delivers one request on TAB and returns its response.
async function call(env: Env, id: string, tool = "send") {
  env.port.deliver(request(id, tool, { tab_id: TAB }));
  await flush();
  return responseTo(env.port, id);
}

// attached runs the one attach of a call on tabs, so that each holds a link.
async function attached(env: Env, ...tabIds: number[]) {
  await Promise.all(tabIds.map((tabId) => env.mods.cdp.attach(CLIENT, tabId)));
}

// holdAttach makes every attach wait for the returned gate.
function holdAttach(env: Env) {
  const gate = Promise.withResolvers<void>();
  env.chrome.debugger.attachGate = gate.promise;
  return gate;
}

function directCall(id: string) {
  return { id, client: CLIENT, tool: "send", args: {}, inner: false, cdp: [] as string[] };
}

function detachEvents(port: FakePort) {
  return port.posted.filter((frame) => frame.type === "event" && frame.name === "debugger_detached");
}

function eventParts(port: FakePort) {
  return detachEvents(port).map(({ client, tab_ids, reason }) => ({ client, tab_ids, reason }));
}

function logged(env: Env, op: DebuggerOp) {
  return env.chrome.debugger.logged(op);
}

function loggedTabs(env: Env, op: DebuggerOp) {
  return env.chrome.debugger.loggedTabs(op);
}

// The commands that a probe sent, without the commands of each attach.
function probeCommands(env: Env) {
  return logged(env, "sendCommand").filter((entry) => !FIRST_ATTACH.includes(entry.method!));
}

function firstAttachLog(tabId: number) {
  return [
    { op: "sendCommand", tabId, method: "Page.enable", params: undefined },
    { op: "sendCommand", tabId, method: "Target.setAutoAttach", params: AUTO_ATTACH },
  ];
}

// --- Chain

test("HOP a send reaches sendCommand, and the result and the method reach the response", async (t) => {
  const tree = { nodes: [{ nodeId: "1", role: "button" }] };
  const env = await bootCdp(t, {
    tree: (session) => session.send(TAB, METHOD, { depth: 1 }),
  });
  env.chrome.debugger.results.set(METHOD, tree);

  const response = await call(env, "hop", "tree");

  assert.deepEqual(logged(env, "sendCommand"), [
    ...firstAttachLog(TAB),
    { op: "sendCommand", tabId: TAB, method: METHOD, params: { depth: 1 } },
  ]);
  assert.equal(response.ok, true);
  assert.deepEqual(response.result, tree);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);
});

test("HOP a Cancel reaches the native port as a debugger_detached frame", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);

  env.chrome.debugger.onDetach.fire({ tabId: TAB }, "canceled_by_user");
  await tick(env, BATCH_MS);

  assert.deepEqual(detachEvents(env.port), [
    { ...readFixture("event_debugger_detached.json"), client: CLIENT, tab_ids: [TAB] },
  ]);
});

// --- Happy path

test("the first send attaches with version 1.3 and later sends do not attach", async (t) => {
  const env = await bootCdp(t);
  await call(env, "one");
  await call(env, "two");
  assert.deepEqual(logged(env, "attach"), [{ op: "attach", tabId: TAB, version: "1.3" }]);
  assert.equal(probeCommands(env).length, 2);
});

test("each sent command appears once in the list, in order", async (t) => {
  const env = await bootCdp(t, {
    many: async (session) => {
      await session.send(TAB, "DOM.getDocument");
      await session.send(TAB, "DOM.getBoxModel");
      await session.send(TAB, "DOM.getDocument");
      await session.send(TAB, "Input.dispatchMouseEvent");
      return {};
    },
  });
  const response = await call(env, "many", "many");
  assert.deepEqual(response.cdp, [
    ...FIRST_ATTACH,
    "DOM.getDocument",
    "DOM.getBoxModel",
    "DOM.getDocument",
    "Input.dispatchMouseEvent",
  ]);
  assert.equal(probeCommands(env).length, 4);
});

test("chrome.debugger.attach is not in the list", async (t) => {
  const env = await bootCdp(t);
  const response = await call(env, "first");
  assert.equal(logged(env, "attach").length, 1);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);
});

test("withCall returns the result and the list", async (t) => {
  const env = await bootCdp(t);
  const given = directCall("direct");
  const out = await env.mods.cdp.withCall(given, async (session: Session) => {
    await session.send(TAB, METHOD);
    return "the result";
  });
  assert.deepEqual(out, { result: "the result", cdp: [...FIRST_ATTACH, METHOD] });

  out.cdp.push("changed");
  assert.deepEqual(given.cdp, [...FIRST_ATTACH, METHOD], "the returned list is a copy");
});

// The commands of the attach go into the list of the call that last sent on the tab.
test("two concurrent first calls attach once, and the list of the later call holds the commands of the attach", async (t) => {
  const env = await bootCdp(t);
  const gate = holdAttach(env);
  const one = env.mods.cdp.withCall(directCall("one"), async (session: Session) => {
    await session.send(TAB, "DOM.getDocument");
    return 1;
  });
  const two = env.mods.cdp.withCall(directCall("two"), async (session: Session) => {
    await session.send(TAB, "DOM.getBoxModel");
    return 2;
  });
  await flush();
  assert.equal(logged(env, "attach").length, 1);
  assert.equal(logged(env, "sendCommand").length, 0, "no command before the attach lands");

  gate.resolve();
  assert.deepEqual(await one, { result: 1, cdp: ["DOM.getDocument"] });
  assert.deepEqual(await two, { result: 2, cdp: [...FIRST_ATTACH, "DOM.getBoxModel"] });
  assert.equal(logged(env, "attach").length, 1);
});

// --- Missing or empty

test("a command with no params sends no params", async (t) => {
  const env = await bootCdp(t);
  await call(env, "bare");
  assert.equal(logged(env, "sendCommand")[0].params, undefined);
});

test("a command with no result gives an empty object", async (t) => {
  const env = await bootCdp(t);
  const response = await call(env, "bare");
  assert.equal(response.ok, true);
  assert.deepEqual(response.result, {});
});

test("a call that sends nothing returns an empty list", async (t) => {
  const env = await bootCdp(t, { idle: async () => ({}) });
  const response = await call(env, "idle", "idle");
  assert.equal(response.ok, true);
  assert.deepEqual(response.cdp, []);
  assert.equal(logged(env, "attach").length, 0);
});

// --- Failure paths

test("a failed shared attach fails both calls and the next call attaches again", async (t) => {
  const env = await bootCdp(t);
  const gate = holdAttach(env);
  env.chrome.debugger.failNext("attach", "Cannot attach to this target.");
  const first = env.mods.cdp.withCall(directCall("one"), sendOne);
  const second = env.mods.cdp.withCall(directCall("two"), sendOne);
  await flush();
  gate.resolve();

  const outcomes = await Promise.allSettled([first, second]);
  assert.deepEqual(
    outcomes.map((outcome: any) => outcome.reason?.error),
    [RESTRICTED_PAGE, RESTRICTED_PAGE],
  );
  assert.equal(logged(env, "attach").length, 1);

  const next = await env.mods.cdp.withCall(directCall("three"), sendOne);
  assert.deepEqual(next.cdp, [...FIRST_ATTACH, METHOD]);
  assert.equal(logged(env, "attach").length, 2);
});

test("a throw after two sends keeps both in the response", async (t) => {
  const env = await bootCdp(t, {
    breaks: async (session) => {
      await session.send(TAB, "DOM.getDocument");
      await session.send(TAB, "DOM.getBoxModel");
      throw new Error("no box");
    },
  });
  const response = await call(env, "breaks", "breaks");
  assert.equal(response.ok, false);
  assert.equal(response.error.message, "no box");
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, "DOM.getDocument", "DOM.getBoxModel"]);
});

test("a handler past the limit keeps what it sent in the timeout response", async (t) => {
  const env = await bootCdp(t, {
    hangs: async (session) => {
      await session.send(TAB, METHOD);
      return never();
    },
  });
  env.port.deliver(request("hangs", "hangs", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS);
  const response = responseTo(env.port, "hangs");
  assert.equal(response.error.code, "timeout");
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);
});

test("a handler past the limit sends no command after its response", async (t) => {
  const go = Promise.withResolvers<void>();
  let given: any;
  let late: any;
  const env = await bootCdp(t, {
    twice: async (session, call) => {
      given = call;
      try {
        return await sendTwice(go.promise)(session, call);
      } catch (thrown) {
        late = thrown;
        throw thrown;
      }
    },
  });
  env.port.deliver(request("twice", "twice", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS);
  const response = responseTo(env.port, "twice");
  assert.equal(response.error.code, "timeout");
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);

  go.resolve();
  await flush();

  assert.equal(probeCommands(env).length, 1);
  assert.deepEqual(given.cdp, [...FIRST_ATTACH, METHOD], "the late send adds nothing to the list");
  assert.equal(late.error.code, "timeout");
});

test("a retry that passes the limit sends nothing", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.attached.delete(TAB);
  const gate = holdAttach(env);
  env.port.deliver(request("retry", "send", { tab_id: TAB }));
  await flush();
  assert.equal(logged(env, "attach").length, 2, "the retry attach is in flight");
  assert.equal(probeCommands(env).length, 1);

  await tick(env, LIMIT_MS);
  const response = responseTo(env.port, "retry");
  assert.equal(response.error.code, "timeout");
  assert.deepEqual(response.cdp, [METHOD]);
  gate.resolve();
  await flush();

  // The attach still sends its own commands, because the link stays for the next call.
  assert.equal(probeCommands(env).length, 1);
});

test("a first send past the limit does not attach", async (t) => {
  const go = Promise.withResolvers<void>();
  const env = await bootCdp(t, {
    late: async (session) => {
      await go.promise;
      return session.send(TAB, METHOD);
    },
  });
  env.port.deliver(request("late", "late", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS);
  assert.equal(responseTo(env.port, "late").error.code, "timeout");

  go.resolve();
  await flush();

  assert.equal(logged(env, "attach").length, 0);
  assert.equal(logged(env, "sendCommand").length, 0);
});

test("a command just before the limit still goes out", async (t) => {
  const go = Promise.withResolvers<void>();
  const env = await bootCdp(t, { twice: sendTwice(go.promise) });
  env.port.deliver(request("twice", "twice", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS - 1);

  go.resolve();
  await flush();

  const response = responseTo(env.port, "twice");
  assert.equal(response.ok, true);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD, METHOD]);
  assert.equal(probeCommands(env).length, 2);
});

// --- The off path of a domain (#401; spec 17.5, CDP, and Rules for each P1 tool, item 9)

test("UC15 a domain that a handler past the limit turned on goes off after its response, is not on its list, and the next enable on the tab goes out", async (t) => {
  let given: any;
  const env = await bootCdp(t, {
    past: (session, call) => {
      given = call;
      return session.withDomain(TAB, "Runtime", never);
    },
    inCall: (session) => session.withDomain(TAB, "Runtime", () => session.send(TAB, METHOD)),
    bySend: async (session) => {
      await session.send(TAB, "Log.enable");
      await session.send(TAB, "Log.disable");
      await session.send(TAB, "Log.enable");
      return session.send(TAB, "Log.disable");
    },
  });

  env.port.deliver(request("past", "past", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS);
  const past = responseTo(env.port, "past");
  assert.equal(past.error.code, "timeout");
  assert.deepEqual(past.cdp, [...FIRST_ATTACH, "Runtime.enable"]);
  assert.deepEqual(given.cdp, [...FIRST_ATTACH, "Runtime.enable"], "the off after the end adds nothing to the list");
  assert.deepEqual(probeCommands(env).map(({ method }) => method), ["Runtime.enable", "Runtime.disable"], "the off went out at the end");

  const next = await call(env, "next", "inCall");
  assert.equal(next.ok, true);
  assert.deepEqual(next.cdp, ["Runtime.enable", METHOD, "Runtime.disable"], "the enable goes out again, and both are on the list in order");

  const bySend = await call(env, "bySend", "bySend");
  assert.deepEqual(bySend.cdp, ["Log.enable", "Log.disable", "Log.enable", "Log.disable"], "a disable through send lets the next enable go out");

  assert.deepEqual(probeCommands(env).map(({ method }) => method), [
    "Runtime.enable", "Runtime.disable",
    "Runtime.enable", METHOD, "Runtime.disable",
    "Log.enable", "Log.disable", "Log.enable", "Log.disable",
  ]);
  // Only console_read may send it (spec 18.1, rule 1; D19). Each enable went out, and the
  // fake saw no second one (rule 3).
  assert.deepEqual(env.chrome.debugger.forbidden, ["Runtime.enable", "Runtime.enable"]);
  env.chrome.debugger.forbidden.length = 0;
});

test("UC26 a Stop during a withDomain sends the off once before the detach, and the late off of an old call does not end the domain of the next call", async (t) => {
  const gates = { a: Promise.withResolvers<void>(), b: Promise.withResolvers<void>(), s: Promise.withResolvers<void>() };
  // Each call turns its domain on and waits for the gate of its id.
  const waits = (domain: string): Probe => (session, call) =>
    session.withDomain(TAB, domain, async () => {
      await gates[call.id as keyof typeof gates].promise;
      return {};
    });
  const env = await bootCdp(t, { runtime: waits("Runtime"), network: waits("Network") });
  const count = (method: string) => probeCommands(env).filter((entry) => entry.method === method).length;

  // The holder: a passes the limit with its fn still running, and b turns Runtime on.
  env.port.deliver(request("a", "runtime", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS);
  assert.equal(responseTo(env.port, "a").error.code, "timeout");
  assert.equal(count("Runtime.disable"), 1, "the off of a goes out at its end");
  env.port.deliver(request("b", "runtime", { tab_id: TAB }));
  await flush();
  assert.equal(count("Runtime.enable"), 2, "b turns Runtime on again");

  gates.a.resolve();
  await flush();
  assert.equal(answered(env, "b"), false);
  assert.equal(count("Runtime.disable"), 1, "the late end of a sends no off while b holds Runtime");

  gates.b.resolve();
  await flush();
  assert.deepEqual(responseTo(env.port, "b").cdp, ["Runtime.enable", "Runtime.disable"]);
  assert.equal(count("Runtime.disable"), 2);
  // Only console_read may send it (spec 18.1, rule 1; D19).
  assert.deepEqual(env.chrome.debugger.forbidden, ["Runtime.enable", "Runtime.enable"]);
  env.chrome.debugger.forbidden.length = 0;

  // Stop: the off goes out at the end of the call, before the detach, and once.
  env.port.deliver(request("s", "network", { tab_id: TAB }));
  await flush();
  const from = env.chrome.debugger.log.length;
  await env.mods.stop.stop();
  await flush();
  const stopped = responseTo(env.port, "s");
  assert.equal(stopped.error.code, "stopped");
  assert.deepEqual(stopped.cdp, ["Network.enable"], "the off after the end is not on the list");
  assert.deepEqual(stepsAfter(env, from), ["Network.disable", "detach"]);

  gates.s.resolve();
  await flush();
  assert.deepEqual(stepsAfter(env, from), ["Network.disable", "detach"], "the end of fn after Stop sends no second off");
});

// --- The off path of the file chooser intercept (#404; spec 17.5, file_upload, item 4, and Rules
// for each P1 tool, item 9). Spec 10.1, rule 7: the holder rule lives in cdp.ts, and no gate row can
// hold one call past its limit while another call turns the intercept on.

const INTERCEPT = "Page.setInterceptFileChooserDialog";

test("#404 the intercept of a call past the limit goes off at its end and is not on its list, the late end of the old call sends no off while the next call holds the intercept, and a Stop sends the off once before the detach", async (t) => {
  const gates = { a: Promise.withResolvers<void>(), b: Promise.withResolvers<void>(), s: Promise.withResolvers<void>() };
  let given: any;
  const env = await bootCdp(t, {
    past: (session, call) => {
      given = call;
      return session.withIntercept(TAB, never);
    },
    inCall: (session) => session.withIntercept(TAB, () => session.send(TAB, METHOD)),
    // Each call turns the intercept on and waits for the gate of its id.
    held: (session, call) =>
      session.withIntercept(TAB, async () => {
        await gates[call.id as keyof typeof gates].promise;
        return {};
      }),
  });
  const intercepts = () => probeCommands(env).filter(({ method }) => method === INTERCEPT).map(({ params }) => params);
  const ON = { enabled: true };
  const OFF = { enabled: false };

  // Past the limit: the on is on the list, and the off goes out at the end, raw.
  env.port.deliver(request("past", "past", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS);
  const past = responseTo(env.port, "past");
  assert.equal(past.error.code, "timeout");
  assert.deepEqual(past.cdp, [...FIRST_ATTACH, INTERCEPT]);
  assert.deepEqual(given.cdp, [...FIRST_ATTACH, INTERCEPT], "the off after the end adds nothing to the list");
  assert.deepEqual(intercepts(), [ON, OFF], "the off went out at the end");

  // Inside a call: the on and the off are on the list, in order, around fn.
  const next = await call(env, "next", "inCall");
  assert.equal(next.ok, true);
  assert.deepEqual(next.cdp, [INTERCEPT, METHOD, INTERCEPT]);
  assert.deepEqual(probeCommands(env).slice(-3).map(({ method, params }) => [method, params]), [
    [INTERCEPT, ON],
    [METHOD, undefined],
    [INTERCEPT, OFF],
  ]);

  // The holder: a passes the limit with its fn still running, and b turns the intercept on.
  env.port.deliver(request("a", "held", { tab_id: TAB }));
  await flush();
  await tick(env, LIMIT_MS);
  assert.equal(responseTo(env.port, "a").error.code, "timeout");
  assert.deepEqual(intercepts().slice(4), [ON, OFF], "the off of a goes out at its end");
  env.port.deliver(request("b", "held", { tab_id: TAB }));
  await flush();
  assert.deepEqual(intercepts().slice(6), [ON], "b turns the intercept on again");

  gates.a.resolve();
  await flush();
  assert.equal(answered(env, "b"), false);
  assert.deepEqual(intercepts().slice(6), [ON], "the late end of a sends no off while b holds the intercept");

  gates.b.resolve();
  await flush();
  assert.deepEqual(responseTo(env.port, "b").cdp, [INTERCEPT, INTERCEPT]);
  assert.deepEqual(intercepts().slice(6), [ON, OFF]);

  // Stop: the off goes out at the end of the call, before the detach, and once.
  env.port.deliver(request("s", "held", { tab_id: TAB }));
  await flush();
  const from = env.chrome.debugger.log.length;
  await env.mods.stop.stop();
  await flush();
  const stopped = responseTo(env.port, "s");
  assert.equal(stopped.error.code, "stopped");
  assert.deepEqual(stopped.cdp, [INTERCEPT], "the off after the end is not on the list");
  assert.deepEqual(stepsAfter(env, from), [INTERCEPT, "detach"]);
  assert.deepEqual(env.chrome.debugger.log.at(-2)?.params, OFF);

  gates.s.resolve();
  await flush();
  assert.deepEqual(stepsAfter(env, from), [INTERCEPT, "detach"], "the end of fn after Stop sends no second off");
});

// Spec 10.1, rule 7: a stale link, where Chrome says "not attached" first, is a condition that a
// scratch Chrome cannot give on demand.
test("#404 an intercept on that send retries on a stale link keeps its holder, so the off goes out on the new link", async (t) => {
  const env = await bootCdp(t, {
    inCall: (session) => session.withIntercept(TAB, () => session.send(TAB, METHOD)),
  });
  await attached(env, TAB);
  env.chrome.debugger.attached.delete(TAB);

  const response = await call(env, "stale", "inCall");

  assert.equal(response.ok, true);
  assert.deepEqual(response.cdp, [INTERCEPT, ...FIRST_ATTACH, METHOD, INTERCEPT]);
  assert.deepEqual(loggedTabs(env, "attach"), [TAB, TAB]);
  assert.deepEqual(probeCommands(env).map(({ method, params }) => [method, params]), [
    [INTERCEPT, { enabled: true }], // Chrome says not attached.
    [INTERCEPT, { enabled: true }],
    [METHOD, undefined],
    [INTERCEPT, { enabled: false }],
  ]);
});

test("a failed command stays in the list", async (t) => {
  const env = await bootCdp(t);
  env.chrome.debugger.failMethod(METHOD, "No node with given id");
  const response = await call(env, "fails");
  assert.equal(response.error.code, "cdp_error");
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);
});

test("Debugger is not attached gives one attach and one retry, and the list holds the method once", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.results.set(METHOD, { nodes: [] });
  env.chrome.debugger.attached.delete(TAB);

  const response = await call(env, "stale");

  assert.equal(response.ok, true);
  assert.deepEqual(response.result, { nodes: [] });
  // The new link sends the commands of the attach again (spec 17.3, Reset).
  assert.deepEqual(response.cdp, [METHOD, ...FIRST_ATTACH]);
  assert.deepEqual(loggedTabs(env, "attach"), [TAB, TAB]);
  assert.equal(probeCommands(env).length, 2);
});

test("a second Debugger is not attached ends with debugger_detached and no third send", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.attached.delete(TAB);
  env.chrome.debugger.failMethod(METHOD, notAttachedText(TAB));
  env.chrome.debugger.failMethod(METHOD, notAttachedText(TAB));

  const response = await call(env, "stale");

  assert.deepEqual(response.error, detached(TAB));
  assert.deepEqual(response.cdp, [METHOD, ...FIRST_ATTACH]);
  assert.equal(probeCommands(env).length, 2);
  assert.equal(logged(env, "attach").length, 2);
});

test("a retry whose attach fails returns the attach error", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.attached.delete(TAB);
  env.chrome.debugger.failNext("attach", "Cannot attach to this target.");

  const response = await call(env, "stale");

  assert.deepEqual(response.error, RESTRICTED_PAGE);
  assert.deepEqual(response.cdp, [METHOD]);
  assert.equal(probeCommands(env).length, 1);
});

test("two calls on a stale link attach once", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.attached.delete(TAB);

  const out = await Promise.all([
    env.mods.cdp.withCall(directCall("one"), sendOne),
    env.mods.cdp.withCall(directCall("two"), sendOne),
  ]);

  // The call that last sent on the tab lists the commands of the new link.
  assert.deepEqual(out.map(({ cdp }) => cdp), [[METHOD], [METHOD, ...FIRST_ATTACH]]);
  assert.equal(logged(env, "attach").length, 2, "the first attach and one for both retries");
});

test("Detached while handling command with a live tab gives debugger_detached", async (t) => {
  const env = await bootCdp(t);
  env.chrome.debugger.failMethod(METHOD, DETACHED_TEXT);
  const response = await call(env, "cut");
  assert.deepEqual(response.error, detached(TAB));
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);
  assert.equal(probeCommands(env).length, 1, "this row does not retry");
});

test("Detached while handling command with a gone tab gives unknown_tab", async (t) => {
  const env = await bootCdp(t);
  env.chrome.tabs.closed.add(TAB);
  env.chrome.debugger.failMethod(METHOD, DETACHED_TEXT);
  const response = await call(env, "cut");
  assert.deepEqual(response.error, unknownTab(TAB));
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);
});

test("a rejection that lands before onDetach still gives the event", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.holdCommands = true;
  env.port.deliver(request("cut", "send", { tab_id: TAB }));
  await flush();

  env.chrome.debugger.rejectInFlight(TAB);
  await flush();
  assert.deepEqual(responseTo(env.port, "cut").error, detached(TAB));
  assert.deepEqual(detachEvents(env.port), []);

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await tick(env, BATCH_MS);
  assert.deepEqual(detachEvents(env.port).map((event) => event.tab_ids), [[TAB]]);
});

for (const form of ["plain", "json"] as const) {
  test(`an unmapped failure carries no Chrome text in the response, ${form} form`, async (t) => {
    const env = await bootCdp(t);
    env.chrome.debugger.failMethod(METHOD, PAGE_TEXT, form);
    const response = await call(env, "unmapped");
    assert.deepEqual(response.error, {
      code: "cdp_error",
      message: `Chrome refused ${METHOD}.`,
      fix: "Call the tool again. If it fails again, tell the user.",
      source: "builtin",
    });
    assert.doesNotMatch(JSON.stringify(response), /hunter2/);
    assert.deepEqual(errorsLogged(), [], "the raw text stays out of the log");
  });
}

test("UC16 a failed attach reaches the response with its code, source, and fix", async (t) => {
  const env = await bootCdp(t);

  env.chrome.debugger.failNext("attach", "Cannot access a chrome:// URL");
  const restricted = await call(env, "chrome");
  assert.deepEqual(restricted.error, RESTRICTED_PAGE);
  assert.equal("cdp" in restricted, false, "no command went out");

  env.chrome.debugger.failNext("attach", "Host access is restricted by policy.");
  const policy = await call(env, "policy");
  assert.deepEqual(policy.error, {
    code: "policy_restricted",
    message: "An organization policy blocks the debugger on this page.",
    fix: "Tell the user that the organization's ExtensionSettings policy blocks this page.",
    source: "organization",
  });
});

// --- Decision 5, the fence

test("a Cancel during a call refuses the retry and sends no attach", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.holdCommands = true;
  env.port.deliver(request("cut", "send", { tab_id: TAB }));
  await flush();

  env.chrome.debugger.lose(TAB, "canceled_by_user", notAttachedText(TAB));
  await flush();

  assert.deepEqual(responseTo(env.port, "cut").error, detached(TAB));
  assert.equal(logged(env, "attach").length, 1);
  assert.equal(probeCommands(env).length, 1);
});

test("a Cancel during a call refuses a first-use attach after the flush", async (t) => {
  const go = Promise.withResolvers<void>();
  const env = await bootCdp(t, {
    late: async (session) => {
      await go.promise;
      return session.send(TAB, METHOD);
    },
  });
  await attached(env, TAB);
  env.port.deliver(request("late", "late", { tab_id: TAB }));
  await flush();

  env.chrome.debugger.cancel();
  await tick(env, BATCH_MS);
  assert.equal(detachEvents(env.port).length, 1, "the batch has flushed");
  go.resolve();
  await flush();

  const response = responseTo(env.port, "late");
  assert.deepEqual(response.error, detached(TAB));
  assert.equal(logged(env, "attach").length, 1);
  assert.equal(probeCommands(env).length, 0);
});

test("a live target_closed during a call refuses the retry", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.holdCommands = true;
  env.port.deliver(request("cut", "send", { tab_id: TAB }));
  await flush();

  env.chrome.debugger.lose(TAB, "target_closed", notAttachedText(TAB));
  await flush();

  assert.deepEqual(responseTo(env.port, "cut").error, detached(TAB));
  assert.equal(logged(env, "attach").length, 1);
});

test("a call that waits on the tab chain through a Cancel gets debugger_detached", async (t) => {
  const go = Promise.withResolvers<void>();
  const env = await bootCdp(t, {
    late: async (session) => {
      await go.promise;
      return session.send(TAB, METHOD);
    },
  });
  await attached(env, TAB);
  env.port.deliver(request("late", "late", { tab_id: TAB }));
  env.port.deliver(request("queued", "send", { tab_id: TAB }));
  await flush();

  env.chrome.debugger.cancel();
  await tick(env, BATCH_MS);
  assert.equal(detachEvents(env.port).length, 1, "the batch has flushed");
  go.resolve();
  await flush();

  assert.deepEqual(responseTo(env.port, "queued").error, detached(TAB));
  assert.equal(logged(env, "attach").length, 1);
  assert.equal(probeCommands(env).length, 0);
});

test("a call in the 100 ms window gets debugger_detached and no attach", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.cancel();

  const response = await call(env, "window");

  assert.deepEqual(response.error, detached(TAB));
  assert.equal(logged(env, "attach").length, 1);
  assert.equal(probeCommands(env).length, 0);
  await tick(env, BATCH_MS);
  assert.equal(detachEvents(env.port).length, 1, "the event still goes out");
});

test("a call in the window on a closed tab gets unknown_tab", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.cancel();
  env.chrome.tabs.closed.add(TAB);

  const response = await call(env, "window");

  assert.deepEqual(response.error, unknownTab(TAB));
  assert.equal(logged(env, "attach").length, 1);
  await tick(env, BATCH_MS);
  assert.deepEqual(
    eventParts(env.port),
    [{ client: CLIENT, tab_ids: [TAB], reason: "canceled_by_user" }],
    "only target_closed asks whether the tab is alive",
  );
});

test("a new call after the flush attaches again", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.cancel();
  await tick(env, BATCH_MS);

  const response = await call(env, "after");

  assert.equal(response.ok, true);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, METHOD]);
  assert.equal(logged(env, "attach").length, 2);
  assert.ok(env.chrome.debugger.attached.has(TAB));
});

test("an onDetach during the retry attach detaches and refuses", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  const gate = holdAttach(env);
  env.chrome.debugger.attached.delete(TAB);
  env.port.deliver(request("retry", "send", { tab_id: TAB }));
  await flush();
  assert.equal(logged(env, "attach").length, 2, "the retry attach is in flight");

  env.chrome.debugger.onDetach.fire({ tabId: TAB }, "canceled_by_user");
  gate.resolve();
  await flush();

  assert.deepEqual(responseTo(env.port, "retry").error, detached(TAB));
  assert.equal(env.chrome.debugger.attached.has(TAB), false);
  assert.deepEqual(loggedTabs(env, "detach"), [TAB]);
  // The two commands of the first attach, then the probe, and nothing on the retry.
  assert.equal(logged(env, "sendCommand").length, 3, "no command goes out on that attach");
  assert.equal(probeCommands(env).length, 1);
});

// --- Detach events

test("one Cancel with two clients gives two events, each with its own client and tab ids", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.addTab(OTHER_CLIENT, 13);
  await env.mods.store.addTab(CLIENT, 14);
  await attached(env, TAB, 13, 14);

  env.chrome.debugger.cancel();
  await tick(env, BATCH_MS);

  assert.deepEqual(eventParts(env.port), [
    { client: CLIENT, tab_ids: [TAB, 14], reason: "canceled_by_user" },
    { client: OTHER_CLIENT, tab_ids: [13], reason: "canceled_by_user" },
  ]);
});

test("a client with no attached tab gets no event", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.addTab(OTHER_CLIENT, 13); // In a set, with no session.
  env.port.deliver(daemonHello({ client: "888" })); // No tab at all.
  await flush();
  await attached(env, TAB);

  env.chrome.debugger.cancel();
  await tick(env, BATCH_MS);

  assert.deepEqual(detachEvents(env.port).map((event) => event.client), [CLIENT]);
});

test("one Cancel with three tabs gives one event for the client", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.addTab(CLIENT, 13);
  await env.mods.store.addTab(CLIENT, 14);
  await attached(env, TAB, 13, 14);

  env.chrome.debugger.cancel();
  await tick(env, BATCH_MS);

  const events = detachEvents(env.port);
  assert.equal(events.length, 1);
  assert.deepEqual(events[0].tab_ids, [TAB, 13, 14]);
});

test("no event at 99 ms and one at 100 ms", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.cancel();

  await tick(env, BATCH_MS - 1);
  assert.deepEqual(detachEvents(env.port), []);
  await tick(env, 1);
  assert.equal(detachEvents(env.port).length, 1);
  assert.equal(env.mods.cdp.DETACH_BATCH_MS, BATCH_MS);
});

test("a detach in the window joins the batch, and one after the flush gives a second event", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.addTab(CLIENT, 13);
  await env.mods.store.addTab(CLIENT, 14);
  await attached(env, TAB, 13, 14);

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await tick(env, 60);
  env.chrome.debugger.lose(13, "canceled_by_user");
  await tick(env, BATCH_MS - 60); // The window runs from the first detach.
  assert.deepEqual(detachEvents(env.port).map((event) => event.tab_ids), [[TAB, 13]]);

  env.chrome.debugger.lose(14, "canceled_by_user");
  await tick(env, BATCH_MS);
  assert.deepEqual(detachEvents(env.port).map((event) => event.tab_ids), [[TAB, 13], [14]]);
});

test("target_closed with a live tab sends debugger_detached and the tab stays in the set", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);

  env.chrome.debugger.closeTarget(TAB);
  await tick(env, BATCH_MS);

  assert.deepEqual(eventParts(env.port), [
    { client: CLIENT, tab_ids: [TAB], reason: "target_closed" },
  ]);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [TAB]);
});

test("target_closed with a gone tab sends nothing", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);

  env.chrome.tabs.closed.add(TAB);
  env.chrome.debugger.closeTarget(TAB);
  await tick(env, BATCH_MS);

  assert.deepEqual(detachEvents(env.port), []);
  assert.deepEqual(errorsLogged(), []);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [TAB], "tabs.onRemoved owns the removal");
});

test("mixed reasons give two events for one client", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.addTab(CLIENT, 13);
  await attached(env, TAB, 13);

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  env.chrome.debugger.closeTarget(13);
  await tick(env, BATCH_MS);

  assert.deepEqual(eventParts(env.port), [
    { client: CLIENT, tab_ids: [TAB], reason: "canceled_by_user" },
    { client: CLIENT, tab_ids: [13], reason: "target_closed" },
  ]);
});

test("a tab with no owner gives no event", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.removeTab(TAB);
  await attached(env, TAB);

  env.chrome.debugger.closeTarget(TAB);
  await tick(env, BATCH_MS);

  assert.deepEqual(detachEvents(env.port), []);
});

test("onDetach for a tab not attached here does nothing", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.addTab(CLIENT, 13);
  await attached(env, TAB);
  const { onDetach } = env.chrome.debugger;

  onDetach.fire({ tabId: 13 }, "canceled_by_user"); // In a set, with no link.
  onDetach.fire({ targetId: "worker" }, "canceled_by_user");
  await tick(env, BATCH_MS);

  assert.deepEqual(detachEvents(env.port), []);
  assert.equal((await call(env, "still")).ok, true, "TAB keeps its link");
  assert.equal(logged(env, "attach").length, 1);
});

test("gone and live tabs in one batch give one event for the live tab", async (t) => {
  const env = await bootCdp(t);
  await env.mods.store.addTab(CLIENT, 13);
  await env.mods.store.addTab(CLIENT, 14);
  await attached(env, TAB, 13, 14);

  env.chrome.tabs.closed.add(TAB);
  env.chrome.debugger.closeTarget(TAB);
  env.chrome.debugger.closeTarget(13);
  env.chrome.tabs.closed.add(14);
  env.chrome.debugger.closeTarget(14);
  await tick(env, BATCH_MS);

  assert.deepEqual(detachEvents(env.port).map((event) => event.tab_ids), [[13]]);
  assert.deepEqual(errorsLogged(), []);
});

test("a lost port at the flush drops the event with no throw", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  const first = env.port;
  const gate = Promise.withResolvers<void>();
  env.chrome.storage.session.gate = gate.promise; // Holds the flush at its owner read.

  env.chrome.debugger.cancel();
  await tick(env, BATCH_MS);
  first.close("Native host has exited.");
  await flush();
  env.chrome.storage.session.gate = null;
  gate.resolve();
  await flush();
  await tick(env, RETRY_DELAY_MS);

  assert.equal(env.chrome.ports.length, 2);
  assert.deepEqual(detachEvents(first), []);
  assert.deepEqual(detachEvents(env.port), []);
  assert.deepEqual(errorsLogged(), []);
});

// --- Gone list

test("an attach for a client on the gone list does not run", async (t) => {
  const env = await bootCdp(t);
  env.port.deliver(clientGone());
  await flush();

  const response = await call(env, "gone");

  assert.deepEqual(response.error, unknownTab(TAB));
  assert.equal("cdp" in response, false);
  assert.equal(logged(env, "attach").length, 0);
});

for (const fires of [false, true]) {
  test(`a client gone during the attach is detached and refused, ownDetachFires ${fires}`, async (t) => {
    const env = await bootCdp(t);
    env.chrome.debugger.ownDetachFires = fires;
    const gate = holdAttach(env);
    env.port.deliver(request("gone", "send", { tab_id: TAB }));
    await flush();
    assert.equal(logged(env, "attach").length, 1);

    env.port.deliver(clientGone());
    await flush();
    gate.resolve();
    await flush();

    assert.deepEqual(responseTo(env.port, "gone").error, unknownTab(TAB));
    // dropClient's detach comes before the attach ends, so the second one ends the session.
    assert.deepEqual(loggedTabs(env, "detach"), [TAB, TAB]);
    assert.equal(env.chrome.debugger.attached.has(TAB), false);
    assert.equal(logged(env, "sendCommand").length, 0);
    await tick(env, BATCH_MS);
    assert.deepEqual(detachEvents(env.port), [], "this detach is the extension's own");
  });
}

test("a client back after hello attaches again", async (t) => {
  const env = await bootCdp(t);
  env.port.deliver(clientGone());
  await flush();
  assert.equal((await call(env, "gone")).ok, false);

  env.port.deliver(daemonHello());
  await flush();
  await env.mods.store.addTab(CLIENT, TAB); // client_gone dropped the set.
  const response = await call(env, "back");

  assert.equal(response.ok, true);
  assert.equal(logged(env, "attach").length, 1);
});

// --- Teardown

test("port loss detaches every attached tab and the tabs stay open", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB, 13);

  env.port.close("Native host has exited.");
  await flush();

  assert.deepEqual(loggedTabs(env, "detach").sort(), [TAB, 13]);
  assert.equal(env.chrome.debugger.attached.size, 0);
  assert.equal(env.chrome.tabs.closed.size, 0);
  assert.equal(env.chrome.debugger.logged("getTargets").length, 1, "only the worker start asks");
});

test("worker start detaches each attached target from getTargets", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB, 13);
  assert.equal(env.chrome.debugger.logged("getTargets").length, 1);

  await restart(env);

  assert.equal(env.chrome.debugger.logged("getTargets").length, 2);
  assert.deepEqual(loggedTabs(env, "detach").sort(), [TAB, 13]);
  assert.equal(env.chrome.debugger.attached.size, 0);
});

test("worker start skips targets that are not attached or have no tab id", async (t) => {
  const chrome = fakeChrome();
  chrome.debugger.extraTargets = [
    { attached: false, tabId: 20 },
    { attached: true }, // A worker target.
    { attached: false },
    { attached: true, tabId: 21 }, // A DevTools session, so the detach says not attached.
  ];
  await bootCdp(t, {}, chrome);

  assert.deepEqual(chrome.debugger.logged("detach").map((entry) => entry.tabId), [21]);
  assert.deepEqual(errorsLogged(), []);
});

test("a detach that says not attached counts as success", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.attached.delete(TAB);
  await env.mods.cdp.detachTab(TAB);
  assert.deepEqual(errorsLogged(), []);

  await attached(env, TAB);
  env.chrome.debugger.failNext("detach", "Debugger is not attached.", "json");
  await env.mods.cdp.detachTab(TAB);
  assert.deepEqual(errorsLogged(), []);

  await attached(env, 13);
  env.chrome.debugger.failNext("detach", "No tab with given id 13.");
  await env.mods.cdp.detachTab(13); // It never rejects.
  assert.equal(errorsLogged().length, 1, "any other failure is logged");
});

test("a failed getTargets does not stop connect", async (t) => {
  const chrome = fakeChrome();
  chrome.debugger.failNext("getTargets", "getTargets failed");
  const env = await bootCdp(t, {}, chrome);

  assert.equal(hellos(env.port).length, 1);
  assert.equal(errorsLogged().length, 1);

  await attached(env, TAB);
  chrome.debugger.failNext("getTargets", "getTargets failed");
  await env.mods.cdp.detachAll("worker_start");
  assert.deepEqual(loggedTabs(env, "detach"), [TAB], "the tabs it knows still detach");
});

test("an attach in flight at port loss detaches when it lands, for a client with no hello", async (t) => {
  const env = await bootCdp(t);
  const gate = holdAttach(env);
  const link = env.mods.cdp.attach(CLIENT, TAB);
  await flush();
  assert.equal(logged(env, "attach").length, 1);

  env.port.close("Native host has exited.");
  await flush();
  assert.deepEqual(await env.mods.store.getGone(), [], "markAllGone does not see this client");
  gate.resolve();

  await assert.rejects(link, { error: detached(TAB) });
  assert.equal(env.chrome.debugger.attached.has(TAB), false);
});

test("a batch waiting at port loss sends nothing on the next link", async (t) => {
  const env = await bootCdp(t);
  await attached(env, TAB);
  env.chrome.debugger.cancel();
  const first = env.port;

  first.close("Native host has exited.");
  await flush();
  await fireAlarm(env); // The next link is up before the batch timer ends.
  assert.equal(env.chrome.ports.length, 2);
  env.port.deliver(daemonHello());
  await flush();
  await env.mods.store.addTab(CLIENT, TAB);
  await tick(env, BATCH_MS);

  assert.deepEqual(detachEvents(first), []);
  assert.deepEqual(detachEvents(env.port), []);
});

test("after port loss the next send attaches again", async (t) => {
  const env = await bootCdp(t);
  env.port.deliver(daemonHello());
  await flush();
  await call(env, "before");

  env.port.close("Native host has exited.");
  await flush();
  await tick(env, RETRY_DELAY_MS);
  env.port.deliver(daemonHello());
  await flush();
  await env.mods.store.addTab(CLIENT, TAB);
  const response = await call(env, "after");

  assert.equal(response.ok, true);
  assert.equal(logged(env, "attach").length, 2);
  assert.ok(env.chrome.debugger.attached.has(TAB));
});

test("detachTab detaches and a later call attaches again", async (t) => {
  const env = await bootCdp(t);
  await call(env, "before");

  await env.mods.cdp.detachTab(TAB);
  assert.equal(env.chrome.debugger.attached.has(TAB), false);
  assert.deepEqual(loggedTabs(env, "detach"), [TAB]);

  const response = await call(env, "after");
  assert.equal(response.ok, true);
  assert.equal(logged(env, "attach").length, 2);
});

test("detachTab during an attach in flight leaves no session", async (t) => {
  const env = await bootCdp(t);
  const gate = holdAttach(env);
  const link = env.mods.cdp.attach(CLIENT, TAB);
  await flush();

  await env.mods.cdp.detachTab(TAB);
  gate.resolve();

  await assert.rejects(link, { error: detached(TAB) });
  assert.equal(env.chrome.debugger.attached.has(TAB), false);
});

test("a stale attach that lands leaves the session of a newer attach", async (t) => {
  const env = await bootCdp(t);
  const { debugger: debug } = env.chrome;
  const gate = Promise.withResolvers<void>();
  const realAttach = debug.attach;
  // Chrome runs calls in order, so detachTab ended this session before the newer attach.
  debug.attach = async () => {
    debug.attach = realAttach;
    await gate.promise;
  };
  const stale = env.mods.cdp.attach(CLIENT, TAB);
  await flush();

  await env.mods.cdp.detachTab(TAB);
  await env.mods.cdp.attach(CLIENT, TAB);
  gate.resolve();

  await assert.rejects(stale);
  assert.ok(debug.attached.has(TAB));
});

test("a failed read after the attach leaves no session", async (t) => {
  const env = await bootCdp(t);
  const { debugger: debug } = env.chrome;
  const realAttach = debug.attach;
  debug.attach = async (target: { tabId: number }, version: string) => {
    await realAttach(target, version);
    env.chrome.storage.session.failGets = 1;
  };

  await assert.rejects(env.mods.cdp.attach(CLIENT, TAB), { error: unknownTab(TAB) });
  assert.equal(debug.attached.has(TAB), false);
});

test("a call that saw detachTab does not attach again", async (t) => {
  const go = Promise.withResolvers<void>();
  const env = await bootCdp(t, {
    twice: sendTwice(go.promise),
  });
  env.port.deliver(request("twice", "twice", { tab_id: TAB }));
  await flush();

  await env.mods.cdp.detachTab(TAB);
  go.resolve();
  await flush();

  assert.deepEqual(responseTo(env.port, "twice").error, detached(TAB));
  assert.equal(logged(env, "attach").length, 1);
  assert.equal(env.chrome.debugger.attached.has(TAB), false);
});

test("a call that outlives port loss does not attach after the next hello", async (t) => {
  const go = Promise.withResolvers<void>();
  const env = await bootCdp(t, {
    twice: sendTwice(go.promise),
  });
  env.port.deliver(daemonHello());
  await flush();
  env.port.deliver(request("twice", "twice", { tab_id: TAB }));
  await flush();

  env.port.close("Native host has exited.");
  await flush();
  await tick(env, RETRY_DELAY_MS);
  env.port.deliver(daemonHello());
  await flush();
  go.resolve();
  await flush();

  assert.equal(logged(env, "attach").length, 1);
  assert.equal(env.chrome.debugger.attached.has(TAB), false);
});

for (const fires of [false, true]) {
  test(`own detach gives no event when ownDetachFires is ${fires}`, async (t) => {
    const env = await bootCdp(t);
    const { debugger: debug } = env.chrome;
    debug.ownDetachFires = fires;
    let seen = 0;
    debug.onDetach.addListener(() => void seen++);
    await env.mods.store.addTab(CLIENT, 13);
    await attached(env, TAB, 13);

    await env.mods.cdp.detachTab(TAB);
    await tick(env, BATCH_MS); // Before detachAll, which clears a waiting batch.
    assert.deepEqual(detachEvents(env.port), []);

    await env.mods.cdp.detachAll("port_lost");
    await tick(env, BATCH_MS);

    assert.equal(seen, fires ? 2 : 0, "the fake fired as set");
    assert.deepEqual(detachEvents(env.port), []);
    assert.equal(debug.attached.size, 0);

    const response = await call(env, "after");
    assert.equal(response.ok, true, "a call that starts after an own detach attaches again");
    assert.equal(logged(env, "attach").length, 3);
  });
}

// --- Forbidden methods

test("no source file sends a forbidden method", () => {
  const dist = join(EXT_DIR, "dist");
  const files = readdirSync(dist, { recursive: true, encoding: "utf8" }).filter((file) =>
    file.endsWith(".js"),
  );
  assert.ok(files.includes("cdp.js"));
  const quoted = new RegExp(`["'\`](${FORBIDDEN_METHODS.join("|").replaceAll(".", "\\.")})["'\`]`);
  for (const file of files) {
    assert.doesNotMatch(readFileSync(join(dist, file), "utf8"), quoted, file);
  }
});

test("the fake collects a forbidden method", async (t) => {
  const { chrome } = await bootWorker(t);
  chrome.debugger.attached.add(TAB);
  await chrome.debugger.sendCommand({ tabId: TAB }, "Runtime.enable");
  assert.deepEqual(chrome.debugger.forbidden, ["Runtime.enable"]);
  chrome.debugger.forbidden.length = 0;
});
