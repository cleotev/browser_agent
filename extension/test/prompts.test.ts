// The prompt store of #249 (spec 17.4, The answer, Stop, exit, and several prompts, and
// Teardown and failure; plan 5.2, D10, D15, A22, A31, A33, R15, R17): the answer event,
// openFor, and each end of a record.

import assert from "node:assert/strict";
import { test } from "node:test";
import { stoppedError, unknownTabError } from "../dist/dispatch.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  bindPrompt,
  bindResult,
  bindResults,
  CLIENT,
  clientGone,
  type Env,
  flush,
  NO_GROUP,
  restart,
} from "./fake_chrome.ts";
import {
  actType,
  answer,
  askOf,
  asking,
  bootPrompts,
  grants,
  kindsAgain,
  OTHER_CLIENT,
  OTHER_SITE,
  OTHER_TAB,
  PROTECTED_DECLINED,
  promptOf,
  records,
  results,
  SECOND_TAB,
  send,
  SITE,
  SITE_DECLINED,
  TAB,
} from "./prompt_kit.ts";

const event = (prompt: string, fields: object) => ({
  v: PROTOCOL_VERSION,
  type: "event",
  name: "prompt_result",
  prompt,
  ...fields,
});
const READ = { tab_id: TAB };

// A step `site` that asks with the ask of the request: `kind`, `part`, and `site` from the
// args, so one test opens prompts of several kinds and keys.
function askByArgs(env: Env) {
  env.mods.pipeline.steps.site = async ({ call }: any) => {
    const { kind = "site", part = SITE } = call.args;
    return { ask: askOf(kind, part) };
  };
}

async function asked(env: Env, args: object, client = CLIENT) {
  return promptOf(await send(env, "read_page", { tab_id: client === CLIENT ? TAB : OTHER_TAB, ...args }, client));
}

test("an allow sends one prompt_result with no client, and a decline carries the declined error of its kind", async (t) => {
  const env = await bootPrompts(t);
  askByArgs(env);

  const guarded = await asked(env, { kind: "protected", part: "a" });
  await answer(env, guarded.id, "allow");
  const site = await asked(env, { kind: "site", part: SITE });
  await answer(env, site.id, "allow", { choice: "session" });
  const declined = await asked(env, { kind: "protected", part: "b" });
  await answer(env, declined.id, "decline");
  const siteDeclined = await asked(env, { kind: "site", part: OTHER_SITE });
  await answer(env, siteDeclined.id, "decline");

  assert.deepEqual(results(env), [
    event(guarded.id, { answer: "allow" }),
    event(site.id, { answer: "allow", choice: "session" }),
    event(declined.id, { answer: "decline", error: PROTECTED_DECLINED }),
    event(siteDeclined.id, { answer: "decline", error: SITE_DECLINED }),
  ]);
  assert.deepEqual(records(env), []);
});

test("a second answer of one prompt sends nothing, because the first one removed the record", async (t) => {
  const env = await bootPrompts(t);
  askByArgs(env);
  const prompt = await asked(env, { kind: "protected", part: "a" });
  await answer(env, prompt.id, "allow");
  await answer(env, prompt.id, "decline");
  assert.deepEqual(results(env), [event(prompt.id, { answer: "allow" })]);
});

test("openFor opens a record with no request and gives its id, and an answer sends prompt_result with that id", async (t) => {
  const env = await bootPrompts(t);
  const id = await env.mods.promptRouter.openFor(CLIENT, askOf("download", "download:7"));
  await flush();

  const [record] = records(env);
  assert.equal(record.id, id);
  assert.equal(record.key, "download:download:7");
  assert.deepEqual(record.waiters, [{ client: CLIENT, client_name: "hermes", client_path: record.waiters[0].client_path }]);
  assert.equal("call" in record.waiters[0], false);
  assert.equal(env.chrome.windows.createCalls.length, 1);

  await answer(env, id, "allow");
  assert.deepEqual(results(env), [event(id, { answer: "allow" })]);
  assert.deepEqual(grants(env), [], "a waiter with no call has no grant");
});

// One open record of each kind: a bind, a site, a protected, a download, and a tab_add.
async function oneOfEach(env: Env) {
  env.port.deliver(bindPrompt("bind-1"));
  await flush();
  askByArgs(env);
  const ids = {
    site: (await asked(env, { kind: "site", part: SITE })).id,
    protected: (await asked(env, { kind: "protected", part: "a" })).id,
    tab_add: (await asked(env, { kind: "tab_add", part: "tab_add" })).id,
    download: await env.mods.promptRouter.openFor(CLIENT, askOf("download", "download:7")),
  };
  await flush();
  assert.equal(records(env).length, 5);
  return ids;
}

test("Stop removes each record and each grant, sends stopped for each kind but bind, and bind_result declined for bind", async (t) => {
  const env = await bootPrompts(t);
  askByArgs(env);
  const granted = await asked(env, { kind: "site", part: OTHER_SITE });
  await answer(env, granted.id, "allow", { choice: "once" });
  const ids = await oneOfEach(env);
  assert.equal(grants(env).length, 1);
  const before = results(env).length;

  await env.mods.stop.stop();
  await flush();

  const stopped = { answer: "stopped", error: { ...stoppedError(), source: "builtin" } };
  assert.equal(stopped.error.code, "stopped");
  const sent = results(env).slice(before);
  assert.deepEqual(
    sent.toSorted((a: any, b: any) => (a.prompt < b.prompt ? -1 : 1)),
    Object.values(ids)
      .toSorted()
      .map((id) => event(id, stopped)),
  );
  assert.deepEqual(bindResults(env.port), [bindResult("declined")]);
  assert.deepEqual(records(env), []);
  assert.deepEqual(grants(env), []);
});

test("an ask while the agent is stopped opens no record and gives stopped", async (t) => {
  const env = await bootPrompts(t);
  await env.mods.stop.stop();
  await flush();
  // A request that passed the stop step before the Stop, and asks after it.
  const result = await env.mods.promptRouter.askPrompt(askOf(), { client: CLIENT }).catch((thrown: any) => thrown.error);
  assert.equal(result.code, "stopped");
  assert.deepEqual(records(env), []);
});

test("client_gone with one waiter removes the record and sends no event, and a kind with keepAtClientGone keeps its record", async (t) => {
  const env = await bootPrompts(t);
  askByArgs(env);
  await asked(env, { kind: "site", part: SITE });
  const download = await env.mods.promptRouter.openFor(CLIENT, askOf("download", "download:7"));

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(results(env), []);
  assert.deepEqual(
    records(env).map(({ id, waiters }: any) => [id, waiters]),
    [[download, []]],
  );
});

test("client_gone keeps a record that another client waits on", async (t) => {
  const env = await bootPrompts(t);
  askByArgs(env);
  const first = await asked(env, { kind: "site", part: SITE });
  await asked(env, { kind: "site", part: SITE }, OTHER_CLIENT);

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(results(env), []);
  assert.deepEqual(records(env)[0].waiters.map(({ client }: any) => client), [OTHER_CLIENT]);
  assert.equal(records(env)[0].id, first.id);
});

test("a close of the prompt window declines each window prompt with the error of its kind", async (t) => {
  const env = await bootPrompts(t);
  askByArgs(env);
  const site = await asked(env, { kind: "site", part: SITE });
  const guarded = await asked(env, { kind: "protected", part: "a" });
  assert.equal(env.chrome.windows.createCalls.length, 1, "one window for both");

  env.chrome.closeWindow(env.chrome.storage.session.data.prompt_window);
  await flush();

  assert.deepEqual(results(env), [
    event(site.id, { answer: "decline", error: SITE_DECLINED }),
    event(guarded.id, { answer: "decline", error: PROTECTED_DECLINED }),
  ]);
  assert.deepEqual(records(env), []);
});

test("a close of the tab of the last waiter sends decline with unknown_tab", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  const prompt = promptOf(await send(env, "read_page", { tab_id: SECOND_TAB }));

  env.chrome.closeTab(SECOND_TAB);
  await flush();

  assert.deepEqual(results(env), [event(prompt.id, { answer: "decline", error: unknownTabError(SECOND_TAB) })]);
  assert.deepEqual(records(env), []);
});

test("a tab that leaves its agent set and stays open ends the prompt of its last waiter with unknown_tab", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  const prompt = promptOf(await send(env, "read_page", { tab_id: SECOND_TAB }));

  // The person drags the tab out of the agent group: reconcile runs leave (R17).
  env.chrome.tabs.state.set(SECOND_TAB, { ...env.chrome.tabs.state.get(SECOND_TAB), groupId: NO_GROUP });
  env.chrome.tabs.onUpdated.fire(SECOND_TAB, { groupId: NO_GROUP });
  await flush();

  assert.equal(env.chrome.tabs.state.has(SECOND_TAB), true, "the tab stays open");
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [TAB], "the tab left the set");
  assert.deepEqual(results(env), [event(prompt.id, { answer: "decline", error: unknownTabError(SECOND_TAB) })]);
  assert.deepEqual(records(env), []);
});

test("with two clients on one record, a close of the first tab sends nothing, and the same request then gets unknown_tab", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  const prompt = promptOf(await send(env, "read_page", { tab_id: SECOND_TAB }));
  promptOf(await send(env, "read_page", { tab_id: OTHER_TAB }, OTHER_CLIENT));

  env.chrome.closeTab(SECOND_TAB);
  await flush();

  assert.deepEqual(results(env), []);
  const [record] = records(env);
  assert.equal(record.id, prompt.id);
  assert.deepEqual(record.waiters.map(({ client }: any) => client), [OTHER_CLIENT]);
  const again = await send(env, "read_page", { tab_id: SECOND_TAB });
  assert.equal(again.error.code, "unknown_tab");
});

test("a second send of a waiter gets the same id and adds no waiter, and after the record is gone a new id", async (t) => {
  const env = await bootPrompts(t);
  // download has no declined error, so its decline keeps nothing.
  env.mods.pipeline.steps.site = asking(() => askOf("download", "download:1"));
  const first = promptOf(await send(env, "read_page", READ));
  const second = promptOf(await send(env, "read_page", READ));
  assert.equal(second.id, first.id);
  assert.equal(records(env)[0].waiters.length, 1);

  await answer(env, first.id, "decline");
  const third = promptOf(await send(env, "read_page", READ));
  assert.notEqual(third.id, first.id);
});

test("after tabs.onReplaced the waiter has the new tab id, and a close of the new tab ends it", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  const prompt = promptOf(await send(env, "read_page", { tab_id: SECOND_TAB }));
  const { opened_at } = records(env)[0];

  const added = env.chrome.discardTab(SECOND_TAB);
  await flush();

  const [record] = records(env);
  assert.deepEqual([record.id, record.opened_at, record.waiters[0].tab_id], [prompt.id, opened_at, added]);
  env.chrome.closeTab(added);
  await flush();
  assert.deepEqual(results(env), [event(prompt.id, { answer: "decline", error: unknownTabError(added) })]);
  assert.deepEqual(records(env), []);
});

// What each teardown keeps: a bind record and a record of a kind with keepAtClientGone.
async function seedTeardown(env: Env) {
  const ids = await oneOfEach(env);
  const granted = await asked(env, { kind: "protected", part: "granted" });
  await answer(env, granted.id, "allow");
  assert.equal(grants(env).length, 1);
  return { ids, before: results(env).length };
}

const kept = (env: Env) => records(env).map(({ kind }: any) => kind).toSorted();

test("after a worker start a bind record and a keepAtClientGone record show again and still answer, and the others go with no event", async (t) => {
  const env = await bootPrompts(t);
  const { ids, before } = await seedTeardown(env);
  const oldPort = env.port;
  const promptWindow = env.chrome.storage.session.data.prompt_window;

  await restart(env, kindsAgain());

  assert.deepEqual(kept(env), ["bind", "download"]);
  assert.equal(results({ port: oldPort } as Env).length, before, "no prompt_result at the teardown");
  assert.deepEqual(results(env), []);
  assert.deepEqual(grants(env), []);
  assert.equal(env.chrome.windows.has(promptWindow), true, "the window shows the records again");
  assert.deepEqual(records(env).map(({ surface }: any) => surface), ["window", "window"]);

  await answer(env, ids.download, "decline");
  assert.deepEqual(results(env), [event(ids.download, { answer: "decline" })]);
  const bind = records(env).find(({ kind }: any) => kind === "bind");
  await answer(env, bind.id, "allow");
  assert.deepEqual(bindResults(env.port), [bindResult("confirmed")]);
});

test("after a port loss only a bind record and a keepAtClientGone record stay, with no grant and no prompt_result", async (t) => {
  const env = await bootPrompts(t);
  const { before } = await seedTeardown(env);
  const promptWindow = env.chrome.storage.session.data.prompt_window;

  env.port.close("Native host has exited.");
  await flush();

  assert.deepEqual(kept(env), ["bind", "download"]);
  assert.equal(results(env).length, before);
  assert.deepEqual(grants(env), []);
  assert.equal(env.chrome.windows.has(promptWindow), true, "the two still show");
  assert.equal(env.chrome.storage.session.data.prompt_window, promptWindow);
});

test("a prompt_answer that its record does not take changes nothing", async (t) => {
  const env = await bootPrompts(t);
  askByArgs(env);
  const guarded = await asked(env, { kind: "protected", part: "a" });
  const site = await asked(env, { kind: "site", part: SITE });
  const picker = await asked(env, { kind: "tab_add", part: "tab_add" });
  const { writes } = env.chrome.storage.session;

  for (const [id, word, extra] of [
    ["no-such-id", "allow", {}],
    [guarded.id, "allow", { choice: "once" }],
    [guarded.id, "allow", { pick: 3 }],
    [site.id, "allow", { choice: "never" }],
    [site.id, "allow", {}],
    [site.id, "decline", { choice: "once" }],
    [picker.id, "allow", { pick: "3" }],
    [picker.id, "allow", { pick: 1.5 }],
    [picker.id, "allow", {}],
  ] as [string, "allow" | "decline", object][]) {
    await answer(env, id, word, extra);
  }

  assert.deepEqual(results(env), []);
  assert.equal(env.chrome.storage.session.writes, writes);
  assert.equal(records(env).length, 3);
});

test("an act request on a tab that closed while it waited gets unknown_tab from the owner step", async (t) => {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.protected = asking(() => askOf("protected", "type:e1"));
  promptOf(await send(env, "act", actType(SECOND_TAB)));
  env.chrome.closeTab(SECOND_TAB);
  await flush();
  assert.equal((await send(env, "act", actType(SECOND_TAB))).error.code, "unknown_tab");
});
