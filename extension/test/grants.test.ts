// The kept answers of #249 (spec 17.4, Grant and kept answer, items 2 to 7; plan D11, A2,
// R14): the kept decline beside the grants, its key, its ends, and the store steps.

import assert from "node:assert/strict";
import { test } from "node:test";
import { CLIENT, clientGone, flush, restart, sayHello, tick } from "./fake_chrome.ts";
import {
  answer,
  askOf,
  asking,
  bootPrompts,
  grants,
  KEEP_MS,
  kindsAgain,
  LOCAL_URL,
  OTHER_CLIENT,
  own,
  OTHER_SITE,
  promptOf,
  records,
  results,
  SECOND_TAB,
  send,
  SITE,
  SITE_DECLINED,
  TAB,
} from "./prompt_kit.ts";

const SITE_GRANT = { kind: "site", rules: ["site"], source: "builtin", site: SITE };
const READ = { tab_id: TAB };

// A site prompt for a read of TAB, declined by the person.
async function declined(env: any, args: object = READ, client = CLIENT) {
  const prompt = promptOf(await send(env, "read_page", args, client));
  await answer(env, prompt.id, "decline");
  return prompt;
}

async function bootAsking(t: any) {
  const env = await bootPrompts(t);
  env.mods.pipeline.steps.site = asking(() => askOf());
  return env;
}

test("after a decline the same request gets the error with grant three times, with no record and no handler, until 120 seconds", async (t) => {
  const env = await bootAsking(t);
  await declined(env);
  assert.deepEqual(grants(env).map(({ error }: any) => error), [SITE_DECLINED]);

  for (const round of [1, 2, 3]) {
    const kept = await send(env, "read_page", READ);
    assert.equal(kept.ok, false, `round ${round}`);
    assert.deepEqual(kept.error, SITE_DECLINED);
    assert.deepEqual(kept.grant, SITE_GRANT);
    assert.equal("prompt" in kept, false);
  }
  assert.deepEqual(records(env), []);
  assert.deepEqual(env.handled, []);
  assert.equal(grants(env).length, 1, "a use does not end a kept decline");

  await tick(env, KEEP_MS);
  promptOf(await send(env, "read_page", READ));
});

test("a kept decline needs the same key: another site asks again, and a step that passes runs the handler", async (t) => {
  const env = await bootPrompts(t);
  let part: string | null = SITE;
  env.mods.pipeline.steps.site = asking(() => (part === null ? null : askOf("site", part)));
  await declined(env);

  part = OTHER_SITE; // The tab is on another site now.
  const other = promptOf(await send(env, "read_page", READ));
  assert.equal(other.site, OTHER_SITE);

  part = null; // The site has a saved answer now.
  const ran = await send(env, "read_page", READ);
  assert.equal(ran.ok, true);
  assert.equal(env.handled.length, 1);
});

test("a kept decline serves no other client and no other args", async (t) => {
  const env = await bootAsking(t);
  const prompt = promptOf(await send(env, "tab_open", { url: LOCAL_URL }));
  await answer(env, prompt.id, "decline");

  promptOf(await send(env, "tab_open", { url: LOCAL_URL }, OTHER_CLIENT));
  promptOf(await send(env, "tab_open", { url: `${LOCAL_URL}?other` }));
  assert.deepEqual((await send(env, "tab_open", { url: LOCAL_URL })).error, SITE_DECLINED);
});

test("a close of the prompt window is a decline, and it is kept", async (t) => {
  const env = await bootAsking(t);
  promptOf(await send(env, "read_page", READ));
  env.chrome.closeWindow(env.chrome.storage.session.data.prompt_window);
  await flush();

  assert.deepEqual(records(env), []);
  const kept = await send(env, "read_page", READ);
  assert.deepEqual(kept.error, SITE_DECLINED);
  assert.deepEqual(kept.grant, SITE_GRANT);
});

test("stopped, a closed tab, a client_gone withdraw, and a kind with no declined error keep no decline", async (t) => {
  const env = await bootAsking(t);

  promptOf(await send(env, "read_page", READ));
  await env.mods.stop.stop();
  await flush();
  await env.mods.stop.resume();
  await flush();
  assert.deepEqual(grants(env), [], "stopped");
  promptOf(await send(env, "read_page", READ));

  promptOf(await send(env, "read_page", { tab_id: SECOND_TAB }));
  env.chrome.closeTab(SECOND_TAB);
  await flush();
  assert.deepEqual(grants(env), [], "unknown_tab");

  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(grants(env), [], "client_gone");
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB); // client_gone took the set.

  env.mods.pipeline.steps.site = asking(() => askOf("download", "download:1"));
  const download = promptOf(await send(env, "read_page", READ));
  await answer(env, download.id, "decline");
  assert.deepEqual(grants(env), [], "no declined error");
  assert.deepEqual(results(env).at(-1), { v: 3, type: "event", name: "prompt_result", prompt: download.id, answer: "decline" });
  promptOf(await send(env, "read_page", READ));
});

const ENDS: [string, (env: any) => Promise<void>][] = [
  ["Stop", async (env) => env.mods.stop.stop()],
  ["client_gone", async (env) => env.port.deliver(clientGone())],
  ["a worker start", (env) => restart(env, kindsAgain())],
  ["a port loss", async (env) => env.port.close("Native host has exited.")],
];

for (const [name, end] of ENDS) {
  test(`${name} leaves no grant and no kept decline of the client`, async (t) => {
    const env = await bootPrompts(t);
    let part = SITE;
    env.mods.pipeline.steps.site = asking(() => askOf("site", part));
    await declined(env);
    part = OTHER_SITE;
    const allowed = promptOf(await send(env, "read_page", READ));
    await answer(env, allowed.id, "allow", { choice: "once" });
    assert.equal(grants(env).length, 2, "a kept decline and a grant");

    await end(env);
    await flush();

    assert.deepEqual(grants(env).filter(({ client }: any) => client === CLIENT), []);
    assert.equal("grants" in env.chrome.storage.session.data, false, "the empty list removes the key");
  });
}

// The store steps (grants.ts) on the fake clock.

function entry(fields: object = {}) {
  return { client: CLIENT, key: `site:${SITE}`, call: "hash-1", until: KEEP_MS, ...SITE_GRANT, ...fields };
}

test("keepAnswers replaces the entry of the same client, key, and call, and drops the expired ones", async (t) => {
  const env = await bootPrompts(t);
  const { keepAnswers } = env.mods.grants;
  await keepAnswers([entry(), entry({ call: "hash-2", until: 10 })]);
  await keepAnswers([entry({ error: SITE_DECLINED, until: KEEP_MS + 5 })]);
  assert.deepEqual(grants(env), [entry({ call: "hash-2", until: 10 }), entry({ error: SITE_DECLINED, until: KEEP_MS + 5 })]);

  await tick(env, 10);
  await keepAnswers([entry({ client: OTHER_CLIENT })]);
  assert.deepEqual(grants(env), [entry({ error: SITE_DECLINED, until: KEEP_MS + 5 }), entry({ client: OTHER_CLIENT })]);
});

test("findKept gives only a live entry, endGrants ends grants and leaves kept declines, and the drops act by client", async (t) => {
  const env = await bootPrompts(t);
  const { dropAllGrants, dropClientGrants, endGrants, findKept, keepAnswers } = env.mods.grants;
  const decline = entry({ call: "hash-2", error: SITE_DECLINED });
  await keepAnswers([entry(), decline, entry({ client: OTHER_CLIENT })]);

  assert.deepEqual(await findKept(CLIENT, `site:${SITE}`, "hash-1"), entry());
  assert.equal(await findKept(CLIENT, `site:${OTHER_SITE}`, "hash-1"), null);
  await endGrants([entry(), decline]);
  assert.deepEqual(grants(env), [decline, entry({ client: OTHER_CLIENT })]);

  await tick(env, KEEP_MS);
  assert.equal(await findKept(CLIENT, `site:${SITE}`, "hash-2"), null, "past until");

  await dropClientGrants(OTHER_CLIENT);
  assert.deepEqual(grants(env), [decline]);
  await dropAllGrants();
  assert.equal("grants" in env.chrome.storage.session.data, false);
  const { writes } = env.chrome.storage.session;
  await dropAllGrants();
  await endGrants([]);
  assert.equal(env.chrome.storage.session.writes, writes, "a step with no change writes nothing");
});
