// The site permission of #252 (spec 17.4, Site permission, and Order of the checks, step 6;
// plan D19 to D26, R12): the step `site` of the pipeline with the real kind `site`, the two
// stores of perm_store.ts, the page message remove_site, the dialog fix of D25, and the site
// record through the view entry of #249. Each test starts with its own lists.

import assert from "node:assert/strict";
import { test } from "node:test";
import {
  bootWorker,
  CLIENT,
  commands,
  type Env,
  fakeChrome,
  flush,
  openPanel,
  openPromptPage,
  restart,
  sayHello,
} from "./fake_chrome.ts";
import { findAll, textsOf } from "./fake_dom.ts";
import {
  actType,
  answer,
  bootPrompts,
  GATED_TOOLS,
  grants,
  kindsAgain,
  LOCAL_URL,
  OTHER_CLIENT,
  OTHER_SITE,
  OTHER_TAB,
  own,
  promptOf,
  promptResult,
  records,
  results,
  SECOND_TAB,
  send,
  SITE,
  SITE_DECLINED,
  SITE_GRANT,
  sitesStorage,
  TAB,
} from "./prompt_kit.ts";

const OTHER_URL = "http://localhost:8765/m22/plain-b.html";
const THIRD_TAB = 24; // Of CLIENT.
const SITE_NOTE =
  "The agent can read this site and act on it in its own tabs. It asks again before a purchase, a sign-up, or a download.";
const SAVED_NOTE = "A saved answer holds for every client on this computer.";
const SITE_BUTTONS = ["Allow once", "Allow for this session", "Always allow", "Decline"];
const PATH = "/path/to/claude"; // The client_path of the hello fixture.
const ACT_FIX = "Call act with action dialog.";
const PERSON_FIX = "Ask the user to answer the dialog in Chrome, then call again.";

// The stored lists: site_always of the local area, site_session of the session area.
function lists(env: Env) {
  return {
    always: env.chrome.storage.local.data.site_always,
    session: env.chrome.storage.session.data.site_session,
  };
}

// A worker start, with the recording tools of bootPrompts again, the client back after its
// hello, and its tabs in its set again: the start empties the sets.
async function restartKit(env: Env & { handled: any[] }, tabs: [number, string][]) {
  await restart(env, {
    ...kindsAgain(),
    after: ({ dispatch }) => {
      for (const tool of GATED_TOOLS) {
        dispatch.registerTool(tool, async (call: any) => {
          env.handled.push(call);
          return { result: {} };
        });
      }
    },
  });
  await sayHello(env, "hermes");
  for (const [tabId, url] of tabs) await own(env, CLIENT, tabId, url);
}

test("HOP with no saved answer each page tool on a loopback page asks for the site of its tab, and no handler runs and no CDP command goes out", async (t) => {
  // The real tools of worker.ts: a handler that ran would attach to the tab first.
  const env = await bootWorker(t, { clock: true, chrome: fakeChrome({ storage: sitesStorage({}) }) });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB);
  const calls: [string, object][] = [
    ["read_page", {}],
    ["page_text", {}],
    ["find", { query: "a" }],
    ["screenshot", {}],
    ["wait_for", { until: "text", value: "a" }],
    ["wait_for", { until: "ref", value: "e1" }],
    ["wait_for", { until: "idle" }],
    ["act", { action: "click", ref: "e1" }],
  ];

  const prompts = [];
  for (const [tool, args] of calls) prompts.push(promptOf(await send(env, tool, { tab_id: TAB, ...args })));

  for (const prompt of prompts) assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...SITE_GRANT });
  assert.equal(new Set(prompts.map(({ id }) => id)).size, 1, "one prompt for the one site");
  assert.deepEqual(records(env).map(({ key, show }) => [key, show]), [[`site:${SITE}`, {}]]);
  assert.deepEqual(env.chrome.debugger.logged("attach"), []);
  assert.deepEqual(commands(env.chrome), []);
});

test("navigate and tab_open with a url ask for the site of the target and not of the tab, and tab_open makes no tab before the answer", async (t) => {
  const env = await bootPrompts(t, { sites: { always: [OTHER_SITE] } });

  assert.equal((await send(env, "navigate", { tab_id: TAB, url: OTHER_URL })).ok, true, "the tab site has no answer");
  const navigated = promptOf(await send(env, "navigate", { tab_id: SECOND_TAB, url: LOCAL_URL }));
  const opened = promptOf(await send(env, "tab_open", { url: "https://b.example/path?q=1" }));

  assert.equal(navigated.site, SITE);
  assert.equal(opened.site, "b.example");
  assert.equal(env.handled.length, 1);
  assert.deepEqual(env.chrome.tabs.createCalls, [], "no tab before the answer");
});

test("browser_status, tab_list, tab_close, tab_open with no url, wait_for with user_done, hand_over, and tab_add do not ask", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  const calls: [string, object][] = [
    ["browser_status", {}],
    ["tab_list", {}],
    ["tab_open", {}],
    ["wait_for", { tab_id: TAB, until: "user_done" }],
    ["hand_over", { tab_id: TAB, reason: "a step" }],
    ["tab_add", {}],
    ["tab_close", { tab_id: SECOND_TAB }],
  ];
  for (const [tool, args] of calls) {
    const response = await send(env, tool, args);
    assert.equal("prompt" in response, false, tool);
  }
  assert.deepEqual(records(env), []);
});

test("127.0.0.1 and localhost on one port are two sites, and two paths of one host are one site", async (t) => {
  const env = await bootPrompts(t, { sites: { always: [SITE] } });
  await own(env, CLIENT, SECOND_TAB, "http://127.0.0.1:8765/other/path.html?q=2");
  await own(env, CLIENT, THIRD_TAB, OTHER_URL);

  assert.equal((await send(env, "read_page", { tab_id: TAB })).ok, true);
  assert.equal((await send(env, "read_page", { tab_id: SECOND_TAB })).ok, true);
  assert.equal(promptOf(await send(env, "read_page", { tab_id: THIRD_TAB })).site, OTHER_SITE);
});

for (const choice of ["session", "always"] as const) {
  test(`HOP "${choice}" writes the site key to its list before prompt_result, and a request of a second client on the site runs with no prompt`, async (t) => {
    const env = await bootPrompts(t, { sites: {} });
    const prompt = promptOf(await send(env, "read_page", { tab_id: TAB }));

    await answer(env, prompt.id, "allow", { choice });

    assert.deepEqual(lists(env), choice === "always" ? { always: [SITE], session: undefined } : { always: [], session: [SITE] });
    assert.deepEqual(results(env), [promptResult(prompt.id, { answer: "allow", choice })]);
    const other = await send(env, "read_page", { tab_id: OTHER_TAB }, OTHER_CLIENT);
    assert.equal(other.ok, true);
    assert.equal("grant" in other, false, "a saved answer is no grant");
    assert.equal((await send(env, "read_page", { tab_id: TAB })).ok, true, "the second send of the first client");
    assert.deepEqual(grants(env), []);
    assert.equal(env.handled.length, 2);
  });
}

test("after a worker start both saved answers pass, and with an empty session area and the same local area only always passes (J8)", async (t) => {
  const env = await bootPrompts(t, { sites: { always: [SITE], session: [OTHER_SITE] } });
  const tabs: [number, string][] = [
    [TAB, LOCAL_URL],
    [THIRD_TAB, OTHER_URL],
  ];
  await restartKit(env, tabs);
  assert.equal((await send(env, "read_page", { tab_id: TAB })).ok, true);
  assert.equal((await send(env, "read_page", { tab_id: THIRD_TAB })).ok, true);

  // Chrome empties the session area when the last window of the profile closes (J8, #285).
  env.chrome.storage.session.data = {};
  await restartKit(env, tabs);

  assert.equal((await send(env, "read_page", { tab_id: TAB })).ok, true, "always");
  assert.equal(promptOf(await send(env, "read_page", { tab_id: THIRD_TAB })).site, OTHER_SITE, "session is gone");
});

test("Allow once lets the same request run one time and writes neither list", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  const prompt = promptOf(await send(env, "act", actType()));

  await answer(env, prompt.id, "allow", { choice: "once" });
  const ran = await send(env, "act", actType());
  const next = promptOf(await send(env, "act", actType()));

  assert.equal(ran.ok, true);
  assert.deepEqual(ran.grant, SITE_GRANT);
  assert.notEqual(next.id, prompt.id, "the grant ended with the response");
  assert.equal(env.handled.length, 1);
  assert.deepEqual(lists(env), { always: [], session: undefined });
});

test("Decline sends prompt_result with site_not_allowed of the source user, changes neither list, and the repeat gets the kept decline", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  const prompt = promptOf(await send(env, "act", actType()));

  await answer(env, prompt.id, "decline");
  const repeat = await send(env, "act", actType());

  assert.deepEqual(results(env), [promptResult(prompt.id, { answer: "decline", error: SITE_DECLINED })]);
  assert.deepEqual(repeat.error, SITE_DECLINED);
  assert.deepEqual(repeat.grant, SITE_GRANT);
  assert.deepEqual(lists(env), { always: [], session: undefined });
  assert.deepEqual(env.handled, []);
  assert.deepEqual(commands(env.chrome), [], "no Input command");
});

test("HOP two clients that ask for one site get one record with two waiters and one prompt id, and the window names both with two path lines (R12)", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  const first = promptOf(await send(env, "read_page", { tab_id: TAB }));
  const second = promptOf(await send(env, "read_page", { tab_id: OTHER_TAB }, OTHER_CLIENT));

  assert.equal(second.id, first.id);
  assert.deepEqual(records(env).map(({ waiters }) => waiters.map(({ client }: any) => client)), [[CLIENT, OTHER_CLIENT]]);
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body), [
    "LBA",
    `Allow hermes and codex to use ${SITE}?`,
    PATH,
    PATH,
    SITE_NOTE,
    SAVED_NOTE,
    ...SITE_BUTTONS,
  ]);
});

const ONE_CLIENT = [`Allow hermes to use ${SITE}?`, PATH, SITE_NOTE, SAVED_NOTE, ...SITE_BUTTONS];

test("the site prompt has the copy of P2 in the window, and the queue line shows with two open prompts", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  promptOf(await send(env, "read_page", { tab_id: TAB }));
  const window = await openPromptPage(env);
  assert.deepEqual(textsOf(window.doc.body), ["LBA", ...ONE_CLIENT]);

  await own(env, CLIENT, THIRD_TAB, OTHER_URL);
  promptOf(await send(env, "read_page", { tab_id: THIRD_TAB }));
  await flush();
  assert.deepEqual(textsOf(window.doc.body), ["LBA", "Request 1 of 2", ...ONE_CLIENT]);
});

test("the site prompt has the copy of P1 in the side panel, first in the panel", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  const panel = await openPanel(env);
  promptOf(await send(env, "read_page", { tab_id: TAB }));
  await flush();
  assert.deepEqual(records(env).map(({ surface }) => surface), ["panel"]);
  assert.deepEqual(textsOf(panel.body).slice(0, ONE_CLIENT.length), ONE_CLIENT);
});

test("with the side panel closed the prompt opens in the window and the badge is ?", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  promptOf(await send(env, "read_page", { tab_id: TAB }));
  await flush();

  assert.deepEqual(records(env).map(({ surface }) => surface), ["window"]);
  assert.equal(env.chrome.windows.createCalls.length, 1);
  assert.match(env.chrome.windows.createCalls[0].url ?? "", /prompt\.html$/);
  assert.equal(env.chrome.action.text, "?");
});

test("a remove_site with a site in neither list, with a site that is no string, or of another type changes nothing, and a good one removes the site from its list", async (t) => {
  const env = await bootPrompts(t, { sites: { always: [SITE], session: [OTHER_SITE] } });
  const writes = [env.chrome.storage.local.writes, env.chrome.storage.session.writes];
  for (const message of [
    { type: "remove_site", site: "b.example" },
    { type: "remove_site", site: 7 },
    { type: "remove_site" },
    { type: "remove_sites", site: SITE },
    "remove_site",
  ]) {
    await env.chrome.runtime.sendMessage(message);
    await flush();
  }
  assert.deepEqual(lists(env), { always: [SITE], session: [OTHER_SITE] });
  assert.deepEqual([env.chrome.storage.local.writes, env.chrome.storage.session.writes], writes);

  await env.chrome.runtime.sendMessage({ type: "remove_site", site: OTHER_SITE });
  await flush();
  assert.deepEqual(lists(env), { always: [SITE], session: undefined });
  await env.chrome.runtime.sendMessage({ type: "remove_site", site: SITE });
  await flush();
  assert.deepEqual(lists(env), { always: undefined, session: undefined });
  assert.equal(promptOf(await send(env, "read_page", { tab_id: TAB })).site, SITE, "the next request asks again");
});

// D25: the dialog step comes before the step site, so the fix reads only a saved answer.
for (const [name, sites, fix] of [
  ["an always answer", { always: [SITE] }, ACT_FIX],
  ["a session answer", { session: [SITE] }, ACT_FIX],
  ["no saved answer", {}, PERSON_FIX],
] as const) {
  test(`the fix of dialog_open on a loopback page with ${name} is ${JSON.stringify(fix)}`, async (t) => {
    const env = await bootPrompts(t, { sites });
    env.mods.dialog.dialogOpened(TAB, CLIENT, { type: "alert", message: "Hi" });
    const response = await send(env, "read_page", { tab_id: TAB });
    assert.equal(response.error.code, "dialog_open");
    assert.equal(response.error.fix, fix);
  });
}

test("the fix of dialog_open names the person while a once grant of the site is open", async (t) => {
  const env = await bootPrompts(t, { sites: {} });
  const prompt = promptOf(await send(env, "read_page", { tab_id: TAB }));
  await answer(env, prompt.id, "allow", { choice: "once" });
  assert.equal(grants(env).length, 1);

  env.mods.dialog.dialogOpened(TAB, CLIENT, { type: "alert", message: "Hi" });
  const response = await send(env, "read_page", { tab_id: TAB });

  assert.equal(response.error.fix, PERSON_FIX);
});

test("a press of Remove in the panel removes the key from its store, and the next request on that site asks again", async (t) => {
  const env = await bootPrompts(t, { sites: { always: [SITE] } });
  const doc = await openPanel(env);
  const button = findAll(doc.body, "button").find((one) => one.getAttribute("aria-label") === `Remove ${SITE}`);
  assert.ok(button, "the line of the site has its Remove");

  button.click();
  await flush();

  assert.equal(env.chrome.storage.local.data.site_always, undefined);
  assert.equal(promptOf(await send(env, "read_page", { tab_id: TAB })).site, SITE);
});
