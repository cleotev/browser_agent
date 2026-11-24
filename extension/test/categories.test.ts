// The high-risk categories (#262; spec 17.4, Injection, modes, categories, items 6 to 8; plan
// D70, A14, A24, A32, R4, R12; UC50): the built-in site lists, the sites and the blocks of the
// hello lists, the setting category_allow of the side panel, the session key category_state,
// and the block "Categories". The act and navigate handlers record their calls (prompt_kit.ts),
// so only the checks of the pipeline run. The guard of M2.1 refuses each act on a site that is
// not on a loopback host until #264, so the tests of a real category site swap that step. The
// real act on a category site in the protected step of its handler is in tab_mode.test.ts.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { BUILTIN_SITES } from "../dist/categories.js";
import { CATEGORIES } from "../dist/proto.js";
import { siteKey } from "../dist/site_key.js";
import { CLIENT, clientGone, type Env, FIRST_WINDOW, flush, openPanel, panelWith, recordedPage, restart, sayHello, sayLists, TEST_SITES } from "./fake_chrome.ts";
import { find, findAll, textsOf } from "./fake_dom.ts";
import { answer, bootPrompts, kindsAgain, OTHER_CLIENT, OTHER_TAB, own, promptOf, records, recordingTools, results, send, TAB } from "./prompt_kit.ts";

const CHASE = "https://online.chase.com/";
const MYBANK = "https://www.mybank.example/";
const SITES = { always: [...TEST_SITES, "chase.com", "mybank.example"] };
const ASK_ALL = { financial: "ask", adult: "ask", piracy: "ask" };
const STATES = ["ask", "allowed", "blocked_user", "blocked_organization"];

function siteBlocked(source: string) {
  return { code: "site_blocked", message: `This site is blocked (source: ${source}).`, fix: "Do not open this site. Tell the user that it is blocked.", source };
}

function declined(source: string) {
  return { code: "protected_action_declined", message: `The user declined this action (source: ${source}).`, fix: "Do not try this action again. Ask the user what to do.", source };
}

// The guard of M2.1 lets an act pass only on a loopback host (spec 17.3, Guard). #264 removes it.
function noGuard(env: Env) {
  env.mods.pipeline.steps.guard = async () => null;
}

async function bootCategories(t: TestContext) {
  const env = await bootPrompts(t, { sites: SITES });
  noGuard(env);
  return env;
}

async function onSite(env: Env, tabId: number, url: string) {
  env.chrome.tabs.state.set(tabId, { ...env.chrome.tabs.state.get(tabId), url });
  await flush();
}

let refs = 0;
// A hover with a new ref each time, so no kept answer of an earlier call decides.
const hover = (tabId = TAB) => ({ tab_id: tabId, action: "hover", ref: `e${++refs}` });

async function category(env: Env, type: "category_allow" | "category_ask", id: string) {
  await env.chrome.runtime.sendMessage({ type, category: id });
  await flush();
}

const stateOf = (env: Env) => env.chrome.storage.session.data.category_state;
const allowOf = (env: Env) => env.chrome.storage.local.data.category_allow;

// --- The ask on a category site, Allow, and Ask again (D70, A14, R12)

test("UC50 an act on https://online.chase.com/ asks with ask_each and the reason financial, Allow for Financial services lets it run with no prompt, Ask again asks again, and the setting is in chrome.storage.local and holds after a worker start", async (t) => {
  const env = await bootCategories(t);
  await onSite(env, TAB, CHASE);

  const asked = await send(env, "act", hover());
  const prompt = promptOf(asked);
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", kind: "protected", rules: ["ask_each"], source: "builtin", site: "chase.com" });
  assert.deepEqual(records(env)[0].show, { action: "hover", ask_each_reason: "financial" });
  assert.equal(JSON.stringify(asked).includes("financial"), false, "R12: the reason is in no field of the response");
  assert.deepEqual(env.handled, []);
  await answer(env, prompt.id, "decline");

  await category(env, "category_allow", "financial");
  assert.deepEqual(allowOf(env), ["financial"]);
  assert.equal(stateOf(env).financial, "allowed");
  const ran = await send(env, "act", hover());
  assert.equal(ran.ok, true, JSON.stringify(ran.error ?? ran.prompt));
  assert.equal(env.handled.length, 1);

  await category(env, "category_ask", "financial");
  assert.equal(allowOf(env), undefined);
  assert.equal(stateOf(env).financial, "ask");
  promptOf(await send(env, "act", hover()));

  await category(env, "category_allow", "financial");
  await restart(env, { ...kindsAgain(), after: recordingTools(env.handled) });
  await flush();
  assert.deepEqual(allowOf(env), ["financial"]);
  assert.deepEqual(stateOf(env), { ...ASK_ALL, financial: "allowed" });
  noGuard(env);
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, CHASE);
  const after = await send(env, "act", hover());
  assert.equal(after.ok, true, JSON.stringify(after.error ?? after.prompt));
});

test("a tab that leaves the category site asks no more, and a site of no category asks nothing", async (t) => {
  const env = await bootCategories(t);
  await onSite(env, TAB, "https://www.paypal.com/myaccount");
  promptOf(await send(env, "act", hover()));
  await onSite(env, TAB, "https://example.com/");
  const ran = await send(env, "act", hover());
  assert.equal(ran.ok, true, JSON.stringify(ran.error ?? ran.prompt));
  // read_page, navigate, and tab_open get no ask_each (D69).
  await onSite(env, TAB, CHASE);
  for (const [tool, args] of [["read_page", { tab_id: TAB }], ["navigate", { tab_id: TAB, url: "https://www.chase.com/a" }], ["tab_open", { url: "https://chase.com/" }]] as const) {
    const response = await send(env, tool, args);
    assert.equal(response.ok, true, `${tool}: ${JSON.stringify(response.error ?? response.prompt)}`);
  }
});

// --- Blocked categories (D70, A14)

test("with block_categories financial of the organization, navigate to https://chase.com/ returns site_blocked with the source organization and no category text, a user block of the other client keeps blocked_organization, an Allow changes nothing, and a user block alone gives blocked_user also with the id in category_allow", async (t) => {
  const env = await bootCategories(t);
  const { categoryState } = env.mods.categories;

  await sayLists(env, { block_categories: [{ category: "financial", source: "organization" }] });
  const blocked = await send(env, "navigate", { tab_id: TAB, url: "https://chase.com/" });
  assert.deepEqual(blocked.error, siteBlocked("organization"));
  const wire = JSON.stringify(blocked).toLowerCase();
  for (const text of ["financial", "category"]) assert.equal(wire.includes(text), false, text);
  assert.deepEqual(env.handled, [], "no Page.navigate: the handler did not run");
  assert.equal(await categoryState("financial"), "blocked_organization");

  await sayLists(env, { block_categories: [{ category: "financial", source: "user" }] }, OTHER_CLIENT, "codex");
  assert.equal(await categoryState("financial"), "blocked_organization");
  await category(env, "category_allow", "financial");
  assert.equal(allowOf(env), undefined, "a block takes no Allow");
  assert.equal(stateOf(env).financial, "blocked_organization");

  await sayLists(env, {});
  assert.equal(await categoryState("financial"), "blocked_user");
  assert.deepEqual((await send(env, "navigate", { tab_id: TAB, url: "https://www.chase.com/" })).error, siteBlocked("user"));

  await sayLists(env, {}, OTHER_CLIENT, "codex");
  await category(env, "category_allow", "financial");
  assert.equal(stateOf(env).financial, "allowed");
  await sayLists(env, { block_categories: [{ category: "financial", source: "user" }] }, OTHER_CLIENT, "codex");
  assert.deepEqual(allowOf(env), ["financial"]);
  assert.equal(await categoryState("financial"), "blocked_user");
  assert.equal(stateOf(env).financial, "blocked_user");
  assert.deepEqual((await send(env, "navigate", { tab_id: TAB, url: "https://chase.com/" })).error, siteBlocked("user"));
  assert.deepEqual((await send(env, "tab_open", { url: "https://paypal.com/" })).error, siteBlocked("user"));
});

test("a blocked category gives the session rules each of its sites, also a site of category_sites, and an act on a tab that is on such a site gets site_blocked", async (t) => {
  const env = await bootCategories(t);
  await sayLists(env, {
    block_categories: [{ category: "piracy", source: "organization" }],
    category_sites: [{ category: "piracy", site: "warez.example", source: "user" }],
  });
  await flush();
  const domains = env.chrome.declarativeNetRequest.rules.flatMap((rule: any) => rule.condition.requestDomains ?? []);
  for (const site of [...BUILTIN_SITES.piracy, "warez.example"]) assert.ok(domains.includes(site), site);
  assert.equal(domains.includes("chase.com"), false);
  assert.equal(env.mods.lists.blockOf("https://dl.warez.example/x"), "organization");

  await onSite(env, TAB, "https://thepiratebay.org/");
  assert.deepEqual((await send(env, "act", hover())).error, siteBlocked("organization"));
});

// --- Sites of the policy lists and their sources (A24, R4)

test("A24 with a category_sites item of the user, an act on https://www.mybank.example/ asks with the source user and a decline returns protected_action_declined with the source user, and the same item of the organization gives the source organization in the prompt and in the decline", async (t) => {
  const env = await bootCategories(t);
  await onSite(env, TAB, MYBANK);
  for (const source of ["user", "organization"]) {
    await sayLists(env, { category_sites: [{ category: "financial", site: "mybank.example", source }] });
    const prompt = promptOf(await send(env, "act", hover()));
    assert.deepEqual({ ...prompt, id: "id" }, { id: "id", kind: "protected", rules: ["ask_each"], source, site: "mybank.example" });
    assert.equal(records(env)[0].show.ask_each_reason, "financial");
    await answer(env, prompt.id, "decline");
    assert.deepEqual(results(env).at(-1).error, declined(source), source);
  }
  assert.deepEqual(env.handled, []);
});

test("R4 a category_sites entry localhost:8765 matches a page on that host and port and not one on another port, and a built-in site keeps the source builtin beside a policy entry of the user", async (t) => {
  const env = await bootCategories(t);
  await sayLists(env, { category_sites: [{ category: "adult", site: "localhost:8765", source: "user" }, { category: "financial", site: "chase.com", source: "user" }] });
  await onSite(env, TAB, "http://localhost:8765/m22/plain-a.html");
  promptOf(await send(env, "act", hover()));
  assert.equal(records(env)[0].show.ask_each_reason, "adult");

  await onSite(env, OTHER_TAB, "http://localhost:8766/m22/plain-b.html");
  const other = await send(env, "act", hover(OTHER_TAB), OTHER_CLIENT);
  assert.equal(other.ok, true, JSON.stringify(other.error ?? other.prompt));

  const { categoryOf } = env.mods.categories;
  assert.deepEqual(categoryOf("https://online.chase.com/"), [{ category: "financial", source: "user" }], "the highest source of the entries");
  assert.deepEqual(categoryOf("http://localhost:8765/x"), [{ category: "adult", source: "user" }]);
  assert.deepEqual(categoryOf("http://localhost:8766/x"), []);
  assert.deepEqual(categoryOf("https://chase.com.evil.example/"), []);
  assert.deepEqual(categoryOf("https://notchase.com/"), []);
  assert.deepEqual(categoryOf("about:blank"), []);
});

test("A24 client_gone of the client that sent the lists removes its blocks and its sites", async (t) => {
  const env = await bootCategories(t);
  await sayLists(env, {
    block_categories: [{ category: "financial", source: "user" }],
    category_sites: [{ category: "adult", site: "mybank.example", source: "user" }],
  }, OTHER_CLIENT, "codex");
  const { categoryOf, categoryState } = env.mods.categories;
  assert.equal(env.mods.lists.blockOf("https://chase.com/"), "user");
  assert.deepEqual(categoryOf(MYBANK), [{ category: "adult", source: "user" }]);
  assert.equal(stateOf(env).financial, "blocked_user");

  env.port.deliver(clientGone(OTHER_CLIENT));
  await flush();

  assert.equal(env.mods.lists.blockOf("https://chase.com/"), null);
  assert.deepEqual(categoryOf(MYBANK), []);
  assert.equal(await categoryState("financial"), "ask");
  assert.deepEqual(stateOf(env), ASK_ALL);
  const domains = env.chrome.declarativeNetRequest.rules.flatMap((rule: any) => rule.condition.requestDomains ?? []);
  assert.equal(domains.includes("chase.com"), false);
});

// --- The built-in lists

test("each built-in entry is in lower case, is in one list only, equals its own site key, and puts its subdomains in its category", () => {
  assert.deepEqual(Object.keys(BUILTIN_SITES), [...CATEGORIES]);
  const seen = new Set<string>();
  for (const id of CATEGORIES) {
    const sites: readonly string[] = BUILTIN_SITES[id];
    assert.ok(sites.length > 0, id);
    for (const site of sites) {
      assert.equal(site, site.toLowerCase(), site);
      assert.equal(siteKey(`https://${site}/`), site, site);
      assert.equal(seen.has(site), false, `${site} is in one list only`);
      seen.add(site);
    }
  }
  assert.equal(seen.size, 42 + 15 + 10);
});

test("a built-in site and its subdomains are in the category with the source builtin", async (t) => {
  const env = await bootCategories(t);
  const { categoryOf } = env.mods.categories;
  for (const id of CATEGORIES) {
    for (const site of BUILTIN_SITES[id]) {
      assert.deepEqual(categoryOf(`https://www.${site}/a`), [{ category: id, source: "builtin" }], site);
    }
  }
});

// --- category_state (A32)

test("A32 category_state holds ask, allowed, blocked_user, or blocked_organization for each of the three ids, after a worker start and after each change, and never another value", async (t) => {
  const env = await bootCategories(t);
  const values: unknown[] = [];
  const watch = (changes: any) => {
    if ("category_state" in changes && changes.category_state.newValue !== undefined) values.push(changes.category_state.newValue);
  };
  env.chrome.storage.session.onChanged.addListener(watch);
  env.chrome.storage.session.onChanged.keep.add(watch);
  assert.deepEqual(stateOf(env), ASK_ALL, "the start wrote it");

  await category(env, "category_allow", "adult");
  assert.deepEqual(stateOf(env), { ...ASK_ALL, adult: "allowed" });
  await sayLists(env, { block_categories: [{ category: "piracy", source: "user" }] });
  assert.deepEqual(stateOf(env), { ...ASK_ALL, adult: "allowed", piracy: "blocked_user" });
  await sayLists(env, { block_categories: [{ category: "financial", source: "organization" }] }, OTHER_CLIENT, "codex");
  assert.deepEqual(stateOf(env), { financial: "blocked_organization", adult: "allowed", piracy: "blocked_user" });

  await restart(env, { ...kindsAgain(), after: recordingTools(env.handled) });
  await flush();
  assert.deepEqual(stateOf(env), { ...ASK_ALL, adult: "allowed" }, "a worker start drops the lists");

  const reached = new Set<string>();
  for (const value of values) {
    assert.deepEqual(Object.keys(value as object), [...CATEGORIES]);
    for (const state of Object.values(value as object)) {
      assert.ok(STATES.includes(state), state);
      reached.add(state);
    }
  }
  assert.deepEqual([...reached].sort(), [...STATES].sort());
});

test("a message of another form, an unknown category, or Ask again for a category that is not allowed writes nothing", async (t) => {
  const env = await bootCategories(t);
  const writes = env.chrome.storage.local.writes;
  for (const message of [{ type: "category_allow" }, { type: "category_allow", category: "news" }, { type: "category_allow", category: "Financial" }, { type: "category_ask", category: "adult" }, { type: "allow_category", category: "adult" }]) {
    await env.chrome.runtime.sendMessage(message);
    await flush();
  }
  assert.equal(env.chrome.storage.local.writes, writes);
  assert.equal(allowOf(env), undefined);
  assert.deepEqual(stateOf(env), ASK_ALL);
});

// --- The block "Categories" of the side panel (U1, U2)

test("U1 the block Categories comes after Sites and shows the state of each category from category_state, with Allow or Ask again only where they apply", async (t) => {
  const { doc } = await panelWith(t, { category_state: { financial: "allowed", adult: "blocked_organization", piracy: "blocked_user" } });
  const texts = textsOf(doc.body);
  const start = texts.indexOf("Categories");
  assert.ok(start > texts.indexOf("Sites"), "after the block Sites");
  assert.deepEqual(texts.slice(start, start + 5), [
    "Categories",
    "Financial services · allowed",
    "Ask again",
    "Adult content · blocked by your organization",
    "Pirated content · blocked by you",
  ]);
});

test("the Allow and Ask again buttons of the block send the category messages", async (t) => {
  const page = recordedPage(t, { category_state: { financial: "allowed", adult: "ask", piracy: "ask" } });
  const doc = await openPanel(page, FIRST_WINDOW);
  const buttonOf = (label: string) => findAll(doc.body, "button").find((button) => button.getAttribute("aria-label") === label)!;
  buttonOf("Allow Adult content").click();
  buttonOf("Ask again for Financial services").click();
  assert.deepEqual(page.sent, [{ type: "category_allow", category: "adult" }, { type: "category_ask", category: "financial" }]);
});

test("an Allow in the panel reaches the worker, which writes the setting and category_state, and the panel repaints", async (t) => {
  const env = await bootCategories(t);
  const panel = await openPanel(env, FIRST_WINDOW);
  const allow = findAll(panel.body, "button").find((button) => button.getAttribute("aria-label") === "Allow Pirated content")!;
  allow.click();
  await flush();
  assert.deepEqual(allowOf(env), ["piracy"]);
  assert.equal(stateOf(env).piracy, "allowed");
  assert.ok(textsOf(panel.body).includes("Pirated content · allowed"));
  assert.ok(find(panel.body, "button", "Ask again"));
});
