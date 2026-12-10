// The site key (spec 17.4, Site permission, item 3; D20, D56, #251). The vectors are
// tests/test_psl.txt of the public suffix list, copied to fixtures/psl_tests.txt.

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { PSL_RULES, PSL_VERSION } from "../dist/psl_data.js";
import { registrableDomain, siteKey } from "../dist/site_key.js";
import { EXT_DIR, REPO_DIR } from "./support.ts";

const VECTOR = /^checkPublicSuffix\((null|'[^']*'), (null|'[^']*')\);$/;
const RULE = /^(\*\.|!)?[a-z0-9-]+(\.[a-z0-9-]+)*$/;

// A name as the URL parser writes it: lower case, and in ASCII (xn--).
const hostOf = (name: string) => new URL(`http://${name}/`).hostname;
const quoted = (text: string) => (text === "null" ? null : text.slice(1, -1));

test("registrableDomain and siteKey pass each line of the test vectors of the list", () => {
  const text = readFileSync(join(EXT_DIR, "test", "fixtures", "psl_tests.txt"), "utf8");
  const lines = text.split("\n").filter((line) => line.startsWith("checkPublicSuffix("));
  assert.ok(lines.length > 0, "the fixture has vector lines");
  for (const line of lines) {
    const match = VECTOR.exec(line);
    assert.ok(match, line);
    const input = quoted(match[1]);
    const output = quoted(match[2]);
    const host = input === null ? "" : hostOf(input);
    assert.equal(registrableDomain(host), output === null ? null : hostOf(output), line);
    // A public suffix and a name with one label are their own site. A host with an empty
    // label has no site.
    const own = host.split(".").includes("") ? null : host;
    const key = siteKey(input === null ? "" : `http://${input}/`);
    assert.equal(key, output === null ? own : hostOf(output), line);
  }
});

test("siteKey keeps the host and a port that is not the default for an IP address, a one-label name, and a name under .localhost", () => {
  const cases = [
    ["http://127.0.0.1:8765/", "127.0.0.1:8765"],
    ["http://[::1]:8765/", "[::1]:8765"],
    ["http://[::1]/", "[::1]"],
    ["http://localhost:8765/", "localhost:8765"],
    ["http://localhost/", "localhost"],
    ["https://localhost/", "localhost"],
    ["http://localhost:80/", "localhost"],
    ["https://localhost:443/", "localhost"],
    ["http://a.localhost:8765/", "a.localhost:8765"],
    ["http://0x7f.1/", "127.0.0.1"], // The URL parser writes 127.0.0.1.
  ];
  for (const [url, key] of cases) assert.equal(siteKey(url), key, url);
});

test("siteKey gives the registered domain with the private part: a.github.io and b.github.io are two sites, and github.io is its own", () => {
  assert.equal(siteKey("https://a.github.io/"), "a.github.io");
  assert.equal(siteKey("https://b.github.io/x"), "b.github.io");
  assert.equal(siteKey("https://www.a.github.io/"), "a.github.io");
  assert.equal(siteKey("https://github.io/"), "github.io");
  assert.equal(siteKey("http://www.example.co.uk/"), "example.co.uk");
});

test("siteKey drops the scheme and the port of a registered domain", () => {
  assert.equal(siteKey("http://www.example.com/"), "example.com");
  assert.equal(siteKey("https://example.com:8443/x"), "example.com");
});

test("siteKey gives null for a scheme that is not http or https and for a text that is no URL", () => {
  const urls = [
    "about:blank",
    "data:text/plain,1",
    "blob:http://127.0.0.1:8765/x",
    "chrome://newtab/",
    "file:///etc/hosts",
    "ftp://example.com/",
    "ws://example.com/",
    "not a url",
    "",
  ];
  for (const url of urls) assert.equal(siteKey(url), null, url);
});

test("siteKey drops one dot at the end, and a host with an empty label gives null", () => {
  assert.equal(siteKey("http://example.com./"), "example.com");
  assert.equal(siteKey("http://localhost.:8765/"), "localhost:8765");
  for (const url of ["http://example.com../", "http://.com/", "http://a..b/"]) {
    assert.equal(siteKey(url), null, url);
  }
});

test("siteKey of an IDN host gives the xn-- form", () => {
  assert.equal(siteKey("http://食狮.com.cn/"), "xn--85x722f.com.cn");
});

test("PSL_RULES holds only ASCII rules of the three forms, with no repeat", () => {
  for (const rule of PSL_RULES) assert.match(rule, RULE);
  assert.equal(new Set(PSL_RULES).size, PSL_RULES.length);
  for (const rule of ["github.io", "*.ck", "!www.ck"]) assert.ok(PSL_RULES.includes(rule), rule);
});

test("psl_data.ts names its snapshot date and the refresh rule, and NOTICE names the same snapshot", () => {
  const data = readFileSync(join(EXT_DIR, "src", "psl_data.ts"), "utf8");
  assert.match(PSL_VERSION, /^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}_UTC$/);
  assert.match(data, /Refresh at each milestone/);
  assert.ok(data.includes(`// Snapshot: ${PSL_VERSION.slice(0, 10)} (VERSION ${PSL_VERSION})`));
  const commit = /^\/\/ Commit: ([0-9a-f]{40})$/m.exec(data)?.[1];
  assert.ok(commit, "psl_data.ts names its commit");

  const notice = readFileSync(join(REPO_DIR, "NOTICE"), "utf8");
  assert.ok(notice.includes("Component: public suffix list data of the extension"));
  // A line break can fall at any space of the sentence.
  const snapshot = `snapshot of ${PSL_VERSION.slice(0, 10)} (VERSION ${PSL_VERSION}, COMMIT ${commit})`;
  assert.ok(notice.replace(/\s+/g, " ").includes(snapshot), snapshot);
});

// The limits page names the snapshot, because a newer suffix can make two sites count as one
// (#507). A refresh of the list fails this test until the page has the new date.
test("LIMITS.md names the snapshot date of psl_data.ts", () => {
  const limits = readFileSync(join(REPO_DIR, "docs", "user", "LIMITS.md"), "utf8");
  const lines = limits.split("\n").filter((line) => line.startsWith("Public suffix list snapshot:"));
  assert.deepEqual(lines, [`Public suffix list snapshot: \`${PSL_VERSION.slice(0, 10)}\``]);
});
