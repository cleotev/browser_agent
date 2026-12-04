// The check pipeline of #249 (spec 17.4, Order of the checks, Response with a prompt, and
// Grant and kept answer; plan 5.1, D8, D11, D17, A2, A13). The steps of the feature issues
// are stand-ins that the tests write.

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { callHash } from "../dist/prompts.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { CLIENT, commands, flush, responseTo, sayLists, tick } from "./fake_chrome.ts";
import {
  actType,
  answer,
  askOf,
  asking,
  bootPrompts,
  grants,
  KEEP_MS,
  LOCAL_URL,
  OTHER_CLIENT,
  OTHER_SITE,
  OTHER_TAB,
  own,
  promptOf,
  records,
  results,
  send,
  SITE,
  SITE_DECLINED,
  SITE_GRANT,
  TAB,
  TAB_GRANT,
} from "./prompt_kit.ts";
import { EXT_DIR } from "./support.ts";

const OTHER_PAGE_TAB = 31; // Of CLIENT, on a page that is not on a loopback host.
const ORDER = ["owner", "stop", "state", "dialog", "block", "site", "protected"];

// Each step records its name, then runs.
function recordSteps(env: any) {
  const order: string[] = [];
  const { steps } = env.mods.pipeline;
  for (const name of ORDER) {
    const step = steps[name];
    steps[name] = (context: any) => {
      order.push(name);
      return step(context);
    };
  }
  return order;
}

test("the steps run in the order owner, stop, state, dialog, block, site, protected, with no step guard (#264)", async (t) => {
  const env = await bootPrompts(t);
  assert.deepEqual(env.mods.pipeline.STEP_ORDER, ORDER);
  const order = recordSteps(env);

  const response = await send(env, "act", actType());

  assert.equal(response.ok, true);
  assert.deepEqual(order, ORDER);
  assert.equal(env.handled.length, 1);
});

test("a request with no tab meets stop, then block, site, and protected on its target", async (t) => {
  const env = await bootPrompts(t);
  const order = recordSteps(env);
  const targets: unknown[] = [];
  const site = env.mods.pipeline.steps.site;
  env.mods.pipeline.steps.site = (context: any) => {
    targets.push(context.target);
    return site(context);
  };

  assert.equal((await send(env, "tab_open", { url: LOCAL_URL })).ok, true);

  assert.deepEqual(order, ["stop", "block", "site", "protected"]);
  assert.deepEqual(targets, [LOCAL_URL]);
});

test("the step protected runs for navigate, tab_open, and each act, and not for a read tool", async (t) => {
  const env = await bootPrompts(t);
  const seen: string[] = [];
  env.mods.pipeline.steps.protected = async ({ call }: any) => {
    seen.push(call.args.action === undefined ? call.tool : `act ${call.args.action}`);
    return null;
  };
  await send(env, "navigate", { tab_id: TAB, url: LOCAL_URL });
  await send(env, "tab_open", { url: LOCAL_URL });
  for (const action of ["click", "type", "scroll", "select", "hover", "key", "dialog", "drag"]) {
    await send(env, "act", { tab_id: TAB, action, ref: "e1" });
  }
  for (const tool of ["read_page", "page_text", "find", "screenshot", "wait_for"]) {
    await send(env, tool, { tab_id: TAB });
  }
  assert.deepEqual(seen, [
    "navigate",
    "tab_open",
    "act click",
    "act type",
    "act scroll",
    "act select",
    "act hover",
    "act key",
    "act dialog",
    "act drag",
  ]);
});

test("a protected step that asks for act type gives a response with prompt, and the handler did not run", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.protected = asking(() => askOf("protected", "type:e1"));

  const prompt = promptOf(await send(env, "act", actType()));

  assert.equal(prompt.kind, "protected");
  assert.deepEqual(prompt.rules, ["pattern"]);
  assert.deepEqual(env.handled, []);
});

test("an ask gives ok false with the five prompt fields and no error, the record is stored, and no timer ends the call", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());

  const response = await send(env, "read_page", { tab_id: TAB }, CLIENT, "ask-1");

  assert.deepEqual(Object.keys(response).sort(), ["client", "id", "ok", "prompt", "type", "v"]);
  const prompt = promptOf(response);
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...SITE_GRANT });
  assert.match(prompt.id, /^[0-9a-f-]{36}$/);
  assert.deepEqual(env.handled, []);
  const [record] = records(env);
  assert.equal(record.id, prompt.id);
  assert.equal(record.key, `site:${SITE}`);
  const [waiter] = record.waiters;
  assert.equal(waiter.client, CLIENT);
  assert.equal(waiter.client_name, "hermes");
  assert.equal(waiter.tab_id, TAB);
  assert.equal(waiter.call, await callHash({ tool: "read_page", args: { tab_id: TAB } }));

  await tick(env, 30_000);
  assert.equal(responseTo(env.port, "ask-1").ok, false, "still the one response");
  assert.equal(records(env).length, 1);
});

test("a second client with the same key gets the same prompt id, one record with two waiters, and one window", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());

  const first = promptOf(await send(env, "read_page", { tab_id: TAB }));
  const second = promptOf(await send(env, "read_page", { tab_id: OTHER_TAB }, OTHER_CLIENT));
  const again = promptOf(await send(env, "read_page", { tab_id: TAB }));

  assert.equal(second.id, first.id);
  assert.equal(again.id, first.id);
  assert.equal(records(env).length, 1);
  assert.deepEqual(
    records(env)[0].waiters.map(({ client, tab_id }: any) => [client, tab_id]),
    [
      [CLIENT, TAB],
      [OTHER_CLIENT, OTHER_TAB],
    ],
    "a repeat of the first client adds no waiter",
  );
  assert.equal(env.chrome.windows.createCalls.length, 1);
});

test("after an allow once the same request reaches its handler with grant, and the next one asks again", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  const args = { tab_id: TAB };

  const prompt = promptOf(await send(env, "read_page", args));
  await answer(env, prompt.id, "allow", { choice: "once" });
  assert.equal(grants(env).length, 1);

  const ran = await send(env, "read_page", args);
  assert.equal(ran.ok, true);
  assert.deepEqual(ran.grant, SITE_GRANT);
  assert.equal(env.handled.length, 1);
  assert.deepEqual(grants(env), [], "the response with no prompt ends the grant");

  const next = promptOf(await send(env, "read_page", args));
  assert.notEqual(next.id, prompt.id);
  assert.equal(env.handled.length, 1);
});

test("a grant passes no other client, no other key, and no other args, and nothing after 120 seconds", async (t) => {
  const env = await bootPrompts(t);
  let part = SITE;
  env.mods.pipeline.steps.site = asking(() => askOf("site", part));
  const args = { url: LOCAL_URL };

  const prompt = promptOf(await send(env, "tab_open", args));
  await answer(env, prompt.id, "allow", { choice: "once" });

  promptOf(await send(env, "tab_open", args, OTHER_CLIENT));
  promptOf(await send(env, "tab_open", { url: `${LOCAL_URL}?other` }));
  part = OTHER_SITE;
  promptOf(await send(env, "tab_open", args));
  part = SITE;
  assert.equal(grants(env).length, 1, "the asks of the others left the grant");
  assert.deepEqual(env.handled, []);

  await tick(env, KEEP_MS);
  promptOf(await send(env, "tab_open", args));
  assert.deepEqual(env.handled, []);
});

test("a call that ends with a second prompt keeps its grant, and its third send passes both checks", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  env.mods.pipeline.steps.protected = asking(() => askOf("protected", "type:e1"));
  const args = actType();

  const site = promptOf(await send(env, "act", args));
  await answer(env, site.id, "allow", { choice: "once" });
  const guarded = promptOf(await send(env, "act", args));
  assert.equal(guarded.kind, "protected");
  assert.equal(grants(env).length, 1, "the site grant stays through the second prompt");

  await answer(env, guarded.id, "allow");
  const ran = await send(env, "act", args);

  assert.equal(ran.ok, true);
  assert.deepEqual(ran.grant, { kind: "protected", rules: ["pattern"], source: "builtin", site: SITE });
  assert.equal(env.handled.length, 1);
  assert.deepEqual(grants(env), [], "the response with no prompt ends both grants");
});

test("two checks of one call that read the same grant both pass", async (t) => {
  let env: any;
  env = await bootPrompts(t, {
    handler: async (call) => {
      await env.mods.pipeline.need(call, { ask: askOf() });
      return { result: {} };
    },
  });
  env.mods.pipeline.steps.site = asking(() => askOf());
  const args = { tab_id: TAB };

  const prompt = promptOf(await send(env, "read_page", args));
  await answer(env, prompt.id, "allow", { choice: "once" });
  const ran = await send(env, "read_page", args);

  assert.equal(ran.ok, true);
  assert.deepEqual(ran.grant, SITE_GRANT);
  assert.deepEqual(grants(env), []);
});

test("secret_site and act type_secret with one tab_id and ref have one hash, with any secret and any field", async () => {
  const site = await callHash({ tool: "secret_site", args: { tab_id: TAB, ref: "e4" } });
  const typed = (field: string, value: string) =>
    callHash({
      tool: "act",
      args: { tab_id: TAB, action: "type_secret", ref: "e4", field, secret: { site: SITE, value } },
    });
  assert.match(site, /^[0-9a-f]{64}$/);
  assert.equal(await typed("Password", "one"), site);
  assert.equal(await typed("PIN", "two"), site);
  assert.notEqual(await callHash({ tool: "secret_site", args: { tab_id: TAB, ref: "e5" } }), site);
  assert.notEqual(await callHash({ tool: "act", args: { tab_id: TAB, action: "type", ref: "e4" } }), site);
});

test("AM41 a secret_site with form_fill and a form_fill request with index, field, secret, quiet_ms, and one field left out have one hash, and another text value gives another hash", async () => {
  const formFill = [{ ref: "e2", value: "Ada" }, { ref: "e3", option: "Blue" }, { ref: "e5" }];
  const step = await callHash({ tool: "secret_site", args: { tab_id: TAB, ref: "e5", form_fill: formFill } });
  const fields = (secret: string, name = "Ada") => [
    { index: 0, ref: "e2", value: name },
    { index: 1, ref: "e3", option: "Blue" },
    { index: 2, ref: "e5", field: "Password", secret: { site: SITE, value: secret } },
  ];
  const fill = (args: object) => callHash({ tool: "form_fill", args: { tab_id: TAB, form_fill: formFill, ...args } });

  assert.match(step, /^[0-9a-f]{64}$/);
  assert.equal(await fill({ quiet_ms: 1500, fields: fields("one") }), step);
  assert.equal(await fill({ quiet_ms: 1500, fields: fields("two") }), step, "only the value of the secret differs");
  assert.equal(await fill({ fields: fields("one").slice(1) }), step, "one field left out, and no quiet_ms");
  assert.equal(await fill({ fields: [] }), step, "a request with 0 fields (AM23)");
  const bob = [{ ref: "e2", value: "Bob" }, ...formFill.slice(1)];
  assert.notEqual(await fill({ form_fill: bob, fields: fields("one", "Bob") }), step, "another text value");
  const bare = await callHash({ tool: "secret_site", args: { tab_id: TAB, ref: "e5" } });
  assert.notEqual(bare, step);
  assert.equal(bare, await callHash({ tool: "act", args: { tab_id: TAB, action: "type_secret", ref: "e5" } }), "a secret_site with no form_fill keeps the hash of act type_secret");
});

// The tools of D12 with AM1. Each one that worker.ts registers must be in TOP_TOOLS.
const P1_TOOLS = ["form_fill", "file_upload", "console_read", "network_read", "eval_js", "clipboard", "record_gif"];
// The args of a call that passes the argument checks of its tool; each other tool takes none.
const TOP_ARGS: Record<string, object> = {
  act: { action: "click", ref: "e1" },
  secret_site: { ref: "e1" },
  find: { query: "a" },
  wait_for: { until: "text", value: "a" },
  record_gif: { op: "start" }, // D12: a stop is not gated.
  eval_js: { script: "document.title" },
};

// UC12 in the extension: a tool issue that adds its name to TOP_TOOLS gets this case with no
// new test.
test("AM55 each tool of TOP_TOOLS on a tab whose top site is in the block list of the user gives site_blocked with the source user and no CDP command, and each P1 tool with a handler is in TOP_TOOLS", async (t) => {
  const env = await bootPrompts(t);
  await sayLists(env, { block: [{ host: "blocked.example", source: "user" }] });
  await own(env, CLIENT, TAB, "https://www.blocked.example/x");
  const { TOP_TOOLS } = env.mods.site;
  const handled: any[] = [];
  const sent = commands(env.chrome).length;
  // UC12 needs Page scripts on, because script_off comes in the step stop, before the step block (#406).
  env.chrome.storage.session.data.page_scripts = true;

  for (const tool of TOP_TOOLS) {
    // Also in place of the handler of a P1 tool that worker.ts registers.
    env.mods.dispatch.registerTool(tool, (call: any) => {
      handled.push(call);
      return Promise.resolve({ result: {} });
    });
    const { ok, error } = await send(env, tool, { tab_id: TAB, ...TOP_ARGS[tool] });
    assert.equal(ok, false, tool);
    assert.equal(error?.code, "site_blocked", tool);
    assert.equal(error?.source, "user", tool);
  }
  assert.deepEqual(handled, [], "no handler ran");
  assert.deepEqual(commands(env.chrome).slice(sent), [], "no CDP command went out");

  const worker = readFileSync(join(EXT_DIR, "src", "worker.ts"), "utf8");
  const registered = [...worker.matchAll(/registerTool\("([a-z_]+)"/g)].map((match) => match[1]);
  assert.ok(registered.length > 0, "the scan found the handlers of worker.ts");
  for (const tool of P1_TOOLS.filter((name) => registered.includes(name))) {
    assert.ok(TOP_TOOLS.includes(tool), `${tool} has a handler, so it is in TOP_TOOLS`);
  }
});

test("the hash is the same for any key order and differs for another value", async () => {
  const one = await callHash({ tool: "act", args: { tab_id: TAB, action: "click", point: { x: 1, y: 2 } } });
  assert.equal(await callHash({ tool: "act", args: { point: { y: 2, x: 1 }, action: "click", tab_id: TAB } }), one);
  assert.notEqual(await callHash({ tool: "act", args: { tab_id: TAB, action: "click", point: { x: 1, y: 3 } } }), one);
  assert.notEqual(await callHash({ tool: "navigate", args: { tab_id: TAB, action: "click", point: { x: 1, y: 2 } } }), one);
});

test("a secret_site request that passes on a grant leaves it, and the type_secret act after it passes and ends it", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  const target = { tab_id: TAB, ref: "e4" };

  const prompt = promptOf(await send(env, "secret_site", target));
  await answer(env, prompt.id, "allow", { choice: "once" });
  const read = await send(env, "secret_site", target);
  assert.equal(read.ok, true);
  assert.equal(read.grant, undefined, "secret_site reads the grant and does not use it");
  assert.equal(grants(env).length, 1);

  const secret = { site: SITE, value: "hunter2" };
  const typed = await send(env, "act", { ...target, action: "type_secret", field: "Password", secret });
  assert.equal(typed.ok, true);
  assert.deepEqual(typed.grant, SITE_GRANT);
  assert.deepEqual(grants(env), []);
  assert.equal(env.handled.length, 2);
});

// The real kind of #263 takes only a pick of a tab that the record offers.
test("an allow with pick writes the pick to the grant, and the call that uses the grant reads it", async (t) => {
  let env: any;
  const picks: unknown[] = [];
  const show = { tabs: [{ tab_id: 57, title: "Mail", host: "mail.example" }] };
  env = await bootPrompts(t, {
    handler: async (call) => {
      await env.mods.pipeline.need(call, { ask: askOf("tab_add", "tab_add", { show }) });
      picks.push(call.grants.at(-1).pick);
      return { result: {} };
    },
  });

  const prompt = promptOf(await send(env, "tab_open", {}));
  assert.equal(prompt.kind, "tab_add");
  assert.equal("site" in prompt, false, "a tab_add prompt has no site");
  await answer(env, prompt.id, "allow", { pick: 57 });
  assert.equal(grants(env)[0].pick, 57);

  const ran = await send(env, "tab_open", {});
  assert.equal(ran.ok, true);
  assert.deepEqual(picks, [57]);
  assert.deepEqual(ran.grant, TAB_GRANT);
});

test("need throws the error of a verdict, an ask inside a handler gives the prompt form, and null passes", async (t) => {
  let env: any;
  env = await bootPrompts(t, {
    handler: async (call) => {
      await env.mods.pipeline.need(call, null);
      if (call.args.mode === "error") await env.mods.pipeline.need(call, { error: SITE_DECLINED });
      if (call.args.mode === "ask") await env.mods.pipeline.need(call, { ask: askOf() });
      return { result: {} };
    },
  });

  assert.equal((await send(env, "read_page", { tab_id: TAB })).ok, true);
  const failed = await send(env, "read_page", { tab_id: TAB, mode: "error" });
  assert.deepEqual(failed.error, SITE_DECLINED);
  assert.equal("grant" in failed, false);
  assert.equal("prompt" in failed, false);
  const asked = await send(env, "read_page", { tab_id: TAB, mode: "ask" });
  assert.deepEqual(Object.keys(promptOf(asked)).sort(), ["id", "kind", "rules", "site", "source"]);
  assert.equal(records(env).length, 1);
});

test("checkTarget runs block and site on the URL and not protected, and an ask there gives the prompt form", async (t) => {
  const OTHER_URL = "http://localhost:8765/m22/plain-b.html";
  let env: any;
  env = await bootPrompts(t, {
    handler: async (call) => {
      await env.mods.pipeline.checkTarget(call, OTHER_URL);
      return { result: {} };
    },
  });
  const seen: string[] = [];
  for (const name of ["block", "site", "protected"]) {
    const step = env.mods.pipeline.steps[name];
    env.mods.pipeline.steps[name] = (context: any) => {
      if (context.target === OTHER_URL) seen.push(name);
      return step(context);
    };
  }

  assert.equal((await send(env, "act", actType())).ok, true);
  assert.deepEqual(seen, ["block", "site"], "a history entry gets no declined target check (#256)");

  env.mods.pipeline.steps.site = async ({ target }: any) =>
    target === OTHER_URL ? { ask: askOf("site", OTHER_SITE) } : null;
  const prompt = promptOf(await send(env, "act", actType()));
  assert.equal(prompt.site, OTHER_SITE);
});

test("HOP a request and an Ask give the prompt response, one prompt_result with no client, and grant on the next send", async (t) => {
  const env = await bootPrompts(t);
  // Receives: a request envelope, and a verdict that holds only an Ask.
  env.mods.pipeline.steps.protected = async () => ({
    ask: { kind: "protected", part: "type:e1", rules: ["pattern"], source: "builtin", site: SITE, show: {} },
  });

  const asked = await send(env, "act", actType(), CLIENT, "hop-1");
  const id = asked.prompt?.id;
  assert.deepEqual(asked, {
    v: PROTOCOL_VERSION,
    type: "response",
    id: "hop-1",
    client: CLIENT,
    ok: false,
    prompt: { id, kind: "protected", rules: ["pattern"], source: "builtin", site: SITE },
  });
  assert.equal(records(env).length, 1, "the ask was not dropped");

  // Receives: the page message with only the id and the answer.
  await env.chrome.runtime.sendMessage({ type: "prompt_answer", id, answer: "allow" });
  await flush();
  assert.deepEqual(results(env), [{ v: PROTOCOL_VERSION, type: "event", name: "prompt_result", prompt: id, answer: "allow" }]);

  const ran = await send(env, "act", actType(), CLIENT, "hop-2");
  assert.equal(ran.ok, true);
  assert.deepEqual(ran.grant, { kind: "protected", rules: ["pattern"], source: "builtin", site: SITE });
  assert.equal(env.handled.length, 1);
});

// The loopback guard of M2.1 is gone (#264): the step site decides on a page that is not on a
// loopback host, for secret_site as for act.
const SECRET_TARGET = { tab_id: OTHER_PAGE_TAB, ref: "e4", action: "type_secret", field: "Password" };

test("secret_site takes the step site of act on example.com: with no saved answer both ask for example.com, and after a decline both give site_not_allowed of the source user", async (t) => {
  const env = await bootPrompts(t, { sites: { always: [SITE] } });
  await own(env, CLIENT, OTHER_PAGE_TAB, "https://example.com/login");

  const prompts = [];
  for (const tool of ["secret_site", "act"]) prompts.push(promptOf(await send(env, tool, SECRET_TARGET)));
  assert.deepEqual(prompts.map(({ kind, site }) => [kind, site]), [
    ["site", "example.com"],
    ["site", "example.com"],
  ]);
  assert.equal(prompts[1].id, prompts[0].id, "one prompt for the one site");
  await answer(env, prompts[0].id, "decline");

  for (const tool of ["secret_site", "act"]) assert.deepEqual((await send(env, tool, SECRET_TARGET)).error, SITE_DECLINED, tool);
  assert.deepEqual(env.handled, []);
});

test("secret_site and act on example.com with a saved answer reach their handlers", async (t) => {
  const env = await bootPrompts(t, { sites: { always: [SITE, "example.com"] } });
  await own(env, CLIENT, OTHER_PAGE_TAB, "https://example.com/login");

  for (const tool of ["secret_site", "act"]) assert.equal((await send(env, tool, SECRET_TARGET)).ok, true, tool);
  assert.deepEqual(env.handled.map(({ tool }: any) => tool), ["secret_site", "act"]);
});

test("an ask for a tab that left the set of its client after the owner step opens no prompt and gives unknown_tab", async (t) => {
  const env = await bootPrompts(t);
  const failed = await env.mods.promptRouter
    .askPrompt(askOf(), { client: CLIENT, call: "hash", tab_id: OTHER_TAB })
    .catch((thrown: any) => thrown.error);
  assert.equal(failed.code, "unknown_tab");
  assert.deepEqual(records(env), []);
});
