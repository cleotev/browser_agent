import assert from "node:assert/strict";
import { test } from "node:test";
import { RING_SIZE, hostOf, ringEnd, ringLost, ringStart } from "../dist/ring.js";

const NOW = 1_000;
const LATER = 2_000;
const CALLER = "4242";

const call = (id: string, extra: object = {}) =>
  ({ id, client: CALLER, tool: "navigate", args: {}, inner: false, cdp: [], ...extra }) as any;
const ok = (id: string, result: object = {}) =>
  ({ v: 1, type: "response", ok: true, id, result }) as any;

const entry = (id: string, extra: object = {}) => ({
  id,
  client: CALLER,
  client_name: "hermes",
  tool: "navigate",
  site: "",
  started_at: NOW,
  ended_at: null as number | null,
  status: "running" as const,
  code: null as string | null,
  ...extra,
});

const ended = (count: number) =>
  Array.from({ length: count }, (_, i) => entry(`old-${i}`, { status: "ok", ended_at: NOW }));

const HOSTS: [string, string][] = [
  ["https://a.example/path?q=1#top", "a.example"],
  ["http://a.example:8443/", "a.example:8443"],
  ["https://user:pass@a.example/", "a.example"],
  ["http://127.0.0.1:8765/text.html", "127.0.0.1:8765"],
];

test("hostOf gives only the host for each url form", () => {
  for (const [url, want] of HOSTS) assert.equal(hostOf(url), want, url);
});

test("hostOf gives empty text for a non-string, a bad url, and about:blank", () => {
  for (const url of [undefined, null, 7, {}, "", "not a url", "about:blank"]) {
    assert.equal(hostOf(url), "", String(url));
  }
});

test("ringStart at 199 entries keeps all 200", () => {
  const ring = ringStart(ended(RING_SIZE - 1), call("new"), {}, NOW);
  assert.equal(ring.length, 200);
  assert.equal(ring[0].id, "old-0");
  assert.equal(ring.at(-1)?.id, "new");
});

test("ringStart at 200 entries drops the oldest and keeps 200", () => {
  const ring = ringStart(ended(RING_SIZE), call("new"), {}, NOW);
  assert.equal(ring.length, 200);
  assert.equal(ring[0].id, "old-1");
  assert.equal(ring.at(-1)?.id, "new");
});

test("ringStart returns the same array for an inner call", () => {
  const ring = ended(1);
  assert.equal(ringStart(ring, call("inner", { inner: true }), {}, NOW), ring);
});

test("ringEnd of an evicted id returns the same array", () => {
  const ring = ended(RING_SIZE);
  assert.equal(ringEnd(ring, call("evicted"), ok("evicted"), LATER), ring);
});

test("ringEnd matches the client as well as the id", () => {
  const ring = [entry("same", { client: "777" })];
  assert.equal(ringEnd(ring, call("same"), ok("same"), LATER), ring);
});

test("a late end keeps lost", () => {
  const lost = ringLost([entry("r")], LATER);
  assert.equal(lost[0].status, "lost");
  assert.equal(ringEnd(lost, call("r"), ok("r"), LATER + 1), lost);
});

test("ringLost sets lost and the end time on running calls only", () => {
  const done = entry("done", { status: "ok", ended_at: NOW });
  assert.deepEqual(ringLost([done, entry("r")], LATER), [
    done,
    entry("r", { status: "lost", ended_at: LATER }),
  ]);
});

test("ringLost with no running call returns the same array", () => {
  const ring = ended(2);
  assert.equal(ringLost(ring, LATER), ring);
});
