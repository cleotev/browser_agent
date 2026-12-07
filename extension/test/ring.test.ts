import assert from "node:assert/strict";
import { test } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { ACT_ACTIONS } from "../dist/proto.js";
import { RING_SIZE, hostOf, ringClientLost, ringEnd, ringLost, ringPromptEnd, ringStart } from "../dist/ring.js";
import {
  bootWorker,
  CLIENT,
  daemonHello,
  type Env,
  flush,
  innerStatus,
  never,
  okTool,
  request,
  responseTo,
  restart,
  tick,
} from "./fake_chrome.ts";
import { responded } from "./prompt_kit.ts";

const NOW = 1_000;
const LATER = 2_000;

const call = (id: string, extra: object = {}) =>
  ({ id, client: CLIENT, tool: "navigate", args: {}, inner: false, cdp: [], ...extra }) as any;
const ok = (id: string, result: object = {}) =>
  ({ v: PROTOCOL_VERSION, type: "response", ok: true, id, result }) as any;

const entry = (id: string, extra: object = {}) => ({
  id,
  client: CLIENT,
  client_name: "hermes",
  tool: "navigate",
  site: "",
  started_at: NOW,
  ended_at: null as number | null,
  status: "running" as const,
  code: null as string | null,
  ...extra,
});

const ended = (count: number) =>
  Array.from({ length: count }, (_, i) => entry(`old-${i}`, { status: "ok", ended_at: NOW }));

const HOSTS: [string, string][] = [
  ["https://a.example/path?q=1#top", "a.example"],
  ["http://a.example:8443/", "a.example:8443"],
  ["https://user:pass@a.example/", "a.example"],
  ["http://127.0.0.1:8765/text.html", "127.0.0.1:8765"],
];

test("hostOf gives only the host for each url form", () => {
  for (const [url, want] of HOSTS) assert.equal(hostOf(url), want, url);
});

test("hostOf gives empty text for a non-string, a bad url, and about:blank", () => {
  for (const url of [undefined, null, 7, {}, "", "not a url", "about:blank"]) {
    assert.equal(hostOf(url), "", String(url));
  }
});

// UI state C1: an act entry names its action, and still holds no args.
test("ringStart gives an act the action of its args, one of the eleven values", () => {
  assert.deepEqual([...ACT_ACTIONS], [
    "click",
    "double_click",
    "right_click",
    "hover",
    "type",
    "type_secret",
    "key",
    "scroll",
    "select",
    "drag",
    "dialog",
  ]);
  for (const action of ACT_ACTIONS) {
    const [entry] = ringStart([], call("a", { tool: "act", args: { action } }), {}, NOW);
    assert.equal(entry.action, action);
  }
});

test("ringStart gives no action for an unlisted value, a missing one, or another tool", () => {
  const rows = [
    call("a", { tool: "act", args: { action: "paste" } }),
    call("b", { tool: "act", args: { action: 5 } }),
    call("c", { tool: "act", args: {} }),
    call("d", { tool: "navigate", args: { action: "click" } }),
  ];
  for (const given of rows) {
    const [entry] = ringStart([], given, {}, NOW);
    assert.equal("action" in entry, false, given.id);
  }
});

// Plan 8.2, state C2 (#415): a record_gif entry names its op, for the tool cell "record_gif start",
// and holds no other value of its args.
test("ringStart gives a record_gif its op, start or stop, and no other value", () => {
  for (const op of ["start", "stop"]) {
    const [entry] = ringStart([], call("a", { tool: "record_gif", args: { tab_id: 12, op } }), {}, NOW);
    assert.equal(entry.action, op);
  }
  for (const op of ["pause", "click", 5, undefined]) {
    const [entry] = ringStart([], call("a", { tool: "record_gif", args: { tab_id: 12, op } }), {}, NOW);
    assert.equal("action" in entry, false, String(op));
  }
  const [other] = ringStart([], call("b", { tool: "navigate", args: { op: "start" } }), {}, NOW);
  assert.equal("action" in other, false, "only a record_gif keeps its op");
  const [act] = ringStart([], call("c", { tool: "act", args: { action: "stop" } }), {}, NOW);
  assert.equal("action" in act, false, "an act keeps only an act action");
});

// Plan 8.2, state C2 (#416): a clipboard entry names its op, for the tool cell "clipboard read",
// and holds no other value of its args: never the text of a write.
test("ringStart gives a clipboard its op, read or write, and no other value, and the entry holds no text", () => {
  for (const op of ["read", "write"]) {
    const [entry] = ringStart([], call("a", { tool: "clipboard", args: { tab_id: 12, op, text: "lba-clip-test" } }), {}, NOW);
    assert.equal(entry.action, op);
    assert.equal(JSON.stringify(entry).includes("lba-clip-test"), false, op);
  }
  for (const op of ["paste", "start", 5, undefined]) {
    const [entry] = ringStart([], call("a", { tool: "clipboard", args: { tab_id: 12, op } }), {}, NOW);
    assert.equal("action" in entry, false, String(op));
  }
  const [gif] = ringStart([], call("b", { tool: "record_gif", args: { op: "read" } }), {}, NOW);
  assert.equal("action" in gif, false, "a record_gif keeps only its own ops");
});

// Plan 6.2, V2, and spec 17.4, Secrets, item 15 (D55; #259): the slot `field` of a type_secret
// holds the key name only in the form of the daemon, and never the secret.
test("ringStart keeps the field of a type_secret in the key-name form only, and no secret", () => {
  const typed = (field: unknown, action = "type_secret") =>
    ringStart([], call("a", { tool: "act", args: { action, field, secret: { site: "a.example", value: "LBA-SECRET-7f3a" } } }), {}, NOW)[0];
  const kept = typed("Password");
  assert.equal(kept.action, "type_secret");
  assert.equal(kept.field, "Password");
  assert.equal(JSON.stringify(kept).includes("LBA-SECRET"), false, "no secret in the entry");
  for (const field of ["new PASSWORD 2", "user_name-2", "x".repeat(40)]) assert.equal(typed(field).field, field, field);
  for (const field of ["", "x".repeat(41), "pass:word", "Pass\nword", "Pässword", 7, undefined]) {
    assert.equal("field" in typed(field), false, String(field));
  }
  assert.equal("field" in typed("Password", "type"), false, "only a type_secret keeps it");
});

// Plan 8.2, state C2 (AM3; #403): one entry for a form_fill, whose `field` holds the key names of
// its secret fields, for the site cell "127.0.0.1:8371 · Username, Password".
const FORM_TEXTS = ["LBA-USER-7", "LBA-VALUE-1", "LBA-OPTION-1", "LBA-SECRET-7f3a"];
const formFill = (fields: unknown) =>
  call("a", { tool: "form_fill", args: { tab_id: 12, fields, form_fill: [{ ref: "e2", value: "LBA-VALUE-1" }, { ref: "e3", option: "LBA-OPTION-1" }] } });

test("ringStart keeps the key names of the secret fields of a form_fill in field, joined in field order, and no value, option, or secret", () => {
  const fields = [
    { index: 0, ref: "e1", field: "Username", secret: { site: "127.0.0.1:8371", value: "LBA-USER-7" } },
    { index: 1, ref: "e2", value: "LBA-VALUE-1" },
    { index: 2, ref: "e3", option: "LBA-OPTION-1" },
    { index: 3, ref: "e4", field: "pass:word", secret: { site: "127.0.0.1:8371", value: "LBA-SECRET-7f3a" } },
    { index: 4, ref: "e5", field: "Password", secret: { site: "127.0.0.1:8371", value: "LBA-SECRET-7f3a" } },
  ];
  const [entry] = ringStart([], formFill(fields), {}, NOW);
  assert.equal(entry.tool, "form_fill");
  assert.equal("action" in entry, false, "the tool cell is form_fill");
  assert.equal(entry.field, "Username, Password", "the key names in field order, and only in the key-name form");
  for (const text of FORM_TEXTS) assert.equal(JSON.stringify(entry).includes(text), false, text);
});

test("ringStart gives a form_fill with no secret field no field", () => {
  for (const fields of [[{ index: 0, ref: "e2", value: "Password" }, { index: 1, ref: "e3", option: "Password" }], [], undefined, "x", [null, 7]]) {
    assert.equal("field" in ringStart([], formFill(fields), {}, NOW)[0], false, JSON.stringify(fields));
  }
});

test("a form_fill end with a failed field stores status ok", () => {
  const started = ringStart([], formFill([{ index: 0, ref: "e5", field: "Password" }]), {}, NOW);
  const result = {
    tab_id: 12,
    page: { untrusted: true, url: "http://127.0.0.1:8371/m4/form.html", title: "LBA m4 form" },
    result: { ok: true, page_changed: false, generation: 3, fields: [{ index: 0, ref: "e5", ok: false, error: { code: "stale_ref", message: "The page changed since this ref was read." } }] },
  };
  const [entry] = ringEnd(started, formFill([]), ok("a", result), LATER);
  assert.deepEqual(
    { status: entry.status, code: entry.code, site: entry.site, field: entry.field, ended_at: entry.ended_at },
    { status: "ok", code: null, site: "127.0.0.1:8371", field: "Password", ended_at: LATER },
  );
});

// Plan 8.2, state C2 (AM25; #404; spec 17.5, Storage, item 2): the entry of a file_upload keeps
// the file name of its path in file, 80 code points at most, for the site cell
// "127.0.0.1:8765 · note.txt", and no folder of the path.
test("ringStart gives a file_upload the file name of its path, 80 code points at most, and no folder of the path", () => {
  const upload = (path: unknown, tool = "file_upload") =>
    ringStart([], call("a", { tool, args: { tab_id: 12, ref: "e1", path } }), {}, NOW)[0];
  const kept = upload("/Users/u/Documents/note.txt");
  assert.equal(kept.file, "note.txt");
  assert.equal("action" in kept, false, "the tool cell is file_upload");
  for (const part of ["Users", "Documents"]) assert.equal(JSON.stringify(kept).includes(part), false, part);
  assert.equal(upload(`/x/${"n".repeat(81)}`).file, "n".repeat(80), "a cut with no ellipsis");
  assert.equal(upload(`/x/${"a".repeat(79)}😀b`).file, `${"a".repeat(79)}😀`, "the code point at the border stays whole");
  assert.equal(upload("/x/a\\b.txt").file, "a\\b.txt", "a macOS file name can hold \\");
  for (const path of [7, undefined, "/x/folder/"]) assert.equal("file" in upload(path), false, String(path));
  assert.equal("file" in upload("/x/note.txt", "act"), false, "only a file_upload keeps it");
});

test("ringStart at 199 entries keeps all 200", () => {
  const ring = ringStart(ended(RING_SIZE - 1), call("new"), {}, NOW);
  assert.equal(ring.length, 200);
  assert.equal(ring[0].id, "old-0");
  assert.equal(ring.at(-1)?.id, "new");
});

test("ringStart at 200 entries drops the oldest and keeps 200", () => {
  const ring = ringStart(ended(RING_SIZE), call("new"), {}, NOW);
  assert.equal(ring.length, 200);
  assert.equal(ring[0].id, "old-1");
  assert.equal(ring.at(-1)?.id, "new");
});

test("ringEnd of an evicted id returns the same array", () => {
  const ring = ended(RING_SIZE);
  assert.equal(ringEnd(ring, call("evicted"), ok("evicted"), LATER), ring);
});

test("ringEnd matches the client as well as the id", () => {
  const ring = [entry("same", { client: "777" })];
  assert.equal(ringEnd(ring, call("same"), ok("same"), LATER), ring);
});

test("a late end keeps lost", () => {
  const lost = ringLost([entry("r")], LATER);
  assert.equal(lost[0].status, "lost");
  assert.equal(ringEnd(lost, call("r"), ok("r"), LATER + 1), lost);
});

test("ringLost sets lost and the end time on running calls only", () => {
  const done = entry("done", { status: "ok", ended_at: NOW });
  assert.deepEqual(ringLost([done, entry("r")], LATER), [
    done,
    entry("r", { status: "lost", ended_at: LATER }),
  ]);
});

test("ringLost with no running call returns the same array", () => {
  const ring = ended(2);
  assert.equal(ringLost(ring, LATER), ring);
});

const LIMIT = 30_000;

const ringOf = (env: Env) => env.chrome.storage.session.data.call_ring;

async function bootTool(t: any, tool: string, handler: (call: any) => Promise<unknown>) {
  return bootWorker(t, { after: ({ dispatch }) => dispatch.registerTool(tool, handler) });
}

test("the worker writes the ring with no panel open", async (t) => {
  const gate = Promise.withResolvers<{ result: object }>();
  const env = await bootTool(t, "navigate", () => gate.promise);
  assert.equal(env.chrome.panels.size, 0);

  env.port.deliver(request("r", "navigate"));
  await flush();
  assert.deepEqual(
    ringOf(env).map(({ id, status }: any) => [id, status]),
    [["r", "running"]],
  );

  gate.resolve({ result: {} });
  await flush();
  assert.deepEqual(
    ringOf(env).map(({ id, status }: any) => [id, status]),
    [["r", "ok"]],
  );
  assert.equal(typeof ringOf(env)[0].ended_at, "number");
});

test("start and end in one turn leave one ended entry", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(request("r", "navigate", {}, { v: 99 }));
  await flush();
  assert.equal(responseTo(env.port, "r").error.code, "protocol_mismatch");
  assert.deepEqual(
    ringOf(env).map(({ id, status, code }: any) => [id, status, code]),
    [["r", "error", "protocol_mismatch"]],
  );
});

test("an inner request writes no ring entry", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  assert.equal(responseTo(env.port, "r").ok, true);
  assert.equal("call_ring" in env.chrome.storage.session.data, false);
});

test("an entry holds the host and no args, path, or query", async (t) => {
  const env = await bootTool(t, "navigate", never);
  const url = "https://a.example:8443/private/path?token=hidden#part";
  env.port.deliver(request("r", "navigate", { url, text: "typed words" }));
  await flush();

  const [entry] = ringOf(env);
  assert.equal(entry.site, "a.example:8443");
  assert.deepEqual(Object.keys(entry).sort(), [
    "client",
    "client_name",
    "code",
    "ended_at",
    "id",
    "site",
    "started_at",
    "status",
    "tool",
  ]);
  for (const part of ["private", "hidden", "part", "typed"]) {
    assert.equal(JSON.stringify(ringOf(env)).includes(part), false, part);
  }
});

test("an act click entry has action click and no args", async (t) => {
  const env = await bootTool(t, "act", never);
  const args = { tab_id: 12, action: "click", ref: "e17", modifiers: ["Shift"], quiet_ms: 900 };
  env.port.deliver(request("r", "act", args));
  await flush();

  const [entry] = ringOf(env);
  assert.equal(entry.tool, "act");
  assert.equal(entry.action, "click");
  assert.deepEqual(Object.keys(entry).sort(), [
    "action",
    "client",
    "client_name",
    "code",
    "ended_at",
    "id",
    "site",
    "started_at",
    "status",
    "tool",
  ]);
  for (const part of ["e17", "Shift", "900"]) {
    assert.equal(JSON.stringify(ringOf(env)).includes(part), false, part);
  }
});

test("the response page url gives the site", async (t) => {
  const page = { untrusted: true, url: "https://b.example/landing", title: "" };
  const env = await bootTool(t, "navigate", async () => ({ result: { page } }));
  env.port.deliver(request("r", "navigate", { url: "https://a.example/" }));
  await flush();
  assert.equal(ringOf(env)[0].site, "b.example");
});

test("a response page with no host keeps the site of the call", async (t) => {
  const page = { untrusted: true, url: "about:blank", title: "" };
  const env = await bootTool(t, "navigate", async () => ({ result: { page } }));
  env.port.deliver(request("r", "navigate", { url: "https://a.example/" }));
  await flush();
  assert.equal(ringOf(env)[0].site, "a.example");
});

test("an error response stores status error and the code", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(request("r", "navigate", { tab_id: 12 }));
  await flush();
  const [entry] = ringOf(env);
  assert.deepEqual([entry.status, entry.code], ["error", "unknown_tab"]);
});

test("a renamed client keeps the name its calls had", async (t) => {
  const env = await bootTool(t, "navigate", okTool);
  env.port.deliver(daemonHello({ client_name: "first" }));
  env.port.deliver(request("one", "navigate"));
  env.port.deliver(daemonHello({ client_name: "second" }));
  env.port.deliver(request("two", "navigate"));
  await flush();
  assert.deepEqual(
    ringOf(env).map(({ id, client, client_name }: any) => [id, client, client_name]),
    [
      ["one", CLIENT, "first"],
      ["two", CLIENT, "second"],
    ],
  );
});

test("a call with no client record has the name unknown", async (t) => {
  const env = await bootTool(t, "navigate", okTool);
  env.port.deliver(request("r", "navigate"));
  await flush();
  assert.equal(ringOf(env)[0].client_name, "unknown");
});

test("a failed ring write does not stop the call", async (t) => {
  const env = await bootTool(t, "navigate", okTool);
  env.chrome.storage.session.failSets = 1;
  env.port.deliver(request("r", "navigate"));
  await flush();
  assert.equal(responseTo(env.port, "r").ok, true);
});

test("a port loss marks running calls lost, and the timer end changes nothing", async (t) => {
  const env = await bootTool(t, "navigate", never);
  env.port.deliver(request("r", "navigate"));
  await flush();
  const port = env.port;

  port.close("Native host has exited.");
  await flush();
  const lost = ringOf(env);
  assert.equal(lost[0].status, "lost");
  assert.equal(typeof lost[0].ended_at, "number");

  await tick(env, LIMIT);
  assert.deepEqual(ringOf(env), lost);
  assert.equal(port.posted.some((frame) => frame.type === "response"), false);
});

test("a worker restart marks running calls lost and keeps the ring", async (t) => {
  const env = await bootTool(t, "navigate", never);
  env.mods.dispatch.registerTool("browser_status", okTool);
  env.port.deliver(request("done", "browser_status"));
  env.port.deliver(request("r", "navigate"));
  await flush();

  await restart(env);

  assert.deepEqual(
    ringOf(env).map(({ id, status }: any) => [id, status]),
    [
      ["done", "ok"],
      ["r", "lost"],
    ],
  );
});

// --- A call that waits on its prompt (#249; spec 17.4, Teardown and failure, the row "Log
// row waiting"; plan R17).

const asked = (id: string, prompt = "prompt-1") =>
  ({ v: PROTOCOL_VERSION, type: "response", ok: false, id, prompt: { id: prompt, kind: "site", rules: ["site"], source: "builtin", site: "a.example" } }) as any;

test("ringEnd of a response with prompt gives the status waiting with the prompt id and no end", () => {
  const ring = [entry("one")];
  assert.deepEqual(ringEnd(ring, call("one"), asked("one"), LATER), [entry("one", { status: "waiting", prompt: "prompt-1" })]);
});

test("ringPromptEnd removes the waiting entries of an allow and ends the others with the code", () => {
  const ring = [entry("one", { status: "waiting", prompt: "p" }), entry("two", { status: "waiting", prompt: "q" }), entry("three")];
  assert.deepEqual(ringPromptEnd(ring, "p", "allow", null, LATER), ring.slice(1));
  assert.deepEqual(ringPromptEnd(ring, "q", "decline", "site_not_allowed", LATER), [
    ring[0],
    entry("two", { status: "error", ended_at: LATER, code: "site_not_allowed" }),
    ring[2],
  ]);
  assert.equal(ringPromptEnd(ring, "none", "decline", null, LATER), ring, "no entry, no change");
});

test("ringLost and ringClientLost turn waiting entries to lost", () => {
  const waiting = entry("one", { status: "waiting", prompt: "p" });
  const other = entry("two", { client: "777", status: "waiting", prompt: "p" });
  assert.deepEqual(ringLost([waiting], LATER), [entry("one", { status: "lost", ended_at: LATER })]);
  assert.deepEqual(ringClientLost([waiting, other], CLIENT, LATER), [entry("one", { status: "lost", ended_at: LATER }), other]);
  assert.deepEqual(ringClientLost([other], CLIENT, LATER), [other]);
});

async function bootWaiting(t: any) {
  const env = await bootWorker(t, { after: ({ dispatch }) => dispatch.registerTool("read_page", okTool) });
  env.port.deliver(daemonHello());
  await flush();
  await env.mods.store.addTab(CLIENT, 12);
  env.mods.pipeline.steps.site = async () => ({
    ask: { kind: "site", part: "a.example", rules: ["site"], source: "builtin", site: "a.example", show: {} },
  });
  env.port.deliver(request("w-1", "read_page", { tab_id: 12 }));
  const { id } = (await responded(env, "w-1")).prompt;
  const ring = () => env.chrome.storage.session.data.call_ring;
  assert.deepEqual(
    ring().map(({ status, prompt }: any) => [status, prompt]),
    [["waiting", id]],
    "a response with prompt writes a waiting entry and no ring write throws",
  );
  return { env, id, ring };
}

test("a prompt_result with an error ends the waiting entry with its code", async (t) => {
  const { env, id, ring } = await bootWaiting(t);
  env.chrome.closeWindow(env.chrome.storage.session.data.prompt_window); // A decline.
  await flush();
  // The kind site of #252 gives the decline its error, and the entry ends with its code.
  assert.deepEqual(ring().map(({ status, code }: any) => [status, code]), [["error", "site_not_allowed"]]);

  // Other args, so the kept decline of w-1 does not answer it.
  env.port.deliver(request("w-2", "read_page", { tab_id: 12, filter: "all" }));
  const next = (await responded(env, "w-2")).prompt.id;
  assert.notEqual(next, id);
  await env.mods.stop.stop(); // prompt_result stopped, with the error stopped.
  await flush();
  assert.deepEqual([ring().at(-1).status, ring().at(-1).code], ["error", "stopped"]);
});

test("a worker start, a port loss, and a client_gone withdraw turn a waiting entry of the waiter to lost", async (t) => {
  for (const end of ["start", "port", "gone"]) {
    await t.test(end, async (t) => {
      const { env, ring } = await bootWaiting(t);
      if (end === "start") await restart(env);
      if (end === "port") env.port.close("Native host has exited.");
      if (end === "gone") env.port.deliver({ v: PROTOCOL_VERSION, type: "event", name: "client_gone", client: CLIENT });
      await flush();
      assert.deepEqual(ring().map(({ status, prompt }: any) => [status, prompt]), [["lost", undefined]]);
    });
  }
});
