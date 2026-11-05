import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  bootPage,
  CLIENT,
  fakeChrome,
  flush,
  openEntry,
  openPromptPage,
} from "./fake_chrome.ts";
import { allTags, type FakeElement, find, textsOf } from "./fake_dom.ts";

const BROWSER = "browser-1";
const WAITER = { client: CLIENT, client_name: "hermes", client_path: "/bin/hermes" };
const RECORD = {
  label: "Work",
  profile_directory: "Profile 1",
  waiters: [WAITER],
  surface: "window",
};
const WINDOW_PROMPT = [
  "LBA",
  "Record this browser as Work (Profile 1) for hermes?",
  "/bin/hermes",
  "This records a name. It does not start or stop the agent.",
  "Confirm",
  "Decline",
];
const WITHDRAWN = ["This request ended.", "Close"];

async function pageWith(t: TestContext, session: object) {
  const env = bootPage(t, fakeChrome({ storage: { session } }));
  return { ...env, page: await openPromptPage(env) };
}

function button(root: FakeElement, text: string) {
  const found = find(root, "button", text);
  assert.ok(found, `no button ${text}`);
  return found;
}

test("renders the bind prompt in the window with heading LBA", async (t) => {
  const { page } = await pageWith(t, { prompts: { [BROWSER]: RECORD } });
  assert.deepEqual(textsOf(page.doc.body), [
    "LBA",
    "Record this browser as Work (Profile 1) for hermes?",
    "/bin/hermes",
    "This records a name. It does not start or stop the agent.",
    "Confirm",
    "Decline",
  ]);
});

test("renders withdrawn", async (t) => {
  const { page } = await pageWith(t, {});
  assert.deepEqual(textsOf(page.doc.body), ["This request ended.", "Close"]);
});

test("a record with panel surface renders withdrawn", async (t) => {
  const prompts = { [BROWSER]: { ...RECORD, surface: "panel", panel_window_id: 1 } };
  const { page } = await pageWith(t, { prompts });
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);
});

test("the second waiter names the prompt after the first leaves", async (t) => {
  const waiters = [{ client: "777", client_name: "codex", client_path: "/bin/codex" }];
  const { page } = await pageWith(t, { prompts: { [BROWSER]: { ...RECORD, waiters } } });
  assert.deepEqual(textsOf(page.doc.body).slice(1, 3), [
    "Record this browser as Work (Profile 1) for codex?",
    "/bin/codex",
  ]);
});

test("the withdrawn page shows a reused prompt on a storage change", async (t) => {
  const { chrome, page } = await pageWith(t, { prompts: {} });
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);

  await chrome.storage.session.set({ prompts: { [BROWSER]: RECORD } });
  await flush();

  assert.deepEqual(textsOf(page.doc.body), WINDOW_PROMPT);
});

test("a removed prompt turns the page withdrawn", async (t) => {
  const { chrome, page } = await pageWith(t, { prompts: { [BROWSER]: RECORD } });

  await chrome.storage.session.set({ prompts: {} });
  await flush();

  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);
});

test("a change to another key reads nothing", async (t) => {
  const { chrome } = await pageWith(t, {});
  const { reads } = chrome.storage.session;
  await chrome.storage.session.set({ call_ring: [] });
  await flush();
  assert.equal(chrome.storage.session.reads, reads);
});

test("markup in a record renders as text", async (t) => {
  const markup = "<img src=x onerror=boom>";
  const waiters = [{ ...WAITER, client_name: markup, client_path: markup }];
  const prompts = { [BROWSER]: { ...RECORD, label: markup, profile_directory: markup, waiters } };
  const { page } = await pageWith(t, { prompts });
  assert.equal(allTags(page.doc.body).includes("img"), false);
  assert.deepEqual(textsOf(page.doc.body).slice(1, 3), [
    `Record this browser as ${markup} (${markup}) for ${markup}?`,
    markup,
  ]);
});

test("Close calls the close callback", async (t) => {
  const { page } = await pageWith(t, {});
  assert.equal(page.closes, 0);
  button(page.doc.body, "Close").click();
  assert.equal(page.closes, 1);
});

test("the window entry boots on document", async (t) => {
  const env = bootPage(t, fakeChrome());
  const page = await openEntry(t, env, "prompt");
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);
  button(page.doc.body, "Close").click();
  assert.equal(page.closes, 1);
});
