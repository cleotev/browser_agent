// Downloads (#260, #283; spec 17.4, Downloads): the source tab of a download, the hold, the
// `download` prompt, the claim of an open call, and the events. The worker runs on the fake
// clock with a fake chrome.downloads and the fake debugger events. One test for each of UC24,
// UC25, and UC26, then the rows of plan 5.2 with A20, A22, and A31 (Stop, client_gone, the
// closed source tab, the item that is gone, the replaced tab, the worker start and the port
// loss), and the rulings R1 (a navigate and a tab_open whose load becomes a download) and R16
// (an agent tab with no debugger link), with the join of #283, the file name of the prompt
// (#321), the store download_log with the tool downloads_list (#407), and the filter of #462: an
// old item of the download history gets no hold.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { DOWNLOAD_WAIT_MS, FOLLOW_WAIT_MS, HELD_MAX, JOIN_MS, LOG_MAX } from "../dist/downloads.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { renderPrompt } from "../dist/prompt_view.js";
import {
  answered,
  bootWorker,
  CLIENT,
  clientGone,
  type Env,
  eventsNamed,
  finishQuiet,
  FIRST_ATTACH,
  flush,
  GROUP_REFUSED,
  LOAD_READS,
  openBlank,
  openPromptPage,
  PRESS_DELAY_MS,
  request,
  responseTo,
  restart,
  sayHello,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import {
  actType,
  answer,
  bootPrompts,
  OTHER_CLIENT,
  OTHER_TAB,
  own,
  promptResult,
  records,
  responded,
  results,
  SECOND_TAB,
  send,
  SITE,
  TAB,
} from "./prompt_kit.ts";
import { FakeDocument, find, textsOf } from "./fake_dom.ts";
import { TREE } from "./ax_trees.ts";

const PAGE = "http://127.0.0.1:8765/m22/download.html";
const FILE_URL = "http://127.0.0.1:8765/download?name=report-attachment.txt";
const FILE = "report-attachment.txt";
const USER_TAB = 31; // In no set.
const DOWNLOAD = { kind: "download", rules: ["download"], source: "builtin", site: SITE };

// --- Helpers

// Page.downloadWillBegin on the top session of an attached tab (the J2 record).
function willBegin(env: Env, tabId: number, url = FILE_URL, suggestedFilename = FILE) {
  env.chrome.debugger.emit(tabId, "Page.downloadWillBegin", { frameId: "MAIN", guid: `g-${tabId}`, url, suggestedFilename });
}

// A download starts: Chrome makes the item and fires onCreated. `filename` is empty at
// onCreated (from general knowledge).
function start(env: Env, fields: object = {}) {
  return env.chrome.downloads.start({ url: FILE_URL, finalUrl: FILE_URL, referrer: PAGE, ...fields });
}

function downloadRecords(env: Env): any[] {
  return records(env).filter(({ kind }: any) => kind === "download");
}

function held(env: Env): Record<string, any> {
  return env.chrome.storage.session.data.held_downloads ?? {};
}

function downloadOps(env: Env) {
  return env.chrome.downloads.log.map(({ op }: any) => op);
}

// The stored download_log list of a client id (#407).
function logOf(env: Env, client = CLIENT): any[] | undefined {
  return env.chrome.storage.session.data.download_log?.[client];
}

// The id and the state of each entry of the stored list of CLIENT.
function statesOf(env: Env): { id: number; state: string }[] | undefined {
  return logOf(env)?.map(({ id, state }) => ({ id, state }));
}

// downloads_list of a client: ok with no prompt and no CDP command, a page with url and title ""
// and untrusted, the result {}, no tab_id, and a result of the schema. It gives page.downloads.
async function listOf(env: Env, args: object = {}, client = CLIENT): Promise<any[]> {
  const response = await send(env, "downloads_list", args, client);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal("prompt" in response, false);
  assert.deepEqual(response.cdp, []);
  assert.equal("tab_id" in response.result, false);
  const { downloads, ...page } = response.result.page;
  assert.deepEqual(page, { untrusted: true, url: "", title: "" });
  assert.deepEqual(response.result.result, {});
  validateResult("downloads_list", response.result);
  return downloads;
}

// The op "log declined" goes into the log of chrome.downloads when the download_log entry of the
// id first reads declined, so a test reads the write in the order of the steps of the item.
function markDeclined(env: Env, id: number, client = CLIENT) {
  let marked = false;
  env.chrome.storage.session.onChanged.addListener((changes: any) => {
    const entry = changes.download_log?.newValue?.[client]?.find((one: any) => one.id === id);
    if (marked || entry?.state !== "declined") return;
    marked = true;
    env.chrome.downloads.log.push({ op: "log declined", id });
  });
}

const pending = (env: Env) => eventsNamed(env.port, "download_pending");
const done = (env: Env) => eventsNamed(env.port, "download_done");

function pendingEvent(tab_id: number, client = CLIENT) {
  return { v: PROTOCOL_VERSION, type: "event", name: "download_pending", tab_id, client };
}

function doneEvent(tab_id: number, answer: string, client = CLIENT) {
  return { v: PROTOCOL_VERSION, type: "event", name: "download_done", tab_id, client, answer };
}

// The flushes until a hold has its prompt: the store chain, the router chain, and a window.
async function settle() {
  for (let round = 0; round < 4; round++) await flush();
}

// The worker of the prompt kit (two clients, the tabs TAB and SECOND_TAB of CLIENT on a local
// page) with an `act` that waits on `gate` while it is set, as a click whose quiet wait runs.
async function bootDownloads(t: TestContext) {
  let gate: Promise<void> | null = null;
  let open: (() => void) | null = null;
  const env = await bootPrompts(t, {
    handler: async (call: any) => {
      if (call.tool === "act" && gate !== null) await gate;
      return { result: { tab_id: call.args.tab_id, result: {} } };
    },
  });
  await own(env, CLIENT, TAB, PAGE);
  const hold = () => {
    gate = new Promise((resolve) => {
      open = resolve;
    });
  };
  const release = async () => {
    gate = null;
    open?.();
    await flush();
  };
  return Object.assign(env, { hold, release });
}

async function attach(env: Env, tabId: number) {
  await env.mods.cdp.attach(CLIENT, tabId);
  await flush();
}

// One download of an attached TAB with no open call: the event, then onCreated (the J2 order).
async function heldWithNoCall(env: Env, fields: object = {}) {
  willBegin(env, TAB);
  const id = start(env, fields);
  await settle();
  return { id, record: downloadRecords(env).find(({ key }: any) => key === `download:${id}`) };
}

// --- UC24, UC25, UC26

test("UC24 an act open on the tab ends with ok, its result, and the download prompt; Allow resumes the item and sends only prompt_result", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  env.hold();
  env.port.deliver(request("act-1", "act", actType()));
  await flush();
  assert.equal(answered(env, "act-1"), false);

  willBegin(env, TAB);
  const id = start(env);
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);
  await env.release();

  const response = await responded(env, "act-1");
  assert.equal(response.ok, true);
  assert.deepEqual(response.result, { tab_id: TAB, result: {} });
  const { id: promptId, ...fields } = response.prompt;
  assert.deepEqual(fields, DOWNLOAD);
  assert.deepEqual(pending(env), [], "the response carries the download");
  assert.deepEqual(held(env), { [id]: { tab_id: TAB, client: CLIENT, prompt: promptId } });

  await answer(env, promptId, "allow");
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("resume"), [id]);
  assert.deepEqual(results(env).at(-1), promptResult(promptId, { answer: "allow" }));
  assert.deepEqual(done(env), []);
  assert.deepEqual(held(env), {});
  assert.deepEqual(downloadRecords(env), []);
});

test("UC25 with no open call download_pending goes out at the hold; Decline cancels, removes and erases a complete item, and sends download_done declined", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id, record } = await heldWithNoCall(env);
  assert.ok(record, "openFor opened the prompt with no request");
  assert.deepEqual(pending(env), [pendingEvent(TAB)]);
  assert.deepEqual(record.waiters.map(({ client }: any) => client), [CLIENT]);
  assert.deepEqual(held(env)[id], { tab_id: TAB, client: CLIENT, prompt: record.id, event: true });

  env.chrome.downloads.items.get(id).state = "complete"; // A small file lands before the pause (J1).
  await answer(env, record.id, "decline");
  await settle();

  assert.deepEqual(
    downloadOps(env),
    ["pause", "search", "cancel", "search", "removeFile", "erase"],
    "one read at the hold (AM49); the decline then cancels, reads, removes, and erases",
  );
  assert.deepEqual(env.chrome.downloads.calls("removeFile"), [id]);
  assert.deepEqual(env.chrome.downloads.calls("erase"), [id]);
  assert.equal(env.chrome.downloads.items.has(id), false);
  assert.deepEqual(results(env).at(-1), promptResult(record.id, { answer: "decline" }));
  assert.deepEqual(done(env), [doneEvent(TAB, "declined")]);
  assert.ok(env.port.posted.indexOf(pending(env)[0]) < env.port.posted.indexOf(done(env)[0]));
  assert.deepEqual(held(env), {});
});

test("UC26 a download of a user tab, or with no signal, gets no chrome.downloads call, no prompt, and no event", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  env.chrome.tabs.state.set(USER_TAB, { groupId: -1, windowId: 1, url: PAGE, status: "complete" });

  // A click of the person in a tab of no set, of the same origin as the agent tab.
  start(env, { referrer: PAGE });
  // An attached agent tab with the same origin, a call in the window, and no
  // Page.downloadWillBegin: the fallback is only for a tab with no debugger link (R16).
  await tick(env, JOIN_MS);
  assert.equal((await send(env, "act", actType())).ok, true);
  start(env, { url: "http://127.0.0.1:8765/files/report-a.txt", finalUrl: "http://127.0.0.1:8765/files/report-a.txt" });
  await tick(env, JOIN_MS);
  await settle();

  assert.deepEqual(env.chrome.downloads.log, []);
  assert.deepEqual(downloadRecords(env), []);
  assert.deepEqual(pending(env), []);
  assert.deepEqual(held(env), {});

  // A tab that left its set while its link stays: its event names a tab of the person now.
  await env.mods.groupLost.dropTab(TAB);
  await flush();
  willBegin(env, TAB);
  start(env);
  await settle();
  assert.deepEqual(env.chrome.downloads.log, []);
  assert.deepEqual(downloadRecords(env), []);
});

test("the record of a hold has each field of the download view, and the table of views draws it in states R1 and R2", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { record } = await heldWithNoCall(env);
  const queue = null; // One prompt is open, so the block has no queue line.
  const texts = (shown: any) => textsOf(renderPrompt(new FakeDocument(), shown, queue));
  assert.deepEqual(texts(record), [
    `A tab of hermes started a download from ${SITE}.`,
    FILE,
    "The download is paused. A decline removes it.",
    "Allow download",
    "Decline",
  ]);

  env.port.deliver(clientGone());
  await settle();
  assert.equal(texts(downloadRecords(env)[0])[0], `A tab of hermes (exited) started a download from ${SITE}.`);
});

// --- The default signal

test("the default signal holds an item less than 2 seconds after its event, with the view fields, and not one 3 seconds after", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);

  willBegin(env, TAB);
  await tick(env, JOIN_MS - 1);
  const id = start(env);
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);
  const [record] = downloadRecords(env);
  assert.equal(downloadRecords(env).length, 1);
  assert.equal(record.key, `download:${id}`);
  assert.deepEqual(record.rules, ["download"]);
  assert.equal(record.source, "builtin");
  assert.equal(record.site, SITE);
  assert.deepEqual(record.show, { client_name: "hermes", exited: false, host: SITE, file_name: FILE });

  const logged = env.chrome.downloads.log.length;
  willBegin(env, TAB, "http://127.0.0.1:8765/download?name=late.txt", "late.txt");
  await tick(env, 3_000);
  start(env, { url: "http://127.0.0.1:8765/download?name=late.txt", finalUrl: "http://127.0.0.1:8765/download?name=late.txt" });
  await tick(env, JOIN_MS);
  await settle();
  assert.equal(env.chrome.downloads.log.length, logged, "the item 3 s after its event is not held");
  assert.equal(downloadRecords(env).length, 1);
});

test("an event that comes after onCreated, within the window, still holds the item; one after the window does not", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const id = start(env, { referrer: "" });
  await settle();
  assert.deepEqual(env.chrome.downloads.log, [], "no call while the item waits for its event");
  await tick(env, JOIN_MS - 500);
  willBegin(env, TAB);
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);

  const other = "http://127.0.0.1:8765/download?name=other.txt";
  start(env, { url: other, finalUrl: other });
  await tick(env, JOIN_MS);
  willBegin(env, TAB, other, "other.txt");
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);
});

test("the event url joins the finalUrl of a redirect, and file_name falls back to the last path segment of finalUrl", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const redirect = "http://127.0.0.1:8765/redirect?delay=3s&to=%2Fdownload%3Fname%3Dreport-redirect.txt";
  const final = "http://127.0.0.1:8765/files/report-final.txt";
  willBegin(env, TAB, final, "");
  const id = start(env, { url: redirect, finalUrl: final, filename: "" });
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);
  assert.equal(downloadRecords(env)[0].show.file_name, "report-final.txt");

  const { fileNameOf } = env.mods.downloads;
  assert.equal(fileNameOf({ filename: "", finalUrl: final, url: redirect }), "report-final.txt");
  assert.equal(fileNameOf({ filename: "/Users/me/Downloads/a b.txt", finalUrl: final, url: redirect }), "a b.txt");
  assert.equal(fileNameOf({ filename: "", finalUrl: "", url: "http://h/x/r%20e.txt" }), "r e.txt");
  assert.equal(fileNameOf({ filename: "/x/y.txt", finalUrl: final, url: redirect }, "z.txt"), "z.txt");
  assert.equal(fileNameOf({ filename: "", finalUrl: "data:text/plain;base64,AAAA/BBBB", url: "" }), "", "a data: url has no file name");
});

// --- #283: the join of two tabs with one url

test("#283 two events of one url from two agent tabs and two items with their referrers give one item to each tab", async (t) => {
  const env = await bootDownloads(t);
  const one = `${PAGE}?j2=same-1`;
  const two = `${PAGE}?j2=same-2`;
  await own(env, CLIENT, TAB, one);
  await own(env, CLIENT, SECOND_TAB, two);
  await attach(env, TAB);
  await attach(env, SECOND_TAB);

  willBegin(env, TAB);
  willBegin(env, SECOND_TAB);
  const first = start(env, { referrer: two });
  const second = start(env, { referrer: one });
  await settle();

  assert.deepEqual(env.chrome.downloads.calls("pause").toSorted(), [first, second].toSorted());
  assert.equal(held(env)[first].tab_id, SECOND_TAB);
  assert.equal(held(env)[second].tab_id, TAB);
  assert.equal(downloadRecords(env).length, 2);
});

test("#283 an item with no referrer and two events of one url gives the fallback signal, not a join of two", async (t) => {
  const env = await bootDownloads(t);
  await own(env, CLIENT, SECOND_TAB, PAGE);
  await attach(env, TAB);
  await attach(env, SECOND_TAB);
  // Only SECOND_TAB had a call in the window.
  assert.equal((await send(env, "act", actType(SECOND_TAB))).ok, true);

  willBegin(env, TAB);
  willBegin(env, SECOND_TAB);
  const id = start(env, { referrer: "" });
  await settle();

  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);
  assert.deepEqual(Object.keys(held(env)), [String(id)]);
  assert.equal(held(env)[id].tab_id, SECOND_TAB);
  assert.equal(downloadRecords(env).length, 1);

  // The event of TAB went back, so the next item of TAB joins it.
  const next = start(env, { referrer: "" });
  await settle();
  assert.equal(held(env)[next].tab_id, TAB);
});

// --- R16: an agent tab with no debugger link

async function heldAfter(env: Env, ms: number, tabId: number, fields: object = {}) {
  await tick(env, ms);
  const before = env.chrome.downloads.calls("pause").length;
  const id = start(env, { referrer: PAGE, ...fields });
  await settle();
  await tick(env, JOIN_MS);
  await settle();
  const pauses = env.chrome.downloads.calls("pause");
  return { id, held: pauses.length > before && pauses.at(-1) === id && held(env)[id]?.tab_id === tabId };
}

test("R16 after Cancel on the debugger bar, a download of the tab origin 9 s after an act is held, and one after 11 s is not", async (t) => {
  for (const [ms, holds] of [[9_000, true], [11_000, false]] as const) {
    await t.test(`${ms} ms`, async (t) => {
      const env = await bootDownloads(t);
      await attach(env, TAB);
      assert.equal((await send(env, "act", actType())).ok, true);
      env.chrome.debugger.cancel();
      await flush();
      assert.equal(env.mods.cdp.isLinked(TAB), false);

      const result = await heldAfter(env, ms, TAB, { url: "http://127.0.0.1:8765/files/report-a.txt", finalUrl: "" });
      assert.equal(result.held, holds);
      if (holds) {
        assert.deepEqual(downloadRecords(env)[0].show, { client_name: "hermes", exited: false, host: SITE, file_name: "report-a.txt" });
        assert.deepEqual(pending(env), [pendingEvent(TAB)]);
      } else {
        assert.deepEqual(env.chrome.downloads.log, []);
      }
    });
  }
});

test("R16 after Stop and Resume, a download of the tab origin 9 s after an act is held, and one after 11 s is not", async (t) => {
  for (const [ms, holds] of [[9_000, true], [11_000, false]] as const) {
    await t.test(`${ms} ms`, async (t) => {
      const env = await bootDownloads(t);
      await attach(env, TAB);
      assert.equal((await send(env, "act", actType())).ok, true);
      await env.mods.stop.stop();
      await env.mods.stop.resume();
      await flush();
      assert.equal(env.mods.cdp.isLinked(TAB), false);

      const result = await heldAfter(env, ms, TAB);
      assert.equal(result.held, holds);
    });
  }
});

test("R16 a tab that joined through followTab: a download of its origin 9 s after the join is held, one after 11 s is not, also when the tab closed at once", async (t) => {
  for (const [ms, holds, closes] of [[9_000, true, false], [11_000, false, false], [1_000, true, true]] as const) {
    await t.test(`${ms} ms${closes ? ", closed" : ""}`, async (t) => {
      const env = await bootDownloads(t);
      await attach(env, TAB);
      env.hold();
      env.port.deliver(request("click", "act", actType()));
      await flush();
      const newTab = env.chrome.openFrom(TAB, { url: FILE_URL });
      await settle();
      assert.ok(env.mods.store && (await env.mods.store.ownerOf(newTab)) === CLIENT, "followTab took the new tab");
      await env.release();
      await responded(env, "click");
      if (closes) {
        env.chrome.closeTab(newTab);
        await flush();
      }

      // Each origin fits: the referrer is the page of TAB, which is attached, so only the new tab
      // can be the source.
      const result = await heldAfter(env, ms, newTab);
      assert.equal(result.held, holds);
      if (holds) assert.deepEqual(pending(env), [pendingEvent(newTab)]);
    });
  }
});

// --- #334: a target=_blank download whose new tab still joins its set

const BLANK_URL = "http://127.0.0.1:8765/download?name=report-blank.txt";
const BLANK_PATH = "/Users/me/Downloads/report-blank.txt";

// A click of the attached TAB on a target=_blank link to an attachment (Report E of
// m22/download.html, row CC3-new-tab): Chrome opens the new tab and starts its download before
// the follow decision of the new tab ends (its owner read, its group, and its set write), as
// the J2 record has onCreated 41 ms after the click. The click tab is attached and no session
// gets Page.downloadWillBegin (J2, `blank`), so only the new tab can be the source (spec 17.4,
// Downloads, items 2 and 12).
async function clickBlank(env: Env) {
  await attach(env, TAB);
  env.hold();
  env.port.deliver(request("click", "act", actType()));
  await flush();
  return env.chrome.openFrom(TAB, { url: BLANK_URL });
}

function startBlank(env: Env, fields: object = {}) {
  const id = start(env, { url: BLANK_URL, finalUrl: BLANK_URL, ...fields });
  env.chrome.downloads.items.get(id).filename = BLANK_PATH; // Chrome has the path at the pause (J1).
  return id;
}

async function blankClick(env: Env, fields: object = {}) {
  const newTab = await clickBlank(env);
  return { newTab, id: startBlank(env, fields) };
}

// The group step of the join of a new tab waits for the gate, so its follow decision runs.
function gateJoin(env: Env) {
  const gate = Promise.withResolvers<void>();
  const group = env.chrome.tabs.group;
  env.chrome.tabs.group = async (options: any) => {
    await gate.promise;
    return group(options);
  };
  return gate;
}

test("#334 a target=_blank download that starts while its new tab joins its set is held on the new tab and asked about, and a decline removes it", async (t) => {
  for (const closes of [false, true]) {
    await t.test(closes ? "Chrome closes the new tab right after onCreated" : "the new tab is open at the hold", async (t) => {
      const env = await bootDownloads(t);
      const { newTab, id } = await blankClick(env);
      if (closes) env.chrome.closeTab(newTab);
      await settle();

      assert.deepEqual(env.chrome.downloads.calls("pause"), [id], "the download is held");
      assert.equal(held(env)[id]?.tab_id, newTab, "on the new tab");
      const [record] = downloadRecords(env);
      assert.ok(record, "its prompt is open");
      assert.deepEqual(record.show, { client_name: "hermes", exited: false, host: SITE, file_name: "report-blank.txt" });
      assert.equal(record.site, SITE);
      assert.deepEqual(pending(env), [pendingEvent(newTab)], "no call of the new tab takes it");

      await env.release();
      const response = await responded(env, "click");
      assert.equal(response.ok, true);
      assert.equal("prompt" in response, false, "the click carries no prompt");

      env.chrome.downloads.items.get(id).state = "complete"; // A small file lands before the pause (J1).
      await answer(env, record.id, "decline");
      await settle();
      assert.deepEqual(env.chrome.downloads.calls("cancel"), [id]);
      assert.deepEqual(env.chrome.downloads.calls("removeFile"), [id]);
      assert.deepEqual(env.chrome.downloads.calls("erase"), [id]);
      assert.equal(env.chrome.downloads.items.has(id), false);
      assert.deepEqual(done(env), [doneEvent(newTab, "declined")]);
      assert.deepEqual(held(env), {});
    });
  }
});

test("#334 the download waits FOLLOW_WAIT_MS at most for the follow decision of its new tab: a join that ends later finds it not held", async (t) => {
  for (const [ms, holds] of [[FOLLOW_WAIT_MS - 100, true], [FOLLOW_WAIT_MS + 100, false]] as const) {
    await t.test(`the join ends ${ms} ms after onCreated`, async (t) => {
      const env = await bootDownloads(t);
      const gate = gateJoin(env);
      const { newTab, id } = await blankClick(env);
      await settle();
      await tick(env, ms);
      gate.resolve();
      await settle();
      await tick(env, JOIN_MS);
      await settle();

      assert.equal(await env.mods.store.ownerOf(newTab), CLIENT, "the new tab joined its set");
      assert.deepEqual(env.chrome.downloads.calls("pause"), holds ? [id] : []);
      assert.equal(held(env)[id]?.tab_id, holds ? newTab : undefined);
      await env.release();
    });
  }
});

test("#334 a download of another origin does not wait for a follow decision that runs", async (t) => {
  const OTHER_PAGE = "http://localhost:8765/m22/download.html";
  const OTHER_FILE = "http://localhost:8765/download?name=report-other.txt";
  const env = await bootDownloads(t);
  await own(env, CLIENT, SECOND_TAB, OTHER_PAGE); // No debugger link: the fallback signal.
  assert.equal((await send(env, "act", actType(SECOND_TAB))).ok, true);
  const gate = gateJoin(env);
  const newTab = await clickBlank(env);
  await flush();

  const id = start(env, { url: OTHER_FILE, finalUrl: OTHER_FILE, referrer: OTHER_PAGE });
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id], "held while the join of the new tab still runs");
  assert.equal(held(env)[id]?.tab_id, SECOND_TAB);
  assert.equal(await env.mods.store.ownerOf(newTab), null, "the join had not ended");

  gate.resolve();
  await settle();
  await env.release();
  assert.equal((await responded(env, "click")).ok, true);
});

test("#334 a new tab whose join a normal window refuses is no source: its download gets no chrome.downloads call, also after the tab closes", async (t) => {
  for (const closes of [false, true]) {
    await t.test(closes ? "the tab closes after the refusal, and its download starts then" : "the download starts during the decision, and the tab stays open", async (t) => {
      const env = await bootDownloads(t);
      env.chrome.tabs.failNext("group", GROUP_REFUSED); // The new group of the client.
      const newTab = await clickBlank(env);
      if (closes) {
        await settle();
        env.chrome.closeTab(newTab);
        await flush();
      }
      startBlank(env);
      await settle();
      await tick(env, JOIN_MS);
      await settle();

      assert.equal(await env.mods.store.ownerOf(newTab), null, "the tab is not followed");
      assert.deepEqual(env.chrome.downloads.log, []);
      assert.deepEqual(downloadRecords(env), []);
      assert.deepEqual(pending(env), []);
      await env.release();
      assert.equal((await responded(env, "click")).ok, true);
    });
  }
});

// --- #321: the file name of the prompt (spec 17.4, Downloads, item 10)

const REAL_NAME = "report-blob.txt";
const REAL_PATH = `/Users/me/Downloads/${REAL_NAME}`;
const ATTACHMENT_URL = `http://127.0.0.1:8765/download?name=${REAL_NAME}`;
const BLOB_ID = "5d1f9f9e-2c4b-4a7e-9a55-8f1d3c0b6a21";

// TAB after an act and Cancel on the debugger bar: a download of its origin gets the fallback
// signal (R16), which has no event and so no suggested name.
async function detached(env: Env) {
  await attach(env, TAB);
  assert.equal((await send(env, "act", actType())).ok, true);
  env.chrome.debugger.cancel();
  await flush();
  assert.equal(env.mods.cdp.isLinked(TAB), false);
}

const promptTexts = (record: any) => textsOf(renderPrompt(new FakeDocument(), record, null));

test("#321 a download of the fallback signal opens its prompt with the base name of the local path that Chrome has by then, not the last part of its url", async (t) => {
  for (const [form, url, urlName] of [
    ["attachment", ATTACHMENT_URL, "download"],
    ["blob", `blob:http://127.0.0.1:8765/${BLOB_ID}`, BLOB_ID],
  ] as const) {
    await t.test(form, async (t) => {
      const env = await bootDownloads(t);
      await detached(env);
      const id = start(env, { url, finalUrl: url });
      // onCreated had no path, and Chrome has it before the prompt opens (the J1 record: a
      // small file of a loopback server is complete before the pause).
      env.chrome.downloads.items.get(id).filename = REAL_PATH;
      await settle();

      assert.equal(held(env)[id]?.tab_id, TAB, "the fallback signal holds it");
      const [record] = downloadRecords(env);
      assert.equal(record.show.file_name, REAL_NAME);
      assert.deepEqual(promptTexts(record), [
        `A tab of hermes started a download from ${SITE}.`,
        REAL_NAME,
        "The download is paused. A decline removes it.",
        "Allow download",
        "Decline",
      ]);
      assert.equal(promptTexts(record).includes(urlName), false);
      assert.deepEqual(env.chrome.downloads.calls("search"), [id], "one read, as the path was there");
    });
  }
});

test("#321 a local path that comes after the prompt opened replaces the name from the url, and the answer still reaches the item", async (t) => {
  const env = await bootDownloads(t);
  await detached(env);
  const id = start(env, { url: ATTACHMENT_URL, finalUrl: ATTACHMENT_URL });
  await settle();
  const [opened] = downloadRecords(env);
  assert.equal(opened.show.file_name, "download", "the last part of the url while Chrome has no path");
  assert.deepEqual(env.chrome.downloads.calls("search"), [id], "one read before the open");

  env.chrome.downloads.name(id, REAL_PATH);
  await settle();
  const [renamed] = downloadRecords(env);
  assert.equal(renamed.id, opened.id, "the same prompt");
  assert.deepEqual(renamed.show, { ...opened.show, file_name: REAL_NAME });
  assert.equal(promptTexts(renamed)[1], REAL_NAME);
  assert.deepEqual(pending(env), [pendingEvent(TAB)]);

  await answer(env, renamed.id, "decline");
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [id]);
  assert.deepEqual(done(env), [doneEvent(TAB, "declined")]);
  assert.deepEqual(held(env), {});
});

test("#321 an onChanged that comes after the read and before the record names the prompt once the record is there, with no second read", async (t) => {
  const env = await bootDownloads(t);
  await detached(env);
  // Chrome gives the path right after the read, so its onChanged finds no record to rename.
  const { downloads } = env.chrome;
  const search = downloads.search;
  downloads.search = async (query: { id: number }) => {
    const found = await search(query);
    downloads.name(query.id, REAL_PATH);
    return found;
  };
  const id = start(env, { url: ATTACHMENT_URL, finalUrl: ATTACHMENT_URL });
  await settle();
  assert.deepEqual(downloads.calls("search"), [id]);
  assert.equal(downloadRecords(env)[0].show.file_name, REAL_NAME);
});

test("#321 the default signal keeps the name of its event with no read for the name; onChanged renames only an open prompt whose name differs, and calls no chrome.downloads method", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id, record } = await heldWithNoCall(env);
  assert.equal(record.show.file_name, FILE);
  assert.deepEqual(downloadOps(env), ["pause", "search"], "one search at the hold for the state (AM49), and none added for the name: the event named the file");
  assert.deepEqual(env.chrome.downloads.calls("search"), [id]);

  const { session } = env.chrome.storage;
  const changed: string[] = [];
  session.onChanged.addListener((changes: Record<string, unknown>) => changed.push(...Object.keys(changes)));
  const { downloads } = env.chrome;
  const ops = downloadOps(env);
  downloads.onChanged.fire({ id, filename: { previous: "", current: "" } });
  downloads.onChanged.fire({ id, paused: { previous: false, current: true } });
  downloads.name(id, `/Users/me/Downloads/${FILE}`);
  downloads.onChanged.fire({ id: id + 50, filename: { previous: "", current: REAL_PATH } }); // A download of the person.
  await settle();
  // The path of the same name goes into the download_log entry (#407).
  assert.deepEqual(changed, ["download_log"], "no write of prompts for an empty path, another field, the same name, or an item with no prompt");
  assert.deepEqual(logOf(env), [{ id, name: FILE, path: `/Users/me/Downloads/${FILE}`, url: FILE_URL, state: "held", tab_id: TAB, at: Date.now() }]);
  assert.equal(JSON.stringify(session.data.download_log).includes(`"id":${id + 50}`), false, "the download of the person has no entry");
  assert.deepEqual(downloadOps(env), ops, "onChanged calls no chrome.downloads method");

  // Chrome gave the file another name in the folder (from general knowledge): the prompt
  // shows the name of the file that lands.
  downloads.name(id, `/Users/me/Downloads/report-attachment (1).txt`);
  await settle();
  assert.equal(downloadRecords(env)[0].show.file_name, "report-attachment (1).txt");
  assert.deepEqual(downloadOps(env), ops);
});

test("#321 an onChanged that comes before the record of the default signal is there still renames its prompt, with no read for the name", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  willBegin(env, TAB);
  const id = start(env);
  // Chrome gave the file another name in the folder while the hold opened its prompt.
  env.chrome.downloads.name(id, `/Users/me/Downloads/report-attachment (1).txt`);
  assert.equal(downloadRecords(env).length, 0, "the onChanged came before the record");
  await settle();
  assert.equal(downloadRecords(env)[0].show.file_name, "report-attachment (1).txt");
  assert.deepEqual(downloadOps(env), ["pause", "search"], "one search at the hold for the state (AM49), and none added for the name: the event named the file");
  assert.deepEqual(env.chrome.downloads.calls("search"), [id]);
});

test("#373 a new name keeps the press delay of the block that shows: after a rename 300 ms after the open, a press at 600 ms answers the prompt", async (t) => {
  const env = await bootDownloads(t);
  await detached(env);
  const id = start(env, { url: ATTACHMENT_URL, finalUrl: ATTACHMENT_URL });
  await settle();
  assert.equal(downloadRecords(env)[0].surface, "window");
  const { doc } = await openPromptPage(env);
  assert.ok(textsOf(doc.body).includes("download"));

  await tick(env, 300);
  env.chrome.downloads.name(id, REAL_PATH);
  await settle();
  assert.ok(textsOf(doc.body).includes(REAL_NAME));
  find(doc.body, "button", "Decline")?.click();
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [], "300 ms after the open is inside the delay");

  await tick(env, 300);
  find(doc.body, "button", "Decline")?.click();
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [id], "600 ms after the open, 300 ms after the rename");
});

// --- R1: navigate and tab_open whose load becomes a download

const OLD_URL = "http://127.0.0.1:8765/old.html";
const OLD_TITLE = "LBA old";
const NAVIGATE = "Page.navigate";

async function bootNavigate(t: TestContext) {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  const tabId = await openBlank(env, "open");
  env.chrome.finishLoad(tabId, { url: OLD_URL, title: OLD_TITLE });
  await flush();
  await env.mods.cdp.attach(CLIENT, tabId);
  await flush();
  env.chrome.debugger.log.length = 0;
  return { env, tabId };
}

// The reply of Page.navigate, then the event and onCreated after it (the J2 record), `afterMs`
// later. `afterMs` null starts no download.
function replyThenDownload(env: Env, tabId: number, errorText: string, afterMs: number | null = 0) {
  env.chrome.debugger.results.set(NAVIGATE, () => {
    if (afterMs === 0) {
      setImmediate(() => {
        willBegin(env, tabId);
        start(env, { referrer: "" });
      });
    }
    return { errorText };
  });
}

test("R1 navigate: net::ERR_ABORTED with a download held in the call gives ok, status complete, the old page, and the prompt, with no settle wait", async (t) => {
  const { env, tabId } = await bootNavigate(t);
  env.chrome.tabs.state.set(tabId, { ...env.chrome.tabs.state.get(tabId), status: "loading" }); // A settle wait would wait.
  replyThenDownload(env, tabId, "net::ERR_ABORTED");

  env.port.deliver(request("nav", "navigate", { tab_id: tabId, url: FILE_URL }));
  await settle();

  const response = responseTo(env.port, "nav");
  assert.equal(response.ok, true);
  assert.deepEqual(response.result, {
    tab_id: tabId,
    page: { untrusted: true, url: OLD_URL, title: OLD_TITLE },
    result: { status: "complete", method: "direct" },
  });
  assert.equal(response.prompt.kind, "download");
  assert.deepEqual(response.cdp, [NAVIGATE], "no tree read: the page did not change");
  assert.deepEqual(pending(env), []);
});

test("R1 navigate: net::ERR_ABORTED with no download gives navigate_failed after the wait; a download inside the wait gives the success form", async (t) => {
  for (const [after, ok] of [[DOWNLOAD_WAIT_MS - 100, true], [DOWNLOAD_WAIT_MS + 100, false]] as const) {
    await t.test(`onCreated ${after} ms after the reply`, async (t) => {
      const { env, tabId } = await bootNavigate(t);
      replyThenDownload(env, tabId, "net::ERR_ABORTED", null);
      env.port.deliver(request("nav", "navigate", { tab_id: tabId, url: FILE_URL }));
      await flush();
      await tick(env, after);
      willBegin(env, tabId);
      start(env, { referrer: "" });
      await settle();
      await tick(env, DOWNLOAD_WAIT_MS);

      const response = responseTo(env.port, "nav");
      assert.equal(response.ok, ok);
      if (ok) {
        assert.equal(response.prompt.kind, "download");
        assert.deepEqual(pending(env), []);
      } else {
        assert.equal(response.error.code, "navigate_failed");
        assert.deepEqual(pending(env), [pendingEvent(tabId)], "the late download goes out as an event");
      }
    });
  }
});

test("R1 navigate: net::ERR_NAME_NOT_RESOLVED with a held download gives navigate_failed, and the download goes out as download_pending after it", async (t) => {
  const { env, tabId } = await bootNavigate(t);
  replyThenDownload(env, tabId, "net::ERR_NAME_NOT_RESOLVED");

  env.port.deliver(request("nav", "navigate", { tab_id: tabId, url: FILE_URL }));
  await settle();

  const response = responseTo(env.port, "nav");
  assert.equal(response.error.code, "navigate_failed");
  assert.equal("prompt" in response, false);
  assert.deepEqual(pending(env), [pendingEvent(tabId)]);
  assert.ok(env.port.posted.indexOf(response) < env.port.posted.indexOf(pending(env)[0]));
  const [record] = downloadRecords(env);
  assert.equal(held(env)[Object.keys(held(env))[0]].event, true);

  await answer(env, record.id, "allow");
  await settle();
  assert.deepEqual(done(env), [doneEvent(tabId, "allowed")]);
});

test("R1 tab_open with a url whose load becomes a download: ok with the tab_id and the prompt, after the block rules and with the quiet wait", async (t) => {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  env.port.deliver(request("open", "tab_open", { url: FILE_URL }));
  await flush();
  const tabId = [...env.chrome.tabs.state.keys()].at(-1) as number;
  assert.equal(env.chrome.declarativeNetRequest.updates.length > 0, true, "the block rules hold the new tab first");
  assert.equal(answered(env, "open"), false);

  // Chrome makes the download, and the tab stays on about:blank.
  willBegin(env, tabId);
  start(env, { referrer: "" });
  env.chrome.tabs.state.set(tabId, { ...env.chrome.tabs.state.get(tabId), url: "about:blank", pendingUrl: undefined, status: "complete" });
  await settle();
  assert.equal(answered(env, "open"), false, "the quiet wait runs");
  await finishQuiet(env, tabId);

  const response = responseTo(env.port, "open");
  assert.equal(response.ok, true);
  assert.equal(response.result.tab_id, tabId);
  assert.deepEqual(response.result.page, { untrusted: true, url: "about:blank", title: "" });
  assert.deepEqual({ ...response.prompt, id: undefined }, { ...DOWNLOAD, id: undefined });
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, ...LOAD_READS]);
  assert.deepEqual(pending(env), []);
});

test("#333 a download after the quiet limit of the wait after the load of tab_open is no claim: the response has no prompt, and download_pending goes out after it", async (t) => {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  env.port.deliver(request("open", "tab_open", { url: PAGE }));
  await flush();
  const tabId = [...env.chrome.tabs.state.keys()].at(-1) as number;
  // The reads of the quiet wait get no reply, as while a navigation of the page waits for its
  // server (spec 17.4, Downloads, item 11).
  const gate = Promise.withResolvers<void>();
  env.chrome.debugger.results.set(TREE, () => gate.promise.then(() => ({ nodes: [] })));
  env.chrome.finishLoad(tabId, { title: "LBA m22 download" });
  await flush();
  await tick(env, 3_000); // Past the quiet limit of 1,500 ms.
  assert.equal(answered(env, "open"), false);

  willBegin(env, tabId);
  const id = start(env);
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);
  const [record] = downloadRecords(env);
  assert.ok(record, "the download is held and asked about");
  assert.deepEqual(pending(env), [], "no event before the response");

  gate.resolve();
  await settle();
  const response = responseTo(env.port, "open");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.tab_id, tabId);
  assert.equal("prompt" in response, false);
  assert.deepEqual(pending(env), [pendingEvent(tabId)]);
  assert.ok(env.port.posted.indexOf(response) < env.port.posted.indexOf(pending(env)[0]));

  await answer(env, record.id, "decline");
  await settle();
  assert.deepEqual(done(env), [doneEvent(tabId, "declined")]);
});

// --- Stop, client_gone, a closed tab, a gone item, a replaced tab, a worker start, a port loss

test("Stop cancels each held download, removes a complete one, closes each download prompt, and leaves held_downloads empty", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const later = await heldWithNoCall(env); // Case 6: download_pending went out.

  env.hold();
  env.port.deliver(request("act-1", "act", actType()));
  await flush();
  const second = "http://127.0.0.1:8765/download?name=second.txt";
  willBegin(env, TAB, second, "second.txt");
  const inCall = start(env, { url: second, finalUrl: second });
  await settle();
  await env.release();
  const carried = (await responded(env, "act-1")).prompt; // Case 5.
  env.chrome.downloads.items.get(inCall).state = "complete";

  await env.mods.stop.stop();
  await settle();

  assert.deepEqual(env.chrome.downloads.calls("cancel").toSorted(), [later.id, inCall].toSorted());
  assert.deepEqual(env.chrome.downloads.calls("removeFile"), [inCall]);
  assert.deepEqual(env.chrome.downloads.calls("erase"), [inCall]);
  assert.deepEqual(downloadRecords(env), []);
  assert.deepEqual(held(env), {});
  assert.deepEqual(done(env), [doneEvent(TAB, "declined")], "only the download that went out as an event");
  const stopped = results(env).filter(({ answer }: any) => answer === "stopped").map(({ prompt }: any) => prompt);
  assert.deepEqual(stopped.toSorted(), [later.record.id, carried.id].toSorted());
  assert.equal(results(env).find(({ prompt }: any) => prompt === carried.id).error.code, "stopped");
});

test("an answer before the response of its call decides: the response carries no prompt, and download_pending then download_done go out", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  env.hold();
  env.port.deliver(request("act-1", "act", actType()));
  await flush();
  willBegin(env, TAB);
  const id = start(env);
  await settle();
  const [record] = downloadRecords(env);
  await answer(env, record.id, "decline");
  await settle();
  assert.deepEqual(pending(env), [], "the response decides first");
  await env.release();

  const response = await responded(env, "act-1");
  await settle();
  assert.equal(response.ok, true);
  assert.equal("prompt" in response, false, "its prompt has an answer already");
  assert.deepEqual(pending(env), [pendingEvent(TAB)]);
  assert.deepEqual(done(env), [doneEvent(TAB, "declined")]);
  const order = [response, pending(env)[0], done(env)[0]].map((frame) => env.port.posted.indexOf(frame));
  assert.deepEqual(order, order.toSorted((a, b) => a - b));
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [id]);
});

test("#333 a second download of an open call goes out as download_pending after the response, which carries the prompt of the first", async (t) => {
  const SECOND_URL = "http://127.0.0.1:8765/download?name=report-second.txt";
  const env = await bootDownloads(t);
  await attach(env, TAB);
  env.hold();
  env.port.deliver(request("act-1", "act", actType()));
  await flush();
  willBegin(env, TAB);
  start(env);
  willBegin(env, TAB, SECOND_URL, "report-second.txt");
  start(env, { url: SECOND_URL, finalUrl: SECOND_URL });
  await settle();
  assert.equal(downloadRecords(env).length, 2, "both downloads are held and asked about");
  assert.deepEqual(pending(env), [], "no event before the response");
  await env.release();

  const response = await responded(env, "act-1");
  await settle();
  assert.equal(response.prompt.kind, "download");
  assert.deepEqual(pending(env), [pendingEvent(TAB)]);
  assert.ok(env.port.posted.indexOf(response) < env.port.posted.indexOf(pending(env)[0]));
});

test("Stop also ends a held download whose prompt is gone, so held_downloads is empty", async (t) => {
  const env = await bootDownloads(t);
  const id = start(env, { referrer: "http://elsewhere.example/" }); // No signal: only the seeded entry names it.
  await settle();
  env.chrome.storage.session.data.held_downloads = { [id]: { tab_id: TAB, client: CLIENT, prompt: "gone", event: true } };

  await env.mods.stop.stop();
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [id]);
  assert.deepEqual(held(env), {});
  assert.deepEqual(done(env), [doneEvent(TAB, "declined")]);
});

test("a download that starts while the agent is stopped is cancelled, with download_pending and download_done declined, and no prompt", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  assert.equal((await send(env, "act", actType())).ok, true);
  await env.mods.stop.stop();
  await flush();

  const result = await heldAfter(env, 1_000, TAB);
  assert.equal(result.held, false, "the entry went");
  assert.deepEqual(env.chrome.downloads.calls("pause"), [result.id]);
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [result.id]);
  assert.deepEqual(downloadRecords(env), []);
  assert.deepEqual(held(env), {});
  assert.deepEqual(pending(env), [pendingEvent(TAB)]);
  assert.deepEqual(done(env), [doneEvent(TAB, "declined")]);
});

test("after client_gone the record stays with exited, the item stays paused, no event goes out, and a later Decline cancels it", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id, record } = await heldWithNoCall(env);
  const posted = env.port.posted.length;

  env.port.deliver(clientGone());
  await settle();
  const [after] = downloadRecords(env);
  assert.equal(after.id, record.id);
  assert.deepEqual(after.waiters, []);
  assert.deepEqual(after.show, { ...record.show, exited: true });
  assert.equal(env.chrome.downloads.items.get(id).paused, true);
  assert.deepEqual(env.port.posted.slice(posted), [], "no event at client_gone");

  await answer(env, record.id, "decline");
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [id]);
  assert.deepEqual(done(env), [], "a gone client gets no download_done");
  assert.deepEqual(held(env), {});
});

test("after a close of the source tab, and after the tab left its set (R17), the record and the entry stay and a later Decline cancels the item", async (t) => {
  for (const how of ["closed", "left"] as const) {
    await t.test(how, async (t) => {
      const env = await bootDownloads(t);
      await attach(env, TAB);
      const { id, record } = await heldWithNoCall(env);
      if (how === "closed") {
        env.chrome.closeTab(TAB);
        env.chrome.debugger.closeTarget(TAB);
      } else {
        await env.mods.groupLost.dropTab(TAB);
      }
      await settle();
      assert.deepEqual(downloadRecords(env).map(({ id }: any) => id), [record.id]);
      assert.equal(held(env)[id].tab_id, TAB);
      assert.equal(env.chrome.downloads.items.get(id).paused, true);

      await answer(env, record.id, "decline");
      await settle();
      assert.deepEqual(env.chrome.downloads.calls("cancel"), [id]);
      assert.deepEqual(held(env), {});
      assert.deepEqual(done(env), [doneEvent(TAB, "declined")]);
    });
  }
});

test("an item that is gone at the answer gives no error, and the answer still goes out", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id, record } = await heldWithNoCall(env);
  env.chrome.downloads.items.delete(id); // The person erased it on the downloads page.
  const errors = (console.error as any).mock.callCount();

  await answer(env, record.id, "decline");
  await settle();
  assert.equal((console.error as any).mock.callCount(), errors);
  assert.deepEqual(results(env).at(-1), promptResult(record.id, { answer: "decline" }));
  assert.deepEqual(done(env), [doneEvent(TAB, "declined")]);
  assert.deepEqual(held(env), {});
});

test("a replaced source tab moves its held_downloads entry, and the answer names the new tab id", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id, record } = await heldWithNoCall(env);
  const added = env.chrome.discardTab(TAB);
  await settle();
  assert.equal(held(env)[id].tab_id, added);

  await answer(env, record.id, "allow");
  await settle();
  assert.deepEqual(done(env), [doneEvent(added, "allowed")]);
});

test("after a worker start and after a port loss the download prompt is still open, and its answer reaches its item (A22, A31)", async (t) => {
  for (const how of ["worker start", "port loss"] as const) {
    await t.test(how, async (t) => {
      const env = await bootDownloads(t);
      await attach(env, TAB);
      const { id, record } = await heldWithNoCall(env);
      if (how === "worker start") await restart(env);
      else env.port.close("Native host has exited.");
      await settle();
      assert.deepEqual(downloadRecords(env).map(({ id }: any) => id), [record.id]);
      assert.equal(held(env)[id].prompt, record.id);

      await answer(env, record.id, "decline");
      await settle();
      assert.deepEqual(env.chrome.downloads.calls("cancel"), [id]);
      assert.deepEqual(held(env), {});
      assert.deepEqual(downloadRecords(env), []);
    });
  }
});

test("a page that starts more than HELD_MAX downloads gets each one past the bound cancelled with no prompt and no event, and logged declined before its cancel and its erase (#407)", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const ids: number[] = [];
  for (let n = 0; n <= HELD_MAX; n++) {
    const url = `http://127.0.0.1:8765/download?name=many-${n}.txt`;
    willBegin(env, TAB, url, `many-${n}.txt`);
    const id = start(env, { url, finalUrl: url });
    if (n === HELD_MAX) markDeclined(env, id); // In the turn of onCreated, before any write of the hold.
    ids.push(id);
    await settle();
  }
  assert.equal(Object.keys(held(env)).length, HELD_MAX);
  assert.equal(downloadRecords(env).length, HELD_MAX);
  assert.equal(pending(env).length, HELD_MAX);
  assert.deepEqual(env.chrome.downloads.calls("cancel"), [ids.at(-1)]);
  assert.deepEqual(env.chrome.downloads.calls("erase"), [ids.at(-1)]);
  const [newest, ...older] = logOf(env) ?? [];
  assert.deepEqual({ id: newest.id, name: newest.name, state: newest.state }, { id: ids.at(-1), name: `many-${HELD_MAX}.txt`, state: "declined" });
  assert.deepEqual(older.map(({ state }) => state), Array(HELD_MAX).fill("held"));
  assert.deepEqual(downloadOps(env).slice(-5), ["pause", "log declined", "cancel", "search", "erase"]);
});

// --- #407: download_log and downloads_list (spec 17.5, downloads_list; D29, D30, AM6, AM49, AM62)

test("#407 chain: a hold of an agent tab of client a writes a held entry in download_log[a] with the name of the prompt and the url, downloads_list of a returns it with no tab, and client b gets an empty list", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  willBegin(env, TAB);
  const id = start(env); // The default signal ties the item to TAB of CLIENT.
  await settle();

  assert.deepEqual(env.chrome.storage.session.data.download_log, {
    [CLIENT]: [{ id, name: FILE, url: FILE_URL, state: "held", tab_id: TAB, at: Date.now() }],
  });
  const [record] = downloadRecords(env);
  assert.equal(logOf(env)?.[0].name, record.show.file_name, "the name of the prompt");
  assert.deepEqual(await listOf(env), [{ id, name: FILE, url: FILE_URL, state: "held" }]);
  assert.deepEqual(await listOf(env, {}, OTHER_CLIENT), [], "client b sees no download of client a");
});

test("#407 Allow reads the state once after the resume, and onChanged with complete and a local path give complete and the path in the list", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id, record } = await heldWithNoCall(env);
  const before = downloadOps(env).length;
  await answer(env, record.id, "allow");
  await settle();
  assert.deepEqual(downloadOps(env).slice(before), ["resume", "search"]);
  assert.equal(logOf(env)?.[0].state, "in_progress");

  const path = `/Users/me/Downloads/${FILE}`;
  env.chrome.downloads.items.get(id).state = "complete";
  env.chrome.downloads.onChanged.fire({ id, state: { previous: "in_progress", current: "complete" } });
  env.chrome.downloads.name(id, path);
  await settle();
  assert.deepEqual(logOf(env), [{ id, name: FILE, path, url: FILE_URL, state: "complete", tab_id: TAB, at: Date.now() }]);
  assert.deepEqual(await listOf(env), [{ id, name: FILE, path, url: FILE_URL, state: "complete" }]);
});

test("#407 complete holds: a file complete before the hold reads complete from the search at the hold (AM49), and a later in_progress of the search after an allow does not undo a complete that onChanged wrote", async (t) => {
  await t.test("complete before the hold", async (t) => {
    const env = await bootDownloads(t);
    await attach(env, TAB);
    willBegin(env, TAB);
    const id = start(env);
    env.chrome.downloads.items.get(id).state = "complete"; // A small file lands before the pause (J1).
    env.chrome.downloads.onChanged.fire({ id, state: { previous: "in_progress", current: "complete" } });
    assert.equal(logOf(env), undefined, "the onChanged came before the entry");
    await settle();
    assert.equal(logOf(env)?.[0].state, "complete", "the search at the hold");

    const [record] = downloadRecords(env);
    await answer(env, record.id, "allow");
    await settle();
    assert.equal(logOf(env)?.[0].state, "complete");
  });

  for (const state of ["complete", "interrupted"] as const) {
    await t.test(`a search after an allow older than an onChanged with ${state}`, async (t) => {
      const env = await bootDownloads(t);
      await attach(env, TAB);
      const { id, record } = await heldWithNoCall(env);
      // The fake item stays in_progress, so the search after the allow reads a state older than
      // the onChanged.
      env.chrome.downloads.onChanged.fire({ id, state: { previous: "in_progress", current: state } });
      await settle();
      assert.equal(logOf(env)?.[0].state, state);

      await answer(env, record.id, "allow");
      await settle();
      assert.deepEqual(env.chrome.downloads.calls("search"), [id, id]);
      const rule = state === "complete" ? "complete changes only to declined" : "the state of a search changes only a held entry";
      assert.equal(logOf(env)?.[0].state, state, rule);
    });
  }
});

test("#407 Decline writes declined before the cancel, the search, the removeFile, and the erase", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id, record } = await heldWithNoCall(env);
  env.chrome.downloads.items.get(id).state = "complete"; // A small file lands before the pause (J1).
  markDeclined(env, id);
  await answer(env, record.id, "decline");
  await settle();
  assert.deepEqual(downloadOps(env), ["pause", "search", "log declined", "cancel", "search", "removeFile", "erase"]);
  assert.equal(logOf(env)?.[0].state, "declined");
});

test("#407 Stop gives a held download declined and keeps the list, and a later onChanged interrupted keeps declined", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const { id } = await heldWithNoCall(env);
  await env.mods.stop.stop();
  await settle();
  assert.deepEqual(statesOf(env), [{ id, state: "declined" }]);

  env.chrome.downloads.onChanged.fire({ id, state: { previous: "in_progress", current: "interrupted" } });
  await settle();
  assert.deepEqual(statesOf(env), [{ id, state: "declined" }], "declined never changes");
});

test("#407 UC27 a download of the person gets no entry and no chrome.downloads call, also with onChanged state and filename", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  env.chrome.tabs.state.set(USER_TAB, { groupId: -1, windowId: 1, url: PAGE, status: "complete" });
  const id = start(env, { referrer: PAGE }); // A click of the person in a tab of no set.
  await tick(env, JOIN_MS);
  await settle();

  env.chrome.downloads.name(id, `/Users/me/Downloads/${FILE}`);
  env.chrome.downloads.items.get(id).state = "complete";
  env.chrome.downloads.onChanged.fire({ id, state: { previous: "in_progress", current: "complete" } });
  await settle();
  assert.deepEqual(env.chrome.downloads.log, []);
  assert.equal(env.chrome.storage.session.data.download_log, undefined);
  assert.deepEqual(await listOf(env), []);
  assert.deepEqual(await listOf(env, {}, OTHER_CLIENT), []);
});

test("#407 51 holds of one client keep the newest 50, newest first, and max 1, 2, 50 and the default 10 cut from the newest, each entry with only id, name, path?, url, and state", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const ids: number[] = [];
  for (let n = 0; n <= LOG_MAX; n++) {
    const url = `http://127.0.0.1:8765/download?name=many-${n}.txt`;
    willBegin(env, TAB, url, `many-${n}.txt`);
    const id = start(env, { url, finalUrl: url });
    ids.push(id);
    await settle();
    // A decline frees its place in held_downloads (HELD_MAX).
    const record = downloadRecords(env).find(({ key }: any) => key === `download:${id}`);
    await answer(env, record.id, "decline");
    await settle();
  }
  const newest = ids.slice(1).reverse();
  const idsOf = (list: any[]) => list.map(({ id }) => id);
  assert.deepEqual(idsOf(logOf(env) ?? []), newest, "the oldest of 51 went");
  assert.deepEqual(idsOf(await listOf(env)), newest.slice(0, 10), "the default 10");
  assert.deepEqual(idsOf(await listOf(env, { max: 1 })), newest.slice(0, 1));
  assert.deepEqual(idsOf(await listOf(env, { max: 2 })), newest.slice(0, 2));
  const all = await listOf(env, { max: 50 });
  assert.deepEqual(idsOf(all), newest);
  const url = `http://127.0.0.1:8765/download?name=many-${LOG_MAX}.txt`;
  assert.deepEqual(all[0], { id: ids.at(-1), name: `many-${LOG_MAX}.txt`, url, state: "declined" });
  for (const entry of all) {
    assert.deepEqual(Object.keys(entry).filter((key) => !["id", "name", "path", "url", "state"].includes(key)), []);
  }
});

test("#407 client_gone removes the list of that client id and keeps the list of another client", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const other = { id: 99, name: "other.txt", url: "http://127.0.0.1:8765/files/other.txt", state: "complete", tab_id: OTHER_TAB, at: 1 };
  env.chrome.storage.session.data.download_log = { [OTHER_CLIENT]: [other] };
  await heldWithNoCall(env);
  assert.equal(logOf(env)?.length, 1);

  env.port.deliver(clientGone());
  await settle();
  assert.deepEqual(Object.keys(env.chrome.storage.session.data.download_log), [OTHER_CLIENT]);
  const { tab_id: _tab, at: _at, ...page } = other;
  assert.deepEqual(await listOf(env, {}, OTHER_CLIENT), [page]);
});

test("#407 a hold whose entry lands after the client_gone of its client writes no list", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  willBegin(env, TAB);
  const { session } = env.chrome.storage;
  const gate = Promise.withResolvers<void>();
  session.gate = gate.promise;
  // The owner read of the hold goes on the store chain in the turn of onCreated, before the
  // markGone of the client_gone, so the hold passes its owner check, and its entry lands after
  // the client id went on the gone list and after dropClientLog.
  const id = start(env);
  await flush();
  env.port.deliver(clientGone());
  await flush();
  session.gate = null;
  gate.resolve();
  await settle();
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id], "the hold ran");
  assert.deepEqual(session.data.gone, [CLIENT]);
  assert.equal(logOf(env), undefined);
});

test("#407 a worker start and a port loss with a new hello of the same id keep the list, and a download held across them gets its answered state", async (t) => {
  await t.test("worker start", async (t) => {
    const env = await bootDownloads(t);
    await attach(env, TAB);
    const { id, record } = await heldWithNoCall(env);
    await restart(env);
    await settle();
    assert.deepEqual(statesOf(env), [{ id, state: "held" }]);

    await answer(env, record.id, "decline");
    await settle();
    assert.deepEqual(statesOf(env), [{ id, state: "declined" }]);
  });

  await t.test("port loss", async (t) => {
    const env = await bootDownloads(t);
    await attach(env, TAB);
    const { id, record } = await heldWithNoCall(env);
    env.port.close("Native host has exited.");
    await flush();
    await tick(env, env.mods.native.RETRY_DELAY_MS);
    await sayHello(env, "hermes");
    assert.deepEqual(statesOf(env), [{ id, state: "held" }]);

    env.chrome.downloads.items.get(id).state = "complete";
    await answer(env, record.id, "allow");
    await settle();
    assert.deepEqual(await listOf(env), [{ id, name: FILE, url: FILE_URL, state: "complete" }]);
  });
});

test("#407 downloads_list sends no CDP command and opens no prompt, an empty list still has downloads, and while the agent is stopped it gives stopped (AM9)", async (t) => {
  const env = await bootDownloads(t);
  const commands = env.chrome.debugger.logged("sendCommand").length;
  assert.deepEqual(await listOf(env), []);
  assert.equal(env.chrome.debugger.logged("sendCommand").length, commands);
  assert.deepEqual(records(env), []);

  await env.mods.stop.stop();
  await flush();
  const stopped = await send(env, "downloads_list", {});
  assert.equal(stopped.ok, false);
  assert.equal(stopped.error.code, "stopped");
});

test("#407 download_log keeps a data: url as its scheme and media type, and a path cut at 2,000 code points with the whole base name as the name", async (t) => {
  const env = await bootDownloads(t);
  await attach(env, TAB);
  const DATA = `data:text/plain;base64,${"QUJD".repeat(1000)}`;
  willBegin(env, TAB, DATA, "x.txt");
  const id = start(env, { url: DATA, finalUrl: DATA });
  await settle();
  assert.deepEqual(logOf(env)?.map(({ name, url }) => ({ name, url })), [{ name: "x.txt", url: "data:text/plain" }]);

  const base = `${"d".repeat(2100)}.txt`;
  const path = `/Users/me/Downloads/${base}`;
  env.chrome.downloads.name(id, path);
  await settle();
  const [entry] = logOf(env) ?? [];
  assert.equal([...entry.path].length, 2000);
  assert.ok(path.startsWith(entry.path), "a prefix of the whole path");
  assert.equal(entry.name, base, "the base name of the whole path");
  assert.deepEqual(await listOf(env), [{ id, name: base, path: entry.path, url: "data:text/plain", state: "held" }]);
});

// --- #462: an old item of the download history (spec 17.4, Downloads, item 1)

// WORKER_START of the worker of the env, on the fake clock. The import at the top of this file
// is another module, which loaded under the real clock.
function workerStart(env: Env): number {
  return env.mods.downloads.WORKER_START;
}

// A startTime as Chrome gives it, an ISO 8601 time (the tap lines of part D5 of
// test/acceptance/M4.md).
function iso(ms: number): string {
  return new Date(ms).toISOString();
}

// An item of the person: no chrome.downloads call, no prompt record, no held_downloads entry, no
// download_log entry, and no event.
function untouched(env: Env, what: string) {
  assert.deepEqual(env.chrome.downloads.log, [], `${what}: no chrome.downloads call`);
  assert.deepEqual(downloadRecords(env), [], `${what}: no prompt`);
  assert.deepEqual(held(env), {}, `${what}: no held_downloads entry`);
  assert.equal(env.chrome.storage.session.data.download_log, undefined, `${what}: no download_log entry`);
  assert.deepEqual(pending(env), [], `${what}: no download_pending`);
}

// The one hold, of the item `id` on `tabId` with no open call of that tab: the pause, the entry,
// the prompt, the download_log entry, and download_pending.
function heldOn(env: Env, id: number, tabId: number) {
  assert.deepEqual(env.chrome.downloads.calls("pause"), [id]);
  assert.equal(held(env)[id]?.tab_id, tabId);
  assert.deepEqual(downloadRecords(env).map(({ key }: any) => key), [`download:${id}`]);
  assert.deepEqual(statesOf(env), [{ id, state: "held" }]);
  assert.deepEqual(pending(env), [pendingEvent(tabId)]);
}

test("#462 on the origin of an agent tab with no link and a recent call, only an in_progress item that did not start before the worker start is held and asks", async (t) => {
  const cases: [string, (start: number) => object, boolean][] = [
    ["complete, no startTime", () => ({ state: "complete" }), false],
    ["interrupted, no startTime", () => ({ state: "interrupted" }), false],
    ["in_progress, 1 ms before the worker start", (ws) => ({ startTime: iso(ws - 1) }), false],
    ["in_progress, at the worker start", (ws) => ({ startTime: iso(ws) }), true],
    ["in_progress, 1 ms after the worker start", (ws) => ({ startTime: iso(ws + 1) }), true],
    ["in_progress, no startTime", () => ({}), true],
    ["in_progress, a startTime that does not parse", () => ({ startTime: "not a time" }), true],
  ];
  for (const [name, fields, holds] of cases) {
    await t.test(name, async (t) => {
      const env = await bootDownloads(t);
      await detached(env);
      const id = start(env, fields(workerStart(env)));
      await settle();
      await tick(env, JOIN_MS); // The window of an item that waits for its event.
      await settle();
      if (holds) {
        heldOn(env, id, TAB);
        return;
      }
      untouched(env, name);
      // A new item of the same tab is still held: the old one changed no signal.
      const fresh = start(env);
      await settle();
      heldOn(env, fresh, TAB);
    });
  }
});

test("#462 an old item joins no Page.downloadWillBegin of its url, in either order, and the event joins the next new item", async (t) => {
  for (const order of ["event first", "old item first"] as const) {
    await t.test(order, async (t) => {
      const env = await bootDownloads(t);
      await attach(env, TAB);
      const old = { state: "complete", startTime: iso(workerStart(env) - 60_000) };
      if (order === "event first") {
        willBegin(env, TAB);
        start(env, old);
      } else {
        start(env, old);
        await settle();
        willBegin(env, TAB);
      }
      await settle();
      untouched(env, `the old item, ${order}`);

      const id = start(env);
      await settle();
      heldOn(env, id, TAB);
      assert.deepEqual(downloadOps(env), ["pause", "search"]);
      assert.equal(downloadRecords(env)[0].show.file_name, FILE, "the name of the event");
    });
  }
});

// The four old items of the record of step 1 of #462 (part D5 of test/acceptance/M4.md), on the
// origin of this file: the url, and the time from the startTime to the worker start.
const HISTORY = [
  ["http://127.0.0.1:8765/m22/files/report-a.txt", 146_295],
  [FILE_URL, 104_040],
  ["blob:http://127.0.0.1:8765/24959aed-52b5-4400-9378-d9e047e48d9e", 61_686],
  ["http://127.0.0.1:8765/redirect?delay=3s&to=%2Fdownload%3Fname%3Dreport-redirect.txt", 14_839],
] as const;

test("#462 CC3-new-tab: the four old items of the record that come after the click on a target=_blank link get no hold, and only the download of the new tab asks", async (t) => {
  const env = await bootDownloads(t);
  const ws = workerStart(env);
  await tick(env, 10_000); // The click of the record came 9.8 s after the worker start.
  const { newTab, id } = await blankClick(env, { startTime: iso(Date.now()) });
  const old = HISTORY.map(([url, before]) => start(env, { url, finalUrl: url, state: "complete", startTime: iso(ws - before) }));
  await settle();

  heldOn(env, id, newTab);
  assert.equal(downloadRecords(env)[0].show.file_name, "report-blank.txt");
  assert.deepEqual(env.chrome.downloads.log.filter((entry: any) => old.includes(entry.id)), [], "no chrome.downloads call for an old item");

  await env.release();
  const response = await responded(env, "click");
  assert.equal(response.ok, true);
  assert.equal("prompt" in response, false, "the click carries no prompt");
});
