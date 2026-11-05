import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  bootPage,
  bootWorker,
  CLIENT,
  clientGone,
  type Env,
  errorsLogged,
  fakeChrome,
  FIRST_WINDOW,
  flush,
  NO_RECEIVER,
  openEntry,
  openPanel,
  openPromptPage,
  readFixture,
  responseTo,
} from "./fake_chrome.ts";
import { allTags, type FakeElement, find, textsOf } from "./fake_dom.ts";

const BROWSER = "browser-1";
const OTHER_CLIENT = "777";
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

const ARGS = {
  browser_id: BROWSER,
  label: "Work",
  profile_directory: "Profile 1",
  client_name: "hermes",
  client_path: "/bin/hermes",
};

async function pageWith(t: TestContext, session: object) {
  const env = bootPage(t, fakeChrome({ storage: { session } }));
  return { ...env, page: await openPromptPage(env) };
}

function button(root: FakeElement, text: string) {
  const found = find(root, "button", text);
  assert.ok(found, `no button ${text}`);
  return found;
}

const results = (env: Env) => env.port.posted.filter((frame) => frame.name === "bind_result");
const resultFrame = (answer: string, browser_id = BROWSER) => [
  { v: 1, type: "event", name: "bind_result", browser_id, answer },
];

async function bound(env: Env, args: object = ARGS) {
  const frame = readFixture("control_bind_prompt.json");
  env.port.deliver({ ...frame, id: "bind", client: CLIENT, args });
  await flush();
  return responseTo(env.port, "bind");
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

test("Confirm in the panel sends confirmed", async (t) => {
  const env = await bootWorker(t);
  const doc = await openPanel(env);
  await bound(env);
  assert.deepEqual(env.chrome.windows.createCalls, []);

  button(doc.body, "Confirm").click();
  await flush();

  assert.deepEqual(results(env), resultFrame("confirmed"));
  assert.deepEqual(env.chrome.storage.session.data.prompts, {});
  assert.equal(find(doc.body, "button", "Confirm"), undefined);
});

test("Decline in the panel sends declined", async (t) => {
  const env = await bootWorker(t);
  const doc = await openPanel(env);
  await bound(env);

  button(doc.body, "Decline").click();
  await flush();

  assert.deepEqual(results(env), resultFrame("declined"));
  assert.equal(find(doc.body, "button", "Decline"), undefined);
});

test("Decline in the window sends declined", async (t) => {
  const env = await bootWorker(t);
  await bound(env);
  const { prompt_window } = env.chrome.storage.session.data;
  const { doc } = await openPromptPage(env);

  button(doc.body, "Decline").click();
  await flush();

  assert.deepEqual(results(env), resultFrame("declined"));
  assert.equal(env.chrome.windows.has(prompt_window), false);
});

test("a click with no worker keeps the prompt and logs the failure", async (t) => {
  const { page } = await pageWith(t, { prompts: { [BROWSER]: RECORD } });
  button(page.doc.body, "Confirm").click();
  await flush();
  assert.deepEqual(textsOf(page.doc.body), WINDOW_PROMPT);
  assert.deepEqual(errorsLogged().map(String), [`Error: ${NO_RECEIVER}`]);
});

test("closing the panel moves the prompt, and the window page answers it", async (t) => {
  const env = await bootWorker(t);
  await openPanel(env);
  await bound(env);

  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  const { doc } = await openPromptPage(env);
  assert.deepEqual(textsOf(doc.body), WINDOW_PROMPT);

  button(doc.body, "Confirm").click();
  await flush();

  assert.deepEqual(results(env), resultFrame("confirmed"));
  assert.deepEqual(env.chrome.storage.session.data.prompts, {});
});

test("client_gone turns an open window page withdrawn, and Close sends nothing", async (t) => {
  const env = await bootWorker(t);
  await bound(env);
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body), WINDOW_PROMPT);

  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);

  button(page.doc.body, "Close").click();
  env.chrome.closeWindow(env.chrome.storage.session.data.prompt_window);
  await flush();
  assert.equal(page.closes, 1);
  assert.deepEqual(results(env), []);
});

test("a withdrawn page shows the next prompt when the window is reused", async (t) => {
  const env = await bootWorker(t);
  await bound(env);
  const page = await openPromptPage(env);
  env.port.deliver(clientGone());
  await flush();

  const frame = readFixture("control_bind_prompt.json");
  const args = { ...ARGS, client_name: "codex", client_path: "/bin/codex" };
  env.port.deliver({ ...frame, id: "two", client: OTHER_CLIENT, args });
  await flush();

  assert.deepEqual(textsOf(page.doc.body).slice(1, 3), [
    "Record this browser as Work (Profile 1) for codex?",
    "/bin/codex",
  ]);
  assert.equal(env.chrome.windows.createCalls.length, 1);
});

test("HOP bind_prompt control to bind_result frame through a Confirm click", async (t) => {
  const env = await bootWorker(t);
  const fixture = readFixture("control_bind_prompt.json");
  const args = {
    browser_id: "browser-hop",
    label: "Hop label",
    profile_directory: "Profile 7",
    client_name: "hop-client",
    client_path: "/opt/hop/client",
  };
  assert.deepEqual(Object.keys(args), Object.keys(fixture.args));

  env.port.deliver({ ...fixture, id: "hop", client: CLIENT, args });
  await flush();
  assert.deepEqual(responseTo(env.port, "hop"), {
    v: 1,
    type: "response",
    ok: true,
    id: "hop",
    client: CLIENT,
    result: {},
  });

  const { doc } = await openPromptPage(env);
  assert.deepEqual(textsOf(doc.body), [
    "LBA",
    "Record this browser as Hop label (Profile 7) for hop-client?",
    "/opt/hop/client",
    "This records a name. It does not start or stop the agent.",
    "Confirm",
    "Decline",
  ]);

  button(doc.body, "Confirm").click();
  await flush();

  assert.deepEqual(results(env), [
    { v: 1, type: "event", name: "bind_result", browser_id: "browser-hop", answer: "confirmed" },
  ]);
});
