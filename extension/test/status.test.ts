import assert from "node:assert/strict";
import { test } from "node:test";
import { pickBrowser } from "../dist/tools/status.js";
import {
  bootWorker,
  CLIENT,
  flush,
  hellos,
  readFixture,
  request,
  responseTo,
  stubNavigator,
  validateResult,
} from "./fake_chrome.ts";

const CHROME = { brand: "Google Chrome", version: "147.0.7727.101" };
const CHROMIUM = { brand: "Chromium", version: "147.0.7727.101" };
const GREASE = { brand: "Not.A/Brand", version: "99.0.0.0" };

function userAgentData(extra: object = {}) {
  return {
    platform: "macOS",
    brands: [
      { brand: "Not.A/Brand", version: "99" },
      { brand: "Chromium", version: "147" },
      { brand: "Google Chrome", version: "147" },
    ],
    getHighEntropyValues: async () => ({ fullVersionList: [GREASE, CHROMIUM, CHROME] }),
    ...extra,
  };
}

function innerStatus(id: string) {
  return { ...readFixture("request_inner_browser_status.json"), id, client: CLIENT };
}

test("inner browser_status before any daemon hello returns all six fields", async (t) => {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  const { ok, result } = responseTo(env.port, "r");
  assert.equal(ok, true);
  validateResult("browser_status", result);
  assert.deepEqual(result, {
    browser_id: hellos(env.port)[0].browser_id,
    name: "Google Chrome",
    os: "macOS",
    chrome_version: CHROME.version,
    extension_version: env.chrome.runtime.getManifest().version,
    group: [],
  });
});

test("browser_status with and without inner match", async (t) => {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("inner"));
  env.port.deliver(request("outer", "browser_status"));
  await flush();
  assert.deepEqual(responseTo(env.port, "inner").result, responseTo(env.port, "outer").result);
});

test("browser_status returns cdp as an empty list", async (t) => {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").cdp, []);
});

test("pickBrowser table", () => {
  const edge = { brand: "Microsoft Edge", version: "147.0.1" };
  const rows = [
    { name: "Chrome", brands: [GREASE, CHROMIUM, CHROME], want: CHROME },
    { name: "Chrome first", brands: [CHROME, CHROMIUM, GREASE], want: CHROME },
    { name: "Chromium only", brands: [GREASE, CHROMIUM], want: CHROMIUM },
    { name: "Edge", brands: [GREASE, CHROMIUM, edge], want: edge },
    { name: "empty list", brands: [], want: { brand: "Google Chrome", version: "" } },
    { name: "grease only", brands: [GREASE], want: { brand: "Google Chrome", version: "" } },
  ];
  for (const { name, brands, want } of rows) assert.deepEqual(pickBrowser(brands), want, name);

  const grease = [
    "Not.A/Brand",
    "Not A Brand",
    " Not A;Brand",
    "Not)A;Brand",
    "(Not(A:Brand",
    "Not/A)Brand",
    "not a brand",
    "Not_A Brand",
    "Not?A_Brand",
    "_Not_A_Brand_",
  ];
  for (const brand of grease) {
    assert.deepEqual(pickBrowser([{ brand, version: "8" }, CHROMIUM, CHROME]), CHROME, brand);
    assert.deepEqual(pickBrowser([{ brand, version: "8" }, CHROMIUM]), CHROMIUM, brand);
  }
});

test("pickBrowser keeps a brand that only looks like grease", () => {
  const brand = { brand: "Not A Brand Browser", version: "1" };
  assert.deepEqual(pickBrowser([brand]), brand);
});

test("chrome_version is the full version", async (t) => {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  assert.equal(responseTo(env.port, "r").result.chrome_version, CHROME.version);
});

test("an empty fullVersionList falls back to brands", async (t) => {
  stubNavigator(t, userAgentData({ getHighEntropyValues: async () => ({ fullVersionList: [] }) }));
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  const { result } = responseTo(env.port, "r");
  assert.equal(result.name, "Google Chrome");
  assert.equal(result.chrome_version, "147");
});

test("a rejected getHighEntropyValues falls back to brands", async (t) => {
  stubNavigator(
    t,
    userAgentData({
      getHighEntropyValues: async () => {
        throw new Error("denied");
      },
    }),
  );
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  const { ok, result } = responseTo(env.port, "r");
  assert.equal(ok, true);
  validateResult("browser_status", result);
  assert.equal(result.name, "Google Chrome");
  assert.equal(result.chrome_version, "147");
});

test("a getHighEntropyValues with no list falls back to brands", async (t) => {
  stubNavigator(t, userAgentData({ getHighEntropyValues: async () => ({}) }));
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  assert.equal(responseTo(env.port, "r").result.chrome_version, "147");
});

test("no userAgentData still gives a valid result", async (t) => {
  stubNavigator(t, undefined);
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  const { ok, result } = responseTo(env.port, "r");
  assert.equal(ok, true);
  validateResult("browser_status", result);
  assert.equal(result.name, "Google Chrome");
  assert.equal(result.os, "");
  assert.equal(result.chrome_version, "");
});
