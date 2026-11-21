import assert from "node:assert/strict";
import { test } from "node:test";
import { isLoopback, siteNotAllowedError } from "../dist/guard.js";

// Spec 17.3, Guard, item 1: the hosts localhost, 127.0.0.1, and [::1], on any port.
const LOOPBACK = [
  "http://localhost:1/",
  "http://127.0.0.1:8765/x",
  "http://[::1]:9/",
  "https://localhost/",
  "http://LOCALHOST:8765/",
  "http://127.1:8765/", // The URL parser writes 127.0.0.1.
  "http://[0:0:0:0:0:0:0:1]/", // The URL parser writes [::1].
];

const NOT_LOOPBACK = [
  "http://127.0.0.2/",
  "https://example.com/",
  "http://localhost.example.com/",
  "http://localhost./",
  "http://[::2]/",
  "http://0.0.0.0/",
  "about:blank",
  "file:///etc/hosts",
  "chrome://settings/",
  "not a url",
  "",
];

test("isLoopback is true for the loopback hosts on any port", () => {
  for (const url of LOOPBACK) assert.equal(isLoopback(url), true, url);
});

test("isLoopback is false for every other host, a url with no host, and a bad url", () => {
  for (const url of NOT_LOOPBACK) assert.equal(isLoopback(url), false, url);
});

test("isLoopback is false for a value that is not a string", () => {
  for (const value of [undefined, null, 1, {}, ["http://localhost/"]]) {
    assert.equal(isLoopback(value), false, JSON.stringify(value));
  }
});

test("the guard error has the source, message, and fix of the spec", () => {
  assert.deepEqual(siteNotAllowedError(), {
    code: "site_not_allowed",
    message: "act works only on local test pages in M2.1.",
    fix: "M2.1 acts only on local test pages.",
    source: "builtin",
  });
});
