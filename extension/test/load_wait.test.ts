import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { waitForLoad } from "../dist/load_wait.js";
import { bootWorker, type Env, flush, tick } from "./fake_chrome.ts";

const TAB = 12;
const OTHER_TAB = 13;
const CALL_LIMIT_MS = 30_000;

function listenerCounts({ chrome }: Env) {
  return [chrome.tabs.onUpdated.listeners.length, chrome.tabs.onRemoved.listeners.length];
}

// The tab is loading, so a wait in read mode stays open.
async function boot(t: TestContext) {
  const env = await bootWorker(t);
  env.chrome.tabs.state.set(TAB, { groupId: -1, windowId: 1, status: "loading" });
  return { env, baseline: listenerCounts(env) };
}

// watch records how a wait ended. `state` stays "open" until then.
function watch(wait: Promise<void>) {
  const seen = { state: "open", error: undefined as any };
  wait.then(
    () => {
      seen.state = "done";
    },
    (thrown) => {
      seen.state = "failed";
      seen.error = thrown;
    },
  );
  return seen;
}

test("complete of this tab ends the wait, and other tabs and other statuses do not", async (t) => {
  const { env, baseline } = await boot(t);
  const seen = watch(waitForLoad(TAB));
  await flush();

  env.chrome.tabs.onUpdated.fire(OTHER_TAB, { status: "complete" });
  env.chrome.tabs.onUpdated.fire(TAB, { status: "loading" });
  env.chrome.tabs.onUpdated.fire(TAB, { title: "x" });
  await flush();
  assert.equal(seen.state, "open");

  env.chrome.finishLoad(TAB);
  await flush();
  assert.equal(seen.state, "done");
  assert.deepEqual(listenerCounts(env), baseline);
});

test("complete before arm ends the wait through the read", async (t) => {
  const { env, baseline } = await boot(t);
  env.chrome.finishLoad(TAB);
  const seen = watch(waitForLoad(TAB));
  await flush();
  assert.equal(seen.state, "done");
  assert.deepEqual(listenerCounts(env), baseline);
});

test("unloaded keeps waiting", async (t) => {
  const { env } = await boot(t);
  env.chrome.tabs.state.set(TAB, { groupId: -1, windowId: 1, status: "unloaded" });
  const seen = watch(waitForLoad(TAB));
  await flush();
  assert.equal(seen.state, "open");
  env.chrome.finishLoad(TAB);
  await flush();
  assert.equal(seen.state, "done");
});

test("a tab closed during the wait gives unknown_tab at once", async (t) => {
  const { env, baseline } = await boot(t);
  const seen = watch(waitForLoad(TAB));
  await flush();

  env.chrome.closeTab(OTHER_TAB);
  await flush();
  assert.equal(seen.state, "open");

  env.chrome.closeTab(TAB);
  await flush();
  assert.equal(seen.error.error.code, "unknown_tab");
  assert.deepEqual(listenerCounts(env), baseline);
});

test("a tab gone at the read gives unknown_tab", async (t) => {
  const { env, baseline } = await boot(t);
  env.chrome.tabs.closed.add(TAB);
  const seen = watch(waitForLoad(TAB));
  await flush();
  assert.equal(seen.error.error.code, "unknown_tab");
  assert.deepEqual(listenerCounts(env), baseline);
});

test("a failed read gives a fixed cdp_error with no Chrome text", async (t) => {
  const { env, baseline } = await boot(t);
  env.chrome.tabs.failNext("get", "hunter2");
  const seen = watch(waitForLoad(TAB));
  await flush();
  assert.equal(seen.error.error.code, "cdp_error");
  assert.doesNotMatch(JSON.stringify(seen.error.error), /hunter2/);
  assert.deepEqual(listenerCounts(env), baseline);
});

test("the limit gives timeout and removes the listeners", async (t) => {
  const { env, baseline } = await boot(t);
  const seen = watch(waitForLoad(TAB));
  await flush();

  await tick(env, CALL_LIMIT_MS - 1);
  assert.equal(seen.state, "open");

  await tick(env, 1);
  assert.equal(seen.error.error.code, "timeout");
  assert.equal(seen.error.error.message, "The page did not finish loading in 30 seconds.");
  assert.deepEqual(listenerCounts(env), baseline);
});

test("limitMs 5000 ends with no event at all", async (t) => {
  const { env, baseline } = await boot(t);
  const seen = watch(waitForLoad(TAB, { limitMs: 5_000 }));
  await flush();
  await tick(env, 5_000);
  assert.equal(seen.error.error.code, "timeout");
  assert.deepEqual(listenerCounts(env), baseline);
});

test("start runs after arming and no read happens", async (t) => {
  const { env, baseline } = await boot(t);
  env.chrome.finishLoad(TAB); // The old page's complete, which must not end the wait.
  const { gets } = env.chrome.tabs;
  let armed: number[] = [];
  const seen = watch(
    waitForLoad(TAB, {
      start: async () => {
        armed = listenerCounts(env);
      },
    }),
  );
  await flush();

  assert.deepEqual(armed, baseline.map((count) => count + 1));
  assert.equal(env.chrome.tabs.gets, gets);
  assert.equal(seen.state, "open");

  env.chrome.finishLoad(TAB);
  await flush();
  assert.equal(seen.state, "done");
});

test("a complete fired inside start ends the wait", async (t) => {
  const { env, baseline } = await boot(t);
  const seen = watch(
    waitForLoad(TAB, {
      start: async () => env.chrome.finishLoad(TAB),
    }),
  );
  await flush();
  assert.equal(seen.state, "done");
  assert.deepEqual(listenerCounts(env), baseline);
});

test("a rejected start rethrows the same error", async (t) => {
  const { env, baseline } = await boot(t);
  const failure = new Error("navigate refused");
  const seen = watch(waitForLoad(TAB, { start: () => Promise.reject(failure) }));
  await flush();
  assert.equal(seen.error, failure);
  assert.deepEqual(listenerCounts(env), baseline);
});

test("events after the end change nothing", async (t) => {
  const { env, baseline } = await boot(t);
  const seen = watch(waitForLoad(TAB));
  await flush();
  env.chrome.finishLoad(TAB);
  await flush();

  env.chrome.closeTab(TAB);
  await tick(env, CALL_LIMIT_MS);
  assert.equal(seen.state, "done");
  assert.equal(seen.error, undefined);
  assert.deepEqual(listenerCounts(env), baseline);
});
