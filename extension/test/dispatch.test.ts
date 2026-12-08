import assert from "node:assert/strict";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  EXTENSION_VERSION,
  FIRST_WINDOW,
  flush,
  innerStatus,
  never,
  NO_GROUP,
  okTool,
  ping,
  readFixture,
  request,
  responses,
  responseTo,
  tick,
  errorsLogged,
} from "./fake_chrome.ts";
import { FIXTURES_DIR, readJson, walkFixtures } from "./support.ts";

const LIMIT = 30_000;
const NO_TAB_FIX = "Call tab_open to get a new tab.";
const RETRY_FIX = "Call the tool again. If it fails again, tell the user.";
const TIMEOUT_FIX = "Call the tool again. If it times out again, tell the user.";
const OTHER = PROTOCOL_VERSION + 1; // The version of a later build.

function unknownTab(tab: unknown) {
  return {
    code: "unknown_tab",
    message: `tab ${JSON.stringify(tab)} is not in this client's agent tab set`,
    fix: NO_TAB_FIX,
    source: "builtin",
  };
}

// The two fixes of the extension, word for word (spec 17.6, Error codes; AM68).
const EXTENSION_OLDER_FIX =
  "Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome.";
const DAEMON_OLDER_FIX = "Ask the user to run the LBA install command again, then to start the MCP client again.";

// The S5 refusal of a daemon at protocol `daemon` with the release `release` of its hello, ""
// with none (E9). The extension is the first side (AM9).
function mismatch(daemon: number, release: string) {
  return {
    code: "protocol_mismatch",
    message: `version mismatch: the extension ${EXTENSION_VERSION} (protocol ${PROTOCOL_VERSION}), the daemon ${release || "unknown"} (protocol ${daemon})`,
    fix: daemon > PROTOCOL_VERSION ? EXTENSION_OLDER_FIX : DAEMON_OLDER_FIX,
    source: "builtin",
  };
}

// recorder gives a tool handler that keeps each call it gets.
function recorder() {
  const calls: any[] = [];
  const handler = async (call: any) => {
    calls.push(call);
    return { result: {} };
  };
  return { calls, handler };
}

// bootRecording starts a worker with one recording tool.
async function bootRecording(t: TestContext, tool: string) {
  const { calls, handler } = recorder();
  const env = await bootWorker(t, {
    after: ({ dispatch }) => dispatch.registerTool(tool, handler),
  });
  return { calls, env };
}

test("each row of the table reaches its consumer", async (t) => {
  const seen: unknown[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.onClientGone((client: string) => void seen.push(["client_gone", client]));
      dispatch.onClientUpdate((update: any) => void seen.push(["client_update", update.client]));
    },
  });
  // These replace the real ones.
  env.mods.dispatch.registerTool("act", async (call: any) => {
    seen.push(["tool", call.tool]);
    return { result: {} };
  });
  env.mods.dispatch.registerControl("bind_prompt", (call: any) => void seen.push(["control", call.name]));
  env.mods.dispatch.registerControl("set_tab_mode", (call: any) => void seen.push(["control", call.name]));
  const rows = [
    { fixture: "request_act.json", consumer: [["tool", "act"]] },
    { fixture: "event_hello_daemon.json", consumer: [["client_update", "<pid>"]] },
    { fixture: "event_client_gone.json", consumer: [["client_gone", "<pid>"]] },
    { fixture: "control_ping.json", consumer: [] },
    { fixture: "control_bind_prompt.json", consumer: [["control", "bind_prompt"]] },
    { fixture: "control_set_tab_mode.json", consumer: [["control", "set_tab_mode"]] },
  ];
  for (const { fixture, consumer } of rows) {
    seen.length = 0;
    const frame = readFixture(fixture);
    if (frame.id !== undefined) frame.id = fixture;
    env.port.deliver(frame);
    await flush();
    assert.deepEqual(seen, consumer, fixture);
    if (frame.id !== undefined) assert.equal(responseTo(env.port, fixture).ok, true, fixture);
  }
  assert.equal(responses(env.port).length, 4);
});

test("ping gets an answer with the same id", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(ping("ping-1"));
  assert.deepEqual(responseTo(env.port, "ping-1"), {
    v: PROTOCOL_VERSION,
    type: "response",
    ok: true,
    id: "ping-1",
    client: CLIENT,
    result: {},
  });
});

test("a request reaches its handler, and the response has the same id and client", async (t) => {
  const { calls, env } = await bootRecording(t, "act");
  env.port.deliver(request("req-1", "act", {}, { client: "777" }));
  await flush();
  assert.equal(calls.length, 1);
  const response = responseTo(env.port, "req-1");
  assert.equal(response.id, "req-1");
  assert.equal(response.client, "777");
});

test("HOP request reaches the handler with id, client, tool, args, inner", async (t) => {
  const { calls, handler } = recorder();
  const env = await bootWorker(t);
  env.mods.dispatch.registerTool("browser_status", handler); // Replaces the real one.
  env.port.deliver(innerStatus("req-1", { client: "777", args: { depth: 2 } }));
  await flush();
  assert.deepEqual(calls, [
    { id: "req-1", client: "777", tool: "browser_status", args: { depth: 2 }, inner: true, cdp: [] },
  ]);

  env.port.deliver(request("req-2", "browser_status"));
  await flush();
  assert.equal(calls[1].inner, false);
});

test("HOP bind_prompt args reach the handler, and the answer is generic", async (t) => {
  const calls: unknown[] = [];
  const env = await bootWorker(t);
  // Replaces the real one.
  env.mods.dispatch.registerControl("bind_prompt", (call: unknown) => void calls.push(call));
  const frame = { ...readFixture("control_bind_prompt.json"), id: "bind-1", client: "777" };
  env.port.deliver(frame);
  await flush();
  assert.deepEqual(calls, [{ id: "bind-1", client: "777", name: "bind_prompt", args: frame.args }]);
  assert.deepEqual(responseTo(env.port, "bind-1"), {
    v: PROTOCOL_VERSION,
    type: "response",
    ok: true,
    id: "bind-1",
    client: "777",
    result: {},
  });
});

test("HOP client_gone reaches every hook, each exactly once", async (t) => {
  const seen: string[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.onClientGone((client: string) => void seen.push(`a:${client}`));
      dispatch.onClientGone(async (client: string) => void seen.push(`b:${client}`));
      dispatch.onClientGone((client: string) => void seen.push(`c:${client}`));
    },
  });
  env.port.deliver(clientGone());
  // Hooks run in the arrival turn, so this check has no await before it.
  assert.deepEqual(seen, [`a:${CLIENT}`, `b:${CLIENT}`, `c:${CLIENT}`]);
  await flush();
  assert.equal(seen.length, 3);
});

test("HOP response carries id, client, and cdp", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("good", async () => ({ result: { a: 1 }, cdp: ["Page.navigate"] }));
      dispatch.registerTool("bad", async () => {
        throw new dispatch.ToolError(
          { code: "covered", message: "m", fix: "f", source: "builtin" },
          ["DOM.getBoxModel"],
        );
      });
    },
  });
  env.port.deliver(request("good-1", "good"));
  env.port.deliver(request("bad-1", "bad"));
  await flush();
  assert.deepEqual(responseTo(env.port, "good-1"), {
    v: PROTOCOL_VERSION,
    type: "response",
    ok: true,
    id: "good-1",
    client: CLIENT,
    result: { a: 1 },
    cdp: ["Page.navigate"],
  });
  assert.deepEqual(responseTo(env.port, "bad-1"), {
    v: PROTOCOL_VERSION,
    type: "response",
    ok: false,
    id: "bad-1",
    client: CLIENT,
    error: { code: "covered", message: "m", fix: "f", source: "builtin" },
    cdp: ["DOM.getBoxModel"],
  });
});

test("a frame with no client gets a response with no client key", async (t) => {
  const { calls, env } = await bootRecording(t, "act");
  env.port.deliver(request("req-1", "act", {}, { client: undefined }));
  env.port.deliver(ping("ping-1", { client: undefined }));
  await flush();
  assert.equal(calls[0].client, "");
  assert.equal("client" in responseTo(env.port, "req-1"), false);
  assert.equal("client" in responseTo(env.port, "ping-1"), false);
});

test("tab_id outside the set returns unknown_tab, and the handler does not run", async (t) => {
  const { calls, env } = await bootRecording(t, "navigate");
  await env.mods.store.addTab("other", 12);
  await env.mods.store.addTab(CLIENT, 13);

  env.port.deliver(request("foreign", "navigate", { tab_id: 12 }));
  env.port.deliver(request("nowhere", "navigate", { tab_id: 99 }));
  await flush();
  assert.deepEqual(responseTo(env.port, "foreign").error, unknownTab(12));
  assert.deepEqual(responseTo(env.port, "nowhere").error, unknownTab(99));
  assert.equal(calls.length, 0);

  env.port.deliver(request("own", "navigate", { tab_id: 13 }));
  await flush();
  assert.equal(responseTo(env.port, "own").ok, true);
  assert.equal(calls.length, 1);
});

test("unknown_tab has a fix that names tab_open and names no other tab", async (t) => {
  const env = await bootWorker(t);
  await env.mods.store.addTab(CLIENT, 13);
  env.port.deliver(request("r", "navigate", { tab_id: 99 }));
  await flush();
  const { message, fix } = responseTo(env.port, "r").error;
  assert.match(fix, /tab_open/);
  assert.doesNotMatch(fix, /\d/);
  assert.match(message, /tab 99 /);
  assert.doesNotMatch(message, /13/);
});

test("tab_id table: a bad value gets unknown_tab, and null and absent skip the check", async (t) => {
  const { calls, env } = await bootRecording(t, "x");
  for (const value of ["12", 1.5, -1, {}]) {
    const id = `bad-${JSON.stringify(value)}`;
    env.port.deliver(request(id, "x", { tab_id: value }));
    await flush();
    assert.deepEqual(responseTo(env.port, id).error, unknownTab(value));
  }
  assert.equal(calls.length, 0);

  env.port.deliver(request("null", "x", { tab_id: null }));
  env.port.deliver(request("absent", "x"));
  await flush();
  assert.equal(responseTo(env.port, "null").ok, true);
  assert.equal(responseTo(env.port, "absent").ok, true);
  assert.equal(calls.length, 2);
});

test("request with a higher v returns protocol_mismatch with both versions", async (t) => {
  const { calls, env } = await bootRecording(t, "x");
  env.port.deliver(request("r", "x", {}, { v: OTHER }));
  await flush();
  const { error } = responseTo(env.port, "r");
  assert.deepEqual(error, mismatch(OTHER, ""));
  // With no hello of the client the daemon has no release (E9), and the extension is older.
  assert.ok(error.message.includes(`the daemon unknown (protocol ${OTHER})`), error.message);
  assert.equal(error.fix, EXTENSION_OLDER_FIX);
  assert.equal(calls.length, 0);
});

test("request with a lower v names the install command in the fix", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(request("r", "x", {}, { v: PROTOCOL_VERSION - 1 }));
  await flush();
  const { error } = responseTo(env.port, "r");
  assert.deepEqual(error, mismatch(PROTOCOL_VERSION - 1, ""));
  assert.equal(error.fix, DAEMON_OLDER_FIX);
});

test("a request with a non-number v counts as version 0", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(request("r", "x", {}, { v: "1" }));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, mismatch(0, ""));
});

test("hello with another protocol_version and matching v refuses requests", async (t) => {
  const { calls, env } = await bootRecording(t, "x");
  env.port.deliver(daemonHello({ protocol_version: OTHER }));
  env.port.deliver(request("r", "x"));
  await flush();
  // The release of the fixture hello.
  assert.deepEqual(responseTo(env.port, "r").error, mismatch(OTHER, "0.5.0"));
  assert.equal(calls.length, 0);

  env.port.deliver(request("other-client", "x", {}, { client: "777" }));
  await flush();
  assert.equal(responseTo(env.port, "other-client").ok, true);
});

// Spec 17.6, S3 (AM13): the versions of a hello are read before any other field, so a
// hello of a later build with a new field and a changed field still gives the mismatch.
test("a hello of a later build with an unknown field and a changed field refuses requests and keeps the release", async (t) => {
  const { calls, env } = await bootRecording(t, "x");
  env.port.deliver(daemonHello({ protocol_version: OTHER, lba_version: "0.6.0", future: true, lists: 7 }));
  env.port.deliver(request("r", "x"));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, mismatch(OTHER, "0.6.0"));
  assert.equal(calls.length, 0);
  assert.deepEqual(errorsLogged(), []);
  assert.equal(env.mods.dispatch.daemonRelease(CLIENT), "0.6.0");

  // A build of protocol 4 or less sends no lba_version (E9).
  const { lba_version: _, ...old } = daemonHello({ protocol_version: PROTOCOL_VERSION - 1 });
  env.port.deliver(old);
  await flush();
  assert.equal(env.mods.dispatch.daemonRelease(CLIENT), "");
  assert.equal(env.mods.dispatch.daemonRelease("777"), "");
});

// Spec 17.6, S3 (AM40): v of a request is read before each other field.
test("a request of another v with a string tab_id and a string inner gets protocol_mismatch, not unknown_tab", async (t) => {
  const { calls, env } = await bootRecording(t, "x");
  env.port.deliver(request("r", "x", { tab_id: "12" }, { v: OTHER, inner: "yes" }));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, mismatch(OTHER, ""));
  assert.equal(calls.length, 0);
});

test("a repeat hello with the right version clears the mismatch", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => dispatch.registerTool("x", okTool),
  });
  env.port.deliver(daemonHello({ protocol_version: OTHER }));
  env.port.deliver(daemonHello());
  env.port.deliver(request("r", "x"));
  await flush();
  assert.equal(responseTo(env.port, "r").ok, true);
});

test("client_gone and link loss forget the hello version", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => dispatch.registerTool("x", okTool),
  });
  env.port.deliver(daemonHello({ protocol_version: OTHER }));
  env.port.deliver(clientGone());
  env.port.deliver(request("after-gone", "x"));
  await flush();
  assert.equal(responseTo(env.port, "after-gone").ok, true);

  env.port.deliver(daemonHello({ protocol_version: OTHER }));
  env.port.deliver(request("before-loss", "x"));
  await flush();
  assert.equal(responseTo(env.port, "before-loss").ok, false);
  env.port.close();
  await tick(env, 1_000);
  env.port.deliver(request("after-loss", "x"));
  await flush();
  assert.equal(responseTo(env.port, "after-loss").ok, true);
});

test("ping is answered under a mismatch", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ protocol_version: OTHER }));
  env.port.deliver(ping("hello-mismatch"));
  env.port.deliver(ping("v-mismatch", { v: OTHER }));
  assert.equal(responseTo(env.port, "hello-mismatch").ok, true);
  assert.equal(responseTo(env.port, "v-mismatch").ok, true);
});

test("inner browser_status returns protocol_mismatch under a mismatch", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ protocol_version: OTHER }));
  env.port.deliver(innerStatus("r"));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, mismatch(OTHER, "0.5.0"));
});

test("a mismatch stays open and each call gets the error", async (t) => {
  const env = await bootWorker(t);
  for (const id of ["a", "b", "c"]) {
    env.port.deliver(request(id, "x", {}, { v: OTHER }));
    await tick(env, 1_000);
    assert.deepEqual(responseTo(env.port, id).error, mismatch(OTHER, ""));
  }
  assert.equal(env.chrome.ports.length, 1);
  assert.equal(env.port.closed, false);
});

// AM9: the daemon test has the same literal for its side of the pair.
test("mismatchError gives the S5 text of the pair, with the extension first, the same text as the daemon (AM9)", async (t) => {
  const env = await bootWorker(t);
  const manifest = env.chrome.runtime.getManifest();
  env.chrome.runtime.getManifest = () => ({ ...manifest, version: "0.6.0" });
  assert.deepEqual(env.mods.dispatch.mismatchError(5, "0.5.0", 6), {
    code: "protocol_mismatch",
    message: "version mismatch: the extension 0.6.0 (protocol 6), the daemon 0.5.0 (protocol 5)",
    fix: "Ask the user to run the LBA install command again, then to start the MCP client again.",
    source: "builtin",
  });
});

test("a request with no id is dropped", async (t) => {
  const { calls, handler } = recorder();
  const started: unknown[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("x", handler);
      dispatch.onCall((event: unknown) => void started.push(event));
    },
  });
  env.port.deliver(request("", "x"));
  env.port.deliver(request("r", "x", {}, { id: undefined }));
  env.port.deliver(request("r", "x", {}, { id: 7 }));
  await flush();
  assert.deepEqual(responses(env.port), []);
  assert.deepEqual(calls, []);
  assert.deepEqual(started, []);
});

test("a control with no id is dropped", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(ping("x", { id: undefined }));
  env.port.deliver(ping(""));
  await flush();
  assert.deepEqual(responses(env.port), []);
});

test("unknown tool returns cdp_error", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(request("r", "nope"));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, {
    code: "cdp_error",
    message: 'no handler for tool "nope"',
    fix: "Call a tool that the extension has.",
    source: "builtin",
  });
});

test("unknown control returns cdp_error", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(ping("r", { name: "nope" }));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, {
    code: "cdp_error",
    message: 'no handler for control "nope"',
    fix: "Send a control that the extension has.",
    source: "builtin",
  });
});

// worker.ts registers the handler of #262 (tab_mode.ts): the fixture names tab 12, which is in
// no set of its client, so the real handler answers unknown_tab, and a tab of the set gets the
// empty result. tab_mode.test.ts has the rest of the control.
test("set_tab_mode reaches the handler of tab_mode.ts: unknown_tab for a tab of no set, and an empty result for a tab of the set", async (t) => {
  const env = await bootWorker(t);
  const fixture = readFixture("control_set_tab_mode.json");
  env.port.deliver({ ...fixture, id: "r" });
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, unknownTab(fixture.args.tab_id));

  env.chrome.tabs.state.set(fixture.args.tab_id, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: "http://127.0.0.1:8765/m22/plain-a.html", status: "complete" });
  await env.mods.store.addTab(fixture.client, fixture.args.tab_id);
  env.port.deliver({ ...fixture, id: "r2" });
  await flush();
  const answer = responseTo(env.port, "r2");
  assert.equal(answer.ok, true, JSON.stringify(answer.error));
  assert.deepEqual(answer.result, {});
});

test("garbage frames are ignored", async (t) => {
  const seen: unknown[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.onClientGone((client: string) => void seen.push(client));
      dispatch.onClientUpdate((update: unknown) => void seen.push(update));
    },
  });
  const writes = env.chrome.storage.session.writes;
  const garbage = [
    null,
    "x",
    [],
    {},
    { type: "notify" },
    { v: PROTOCOL_VERSION, type: "event", name: "no_such_event", client: CLIENT },
    readFixture("response_ok.json"),
    readFixture("response_error.json"),
    readFixture("event_hello_host.json"),
    readFixture("event_hello_extension.json"),
    { ...daemonHello(), client: undefined },
    { ...clientGone(), client: undefined },
  ];
  for (const frame of garbage) env.port.deliver(frame);
  await flush();
  assert.deepEqual(responses(env.port), []);
  assert.deepEqual(seen, []);
  assert.equal(env.chrome.storage.session.writes, writes);
  assert.equal(env.port.closed, false);
});

test("every valid fixture dispatches without a throw", async (t) => {
  const env = await bootWorker(t);
  const { cases } = walkFixtures(FIXTURES_DIR);
  const envelopes = cases.filter((c) => c.bucket === "valid");
  assert.ok(envelopes.length > 0);
  let answered = 0;
  for (const c of envelopes) {
    const frame = readJson(join(FIXTURES_DIR, c.rel));
    if (frame.type === "request" || frame.type === "control") {
      frame.id = c.rel;
      answered++;
    }
    assert.doesNotThrow(() => env.port.deliver(frame), c.rel);
    await flush();
  }
  assert.equal(responses(env.port).length, answered);
});

test("missing args counts as empty", async (t) => {
  const { calls, env } = await bootRecording(t, "x");
  env.port.deliver(request("r1", "x", {}, { args: undefined }));
  env.port.deliver(request("r2", "x", {}, { args: "text" }));
  env.port.deliver(request("r3", "x", {}, { args: [1] }));
  await flush();
  assert.deepEqual(calls.map((call) => call.args), [{}, {}, {}]);
});

test("a handler that throws ToolError keeps its error and cdp", async (t) => {
  const error = { code: "stale_ref", message: "old ref", fix: "Call read_page.", source: "user" };
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("x", async () => {
        throw new dispatch.ToolError(error, ["Input.dispatchMouseEvent"]);
      });
    },
  });
  env.port.deliver(request("r", "x"));
  await flush();
  const response = responseTo(env.port, "r");
  assert.deepEqual(response.error, error);
  assert.deepEqual(response.cdp, ["Input.dispatchMouseEvent"]);
});

test("a handler that throws anything else returns cdp_error", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("error", async () => {
        throw new Error("boom");
      });
      dispatch.registerTool("text", async () => {
        throw "plain";
      });
      dispatch.registerTool("sync", () => {
        throw new Error("sync boom");
      });
    },
  });
  for (const tool of ["error", "text", "sync"]) env.port.deliver(request(tool, tool));
  await flush();
  const expected = { error: "boom", text: "plain", sync: "sync boom" };
  for (const [tool, message] of Object.entries(expected)) {
    const response = responseTo(env.port, tool);
    assert.deepEqual(response.error, { code: "cdp_error", message, fix: RETRY_FIX, source: "builtin" });
    assert.equal("cdp" in response, false);
  }
});

test("a throw and a result with no list keep the cdp list of the call", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("plain", async (call: any) => {
        call.cdp.push("DOM.getBoxModel");
        throw new Error("boom");
      });
      dispatch.registerTool("tool_error", async (call: any) => {
        call.cdp.push("Input.dispatchMouseEvent");
        const error = { code: "covered", message: "covered", fix: "Scroll.", source: "builtin" };
        throw new dispatch.ToolError(error);
      });
      dispatch.registerTool("ok", async (call: any) => {
        call.cdp.push("Page.navigate");
        return { result: {} };
      });
    },
  });
  for (const tool of ["plain", "tool_error", "ok"]) env.port.deliver(request(tool, tool));
  await flush();
  assert.deepEqual(responseTo(env.port, "plain").cdp, ["DOM.getBoxModel"]);
  assert.deepEqual(responseTo(env.port, "tool_error").cdp, ["Input.dispatchMouseEvent"]);
  assert.deepEqual(responseTo(env.port, "ok").cdp, ["Page.navigate"]);
});

test("a handler that throws with empty text gets the no-message text", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("error", async () => {
        throw new Error("");
      });
      dispatch.registerTool("text", async () => {
        throw "";
      });
    },
  });
  env.port.deliver(request("error", "error"));
  env.port.deliver(request("text", "text"));
  await flush();
  for (const id of ["error", "text"]) {
    assert.equal(responseTo(env.port, id).error.message, "the handler failed with no message");
  }
});

test("one tab runs in order", async (t) => {
  const gate = Promise.withResolvers<void>();
  const order: string[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("first", async () => {
        order.push("first start");
        await gate.promise;
        order.push("first end");
        return { result: {} };
      });
      dispatch.registerTool("second", async () => {
        order.push("second");
        return { result: {} };
      });
    },
  });
  await env.mods.store.addTab(CLIENT, 12);
  env.port.deliver(request("a", "first", { tab_id: 12 }));
  env.port.deliver(request("b", "second", { tab_id: 12 }));
  await flush();
  assert.deepEqual(order, ["first start"]);
  gate.resolve();
  await flush();
  assert.deepEqual(order, ["first start", "first end", "second"]);
  assert.deepEqual(responses(env.port).map((r) => r.id), ["a", "b"]);
});

test("two tabs run at once", async (t) => {
  const gates = new Map([
    [12, Promise.withResolvers<void>()],
    [13, Promise.withResolvers<void>()],
  ]);
  const started: number[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("slow", async (call: any) => {
        started.push(call.args.tab_id);
        await gates.get(call.args.tab_id)?.promise;
        return { result: {} };
      });
    },
  });
  await env.mods.store.addTab(CLIENT, 12);
  await env.mods.store.addTab(CLIENT, 13);
  env.port.deliver(request("a", "slow", { tab_id: 12 }));
  env.port.deliver(request("b", "slow", { tab_id: 13 }));
  await flush();
  assert.deepEqual(started.sort(), [12, 13]);
  gates.get(13)?.resolve();
  await flush();
  assert.deepEqual(responses(env.port).map((r) => r.id), ["b"]);
  gates.get(12)?.resolve();
  await flush();
  assert.deepEqual(responses(env.port).map((r) => r.id), ["b", "a"]);
});

test("ping is answered during a slow call", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => dispatch.registerTool("slow", never),
  });
  await env.mods.store.addTab(CLIENT, 12);
  env.port.deliver(request("a", "slow", { tab_id: 12 }));
  await flush();
  env.port.deliver(ping("p"));
  assert.equal(responseTo(env.port, "p").ok, true);
});

test("a queued tab_close makes the next navigate get unknown_tab", async (t) => {
  const gate = Promise.withResolvers<void>();
  const { calls, handler } = recorder();
  const env = await bootWorker(t, {
    after: ({ dispatch, store }) => {
      dispatch.registerTool("tab_close", async (call: any) => {
        await gate.promise;
        await store.removeTab(call.args.tab_id);
        return { result: {} };
      });
      dispatch.registerTool("navigate", handler);
    },
  });
  await env.mods.store.addTab(CLIENT, 12);
  env.port.deliver(request("close", "tab_close", { tab_id: 12 }));
  env.port.deliver(request("nav", "navigate", { tab_id: 12 }));
  await flush();
  gate.resolve();
  await flush();
  assert.equal(responseTo(env.port, "close").ok, true);
  assert.deepEqual(responseTo(env.port, "nav").error, unknownTab(12));
  assert.equal(calls.length, 0);
});

test("the limit returns timeout at 30 seconds, for a call with no tab_id", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => dispatch.registerTool("x", never),
  });
  env.port.deliver(request("r", "x"));
  await tick(env, LIMIT - 1);
  assert.deepEqual(responses(env.port), []);
  await tick(env, 1);
  const response = responseTo(env.port, "r");
  assert.deepEqual(response.error, {
    code: "timeout",
    message: "tool x did not finish in 30 seconds",
    fix: TIMEOUT_FIX,
    source: "builtin",
  });
  assert.equal("cdp" in response, false);
});

test("a control that hangs gets timeout at 30 seconds", async (t) => {
  const env = await bootWorker(t);
  env.mods.dispatch.registerControl("bind_prompt", never); // Replaces the real one.
  env.port.deliver({ ...readFixture("control_bind_prompt.json"), id: "r" });
  await tick(env, LIMIT - 1);
  assert.deepEqual(responses(env.port), []);
  await tick(env, 1);
  assert.deepEqual(responseTo(env.port, "r").error, {
    code: "timeout",
    message: "control bind_prompt did not finish in 30 seconds",
    fix: TIMEOUT_FIX,
    source: "builtin",
  });
});

test("a control handler that throws returns its error", async (t) => {
  const env = await bootWorker(t);
  // Replaces the real one.
  env.mods.dispatch.registerControl("bind_prompt", () => {
    throw new Error("no window");
  });
  env.port.deliver({ ...readFixture("control_bind_prompt.json"), id: "r" });
  await flush();
  assert.deepEqual(responseTo(env.port, "r").error, {
    code: "cdp_error",
    message: "no window",
    fix: RETRY_FIX,
    source: "builtin",
  });
});

test("the limit counts from arrival for a queued call", async (t) => {
  const started: string[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("hang", (call: any) => {
        started.push(call.id);
        return never();
      });
    },
  });
  await env.mods.store.addTab(CLIENT, 12);
  env.port.deliver(request("a", "hang", { tab_id: 12 }));
  await tick(env, 10_000);
  env.port.deliver(request("b", "hang", { tab_id: 12 }));
  await tick(env, LIMIT - 10_000);
  assert.equal(responseTo(env.port, "a").error.code, "timeout");
  assert.deepEqual(started, ["a", "b"]);
  assert.deepEqual(responses(env.port).map((r) => r.id), ["a"]);
  await tick(env, 9_999);
  assert.deepEqual(responses(env.port).map((r) => r.id), ["a"]);
  await tick(env, 1);
  assert.equal(responseTo(env.port, "b").error.code, "timeout");
});

test("a call whose limit passes in the queue never runs", async (t) => {
  const started: string[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("hang", (call: any) => {
        started.push(call.id);
        return never();
      });
    },
  });
  await env.mods.store.addTab(CLIENT, 12);
  env.port.deliver(request("a", "hang", { tab_id: 12 }));
  env.port.deliver(request("b", "hang", { tab_id: 12 }));
  await flush();
  await tick(env, LIMIT);
  assert.equal(responseTo(env.port, "a").error.code, "timeout");
  assert.equal(responseTo(env.port, "b").error.code, "timeout");
  assert.deepEqual(started, ["a"]);
});

test("a call whose limit passes during the owner check never runs", async (t) => {
  const { calls, env } = await bootRecording(t, "x");
  await env.mods.store.addTab(CLIENT, 12);
  const gate = Promise.withResolvers<void>();
  env.chrome.storage.session.gate = gate.promise;
  env.port.deliver(request("r", "x", { tab_id: 12 }));
  await flush();
  await tick(env, LIMIT);
  assert.equal(responseTo(env.port, "r").error.code, "timeout");
  env.chrome.storage.session.gate = null;
  gate.resolve();
  await flush();
  assert.equal(calls.length, 0);
  assert.equal(responses(env.port).length, 1);
});

test("the chain moves on after a timeout", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("hang", never);
      dispatch.registerTool("quick", okTool);
    },
  });
  await env.mods.store.addTab(CLIENT, 12);
  env.port.deliver(request("a", "hang", { tab_id: 12 }));
  await tick(env, LIMIT);
  env.port.deliver(request("b", "quick", { tab_id: 12 }));
  await flush();
  assert.equal(responseTo(env.port, "a").error.code, "timeout");
  assert.equal(responseTo(env.port, "b").ok, true);
});

test("a late result is dropped", async (t) => {
  const gate = Promise.withResolvers<{ result: object }>();
  const ends: unknown[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("x", () => gate.promise);
      dispatch.onCall((event: any) => {
        if (event.phase === "end") ends.push(event.response.id);
      });
    },
  });
  env.port.deliver(request("r", "x"));
  await tick(env, LIMIT);
  gate.resolve({ result: { late: true } });
  await flush();
  assert.equal(responseTo(env.port, "r").error.code, "timeout");
  assert.deepEqual(ends, ["r"]);
});

test("a timeout keeps the cdp list of the call", async (t) => {
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("x", (call: any) => {
        call.cdp.push("Page.navigate");
        return never();
      });
    },
  });
  env.port.deliver(request("r", "x"));
  await flush(); // The stop check reads the store before the handler runs.
  await tick(env, LIMIT);
  const response = responseTo(env.port, "r");
  assert.equal(response.error.code, "timeout");
  assert.deepEqual(response.cdp, ["Page.navigate"]);
});

// form_fill (#403; spec 17.5, Rules for each P1 tool, item 3; AM50, AM57): it races a dialog
// itself, as an act, so the dialog signal leaves it open, and a tab loss and a blocked load end it
// at once. It is no action of the new-tab rule and claims no download.
test("AM50 AM57 endForDialog leaves an open form_fill, as an act, and endForTab and endForBlock end it", async (t) => {
  const env = await bootWorker(t, { after: ({ dispatch }) => dispatch.registerTool("form_fill", never) });
  env.chrome.tabs.state.set(12, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: "http://127.0.0.1:8765/m4/form.html", status: "complete" });
  await env.mods.store.addTab(CLIENT, 12);
  const { downloadCalls, endForBlock, endForDialog, endForTab, openActions, openCalls } = env.mods.dispatch;
  const args = { tab_id: 12, fields: [], form_fill: [{ ref: "e1" }] };

  env.port.deliver(request("dialog", "form_fill", args));
  await flush();
  assert.deepEqual(openCalls(12).map(({ id }: any) => id), ["dialog"]);
  endForDialog(12, CLIENT, { type: "alert", message: "Hi" });
  await flush();
  assert.deepEqual(responses(env.port).filter(({ id }) => id === "dialog"), [], "the dialog signal leaves it open");
  assert.deepEqual(openActions(12), [], "no action of the new-tab rule");
  assert.deepEqual(downloadCalls(12, CLIENT), [], "no claim of a download");
  endForTab(12, unknownTab(12));
  await flush();
  assert.deepEqual(responseTo(env.port, "dialog").error, unknownTab(12));

  const blocked = readFixture("response_error_site_blocked.json").error;
  env.port.deliver(request("block", "form_fill", args));
  await flush();
  endForBlock(12, blocked);
  await flush();
  assert.deepEqual(responseTo(env.port, "block").error, blocked, "a form_fill that reached its handler ends at a blocked load");
});

test("client_gone marks the client gone before any hook runs", async (t) => {
  const seen: unknown[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch, store }) => {
      dispatch.onClientGone(async (client: string) => {
        const pending = [store.isGone(client), store.addTab(client, 12)];
        seen.push(...(await Promise.all(pending)));
      });
    },
  });
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(seen, [true, false]);
  assert.deepEqual(env.chrome.storage.session.data.gone, [CLIENT]);
});

test("client_gone then hello in one turn leaves the client not gone", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(clientGone());
  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.gone, []);
  assert.equal(await env.mods.store.addTab(CLIENT, 12), true);
});

test("a throwing client_gone hook does not stop the others", async (t) => {
  const seen: string[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.onClientGone(() => {
        throw new Error("hook failed");
      });
      dispatch.onClientGone(async () => {
        throw new Error("hook rejected");
      });
      dispatch.onClientGone((client: string) => void seen.push(client));
    },
  });
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(seen, [CLIENT]);
  assert.deepEqual(env.chrome.storage.session.data.gone, [CLIENT]);
});

test("onCall sees start and end, flags inner, and a throwing observer changes nothing", async (t) => {
  const events: any[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("x", okTool);
      dispatch.onCall(() => {
        throw new Error("observer failed");
      });
      dispatch.onCall((event: unknown) => void events.push(event));
    },
  });
  env.port.deliver(request("outer", "x"));
  env.port.deliver(request("inner", "x", {}, { inner: true }));
  await flush();

  assert.deepEqual(
    events.map((e) => [e.phase, e.call.id, e.call.inner]),
    [
      ["start", "outer", false],
      ["start", "inner", true],
      ["end", "outer", false],
      ["end", "inner", true],
    ],
  );
  assert.deepEqual(events[2].response, responseTo(env.port, "outer"));
  assert.deepEqual(events[3].response, responseTo(env.port, "inner"));
});

test("an observer that rejects changes nothing", async (t) => {
  const failure = new Error("observer rejected");
  const phases: string[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => {
      dispatch.registerTool("x", okTool);
      dispatch.onCall(async () => {
        throw failure;
      });
      dispatch.onCall((event: any) => void phases.push(event.phase));
    },
  });
  env.port.deliver(request("r", "x"));
  await flush();
  assert.equal(responseTo(env.port, "r").ok, true);
  assert.deepEqual(phases, ["start", "end"]);
  assert.deepEqual(errorsLogged(), [failure, failure]);
});

test("onCall sees a refused call end", async (t) => {
  const events: any[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => dispatch.onCall((event: unknown) => void events.push(event)),
  });
  env.port.deliver(request("r", "x", {}, { v: OTHER }));
  await flush();
  assert.deepEqual(events.map((e) => e.phase), ["start", "end"]);
  assert.equal(events[1].response.error.code, "protocol_mismatch");
});
