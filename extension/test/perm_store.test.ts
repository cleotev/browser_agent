// The two stores of the saved site answers (#252; spec 17.4, Site permission, items 4 and 7,
// and Storage): site_always in chrome.storage.local, site_session in chrome.storage.session,
// on the store chain of the worker.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { siteLines } from "../dist/sites_view.js";
import { bootWorker, type Env, fakeChrome } from "./fake_chrome.ts";
import { sitesStorage } from "./prompt_kit.ts";

async function bootStore(t: TestContext, sites: { always?: string[]; session?: string[] } = {}) {
  return bootWorker(t, { chrome: fakeChrome({ storage: sitesStorage(sites) }) });
}

function stored(env: Env) {
  return [env.chrome.storage.local.data.site_always, env.chrome.storage.session.data.site_session];
}

test("answerOf gives always, session, or null, and always wins for a site in both lists", async (t) => {
  const env = await bootStore(t, { always: ["a.example", "both.example"], session: ["b.example", "both.example"] });
  const { answerOf } = env.mods.permStore;
  assert.equal(await answerOf("a.example"), "always");
  assert.equal(await answerOf("b.example"), "session");
  assert.equal(await answerOf("both.example"), "always");
  assert.equal(await answerOf("c.example"), null);
});

test("saveSite adds the site to the list of its choice once, and answerOf reads it on the chain right after", async (t) => {
  const env = await bootStore(t);
  const { answerOf, saveSite } = env.mods.permStore;

  const saved = saveSite("a.example", "always");
  assert.equal(await answerOf("a.example"), "always", "the read after the write sees it");
  await saved;
  await saveSite("a.example", "always");
  await saveSite("b.example", "session");
  await saveSite("b.example", "session");

  assert.deepEqual(stored(env), [["a.example"], ["b.example"]]);
});

test("removeSite removes the site from both lists, a list with no site left goes, and a site in neither list writes nothing", async (t) => {
  const env = await bootStore(t, { always: ["a.example", "b.example"], session: ["a.example"] });
  const { removeSite } = env.mods.permStore;
  const { local, session } = env.chrome.storage;

  await removeSite("a.example");
  assert.deepEqual(stored(env), [["b.example"], undefined]);

  const writes = [local.writes, session.writes];
  await removeSite("c.example");
  assert.deepEqual([local.writes, session.writes], writes);
  assert.deepEqual(stored(env), [["b.example"], undefined]);
});

test("savedSites gives always first, then session, each by name, and a site in both lists once", async (t) => {
  const env = await bootStore(t, {
    always: ["shop.example", "example.com"],
    session: ["localhost:8765", "127.0.0.1:8765", "example.com"],
  });
  const lines = [
    { site: "example.com", kind: "always" },
    { site: "shop.example", kind: "always" },
    { site: "127.0.0.1:8765", kind: "session" },
    { site: "localhost:8765", kind: "session" },
  ];
  assert.deepEqual(await env.mods.permStore.savedSites(), lines);
  assert.deepEqual(siteLines([], []), []);
});
