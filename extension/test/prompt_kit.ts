// The setup of the prompt core tests (#249): a worker on the fake clock with test kinds, a
// recording handler for each tool that the pipeline gates, two clients that said hello,
// one tab of each on a local page, and steps that ask. The name has no .test suffix, so the
// test glob skips this file.

import assert from "node:assert/strict";
import type { TestContext } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  answered,
  answerMessage,
  bootWorker,
  CLIENT,
  type Env,
  FIRST_WINDOW,
  flush,
  NO_GROUP,
  request,
  responseTo,
  sayHello,
  type Sites,
} from "./fake_chrome.ts";

export const OTHER_CLIENT = "777";
export const TAB = 21;
export const OTHER_TAB = 22; // Of OTHER_CLIENT.
export const SECOND_TAB = 23; // Of CLIENT.
export const LOCAL_URL = "http://127.0.0.1:8765/m22/plain-a.html";
export const SITE = "127.0.0.1:8765";
export const OTHER_SITE = "localhost:8765";
export const KEEP_MS = 120_000;

// The tools whose requests the tests send. Each one records its call and answers ok.
export const GATED_TOOLS = [
  "act",
  "navigate",
  "tab_open",
  "read_page",
  "page_text",
  "find",
  "screenshot",
  "wait_for",
  "secret_site",
];

export const SITE_DECLINED = {
  code: "site_not_allowed",
  message: "The user did not allow this site.",
  fix: "Ask the user before you try this site again.",
  source: "user",
};
export const PROTECTED_DECLINED = {
  code: "protected_action_declined",
  message: "The user declined this action (source: builtin).",
  fix: "Do not try this action again. Ask the user what to do.",
  source: "builtin",
};
// The fields of a site prompt and of its grant, with no id.
export function siteGrant(site: string) {
  return { kind: "site", rules: ["site"], source: "builtin", site };
}
export const SITE_GRANT = siteGrant(SITE);
// The fields of a tab_add prompt and of its grant, with no id: no site.
export const TAB_GRANT = { kind: "tab_add", rules: ["tab_add"], source: "builtin" };
export const TAB_DECLINED = {
  code: "declined",
  message: "The user picked no tab.",
  fix: "Ask the user before you call `tab_add` again.",
  source: "user",
};

// The test kinds, with the answer rules of plan 5.1: download has no declined error and stays
// at client_gone. The real kinds that worker.ts registers after these replace them (#252, #255,
// #260, #263), so a test of a kind runs on the real rules, and an allow of a tab_add ask must
// pick a tab of its `show.tabs`.
export function testKinds(): Record<string, object> {
  return { download: { keepAtClientGone: true } };
}

type Kit = Env & { handled: any[] };

export interface BootOptions {
  kinds?: Record<string, object>;
  handler?: (call: any) => Promise<object>;
  sites?: Sites; // The saved site answers (#252), as for bootWorker.
}

// A tab of `client` in its set, on a local page, so the M2.1 guard lets an act pass.
export async function own(env: Env, client: string, tabId: number, url = LOCAL_URL) {
  env.chrome.tabs.state.set(tabId, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url, status: "complete" });
  await env.mods.store.addTab(client, tabId);
  await flush();
}

// The kinds again on the new generation of a worker start, as worker.ts registers them.
export function kindsAgain(kinds = testKinds()) {
  return {
    before: ({ prompts }: any) => {
      for (const [kind, rules] of Object.entries(kinds)) prompts.registerKind(kind, rules);
    },
  };
}

// The `after` of a worker start that registers a recording handler for each gated tool.
export function recordingTools(handled: any[], record: (call: any) => Promise<object> = async () => ({ result: {} })) {
  return ({ dispatch }: any) => {
    for (const tool of GATED_TOOLS) {
      dispatch.registerTool(tool, (call: any) => {
        handled.push(call);
        return record(call);
      });
    }
  };
}

export async function bootPrompts(t: TestContext, { kinds = testKinds(), handler, sites }: BootOptions = {}): Promise<Kit> {
  const handled: any[] = [];
  const env = await bootWorker(t, {
    sites,
    clock: true,
    // Before worker.js, as a feature issue registers its kind at the worker start.
    ...kindsAgain(kinds),
    after: recordingTools(handled, handler),
  });
  await sayHello(env, "hermes");
  await sayHello(env, "codex", OTHER_CLIENT);
  await own(env, CLIENT, TAB);
  await own(env, CLIENT, SECOND_TAB);
  await own(env, OTHER_CLIENT, OTHER_TAB);
  return Object.assign(env, { handled });
}

// The stored lists of the saved site answers (#252): site_always of the local area and
// site_session of the session area.
export function savedLists(env: Env) {
  return {
    always: env.chrome.storage.local.data.site_always,
    session: env.chrome.storage.session.data.site_session,
  };
}

// The ask of a step. A site prompt has the rule site and the site, a protected prompt the
// rule pattern, and a tab_add prompt no site.
export function askOf(kind = "site", part = SITE, extra: object = {}) {
  const rules = { site: ["site"], protected: ["pattern"], download: ["download"], tab_add: ["tab_add"] } as const;
  const site = kind === "tab_add" ? {} : { site: kind === "site" ? part : SITE };
  return { kind, part, rules: [...rules[kind as keyof typeof rules]], source: "builtin", show: {}, ...site, ...extra };
}

// A step that asks with the ask that `ask` gives, and passes when it gives null.
export function asking(ask: () => object | null) {
  return async () => {
    const next = ask();
    return next === null ? null : { ask: next };
  };
}

let sent = 0;

// The flushes until the response to `id` is out. An ask hashes its call with crypto.subtle,
// which ends on a thread of its own, so a loaded test run needs more than one flush.
export async function responded(env: Env, id: string) {
  for (let round = 0; round < 50 && !answered(env, id); round++) await flush();
  return responseTo(env.port, id);
}

// One request; it gives its one response.
export async function send(env: Env, tool: string, args: object, client = CLIENT, id = `req-${++sent}`) {
  env.port.deliver(request(id, tool, args, { client }));
  return responded(env, id);
}

export const actType = (tabId = TAB) => ({ tab_id: tabId, action: "type", ref: "e1", text: "a" });

// A prompt_result as the worker sends it (spec 17.4, The answer).
export function promptResult(prompt: string, fields: object) {
  return { v: PROTOCOL_VERSION, type: "event", name: "prompt_result", prompt, ...fields };
}

export function results(env: Env) {
  return env.port.posted.filter((frame) => frame.type === "event" && frame.name === "prompt_result");
}

export function records(env: Env): any[] {
  return Object.values(env.chrome.storage.session.data.prompts ?? {});
}

export function grants(env: Env): any[] {
  return env.chrome.storage.session.data.grants ?? [];
}

export async function answer(env: Env, id: string, word: "allow" | "decline", extra: object = {}) {
  await env.chrome.runtime.sendMessage(answerMessage(id, word, extra));
  await flush();
}

// The prompt of a response with `ok: false` and `prompt`.
export function promptOf(response: any) {
  assert.equal(response.ok, false);
  assert.equal("error" in response, false, "a prompt response has no error");
  assert.ok(response.prompt, "the response has a prompt");
  return response.prompt;
}
