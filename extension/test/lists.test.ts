// The lists of the daemon hello and the block matcher (#253; spec 17.4, Policy files and block
// lists, items 1 to 3, 9, and 10; plan D41, D42, R4). lists.ts keeps its lists in memory and
// touches no chrome API, so these tests call it directly and start each test with no list.
// block_check.test.ts drives the same rules through the worker.

import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import {
  blockEntries,
  blockOf,
  dropAllLists,
  dropClientLists,
  hostForm,
  listsUnion,
  onBlocksChange,
  onListsChange,
  setCategoryBlocks,
  setClientLists,
} from "../dist/lists.js";

const CLIENT = "4242";
const OTHER = "777";

const changes = { lists: 0, blocks: 0 };
onListsChange(() => void changes.lists++);
onBlocksChange(() => void changes.blocks++);

beforeEach(() => {
  dropAllLists();
  setCategoryBlocks([]);
  changes.lists = 0;
  changes.blocks = 0;
});

const block = (host: string, source = "user", path?: string) => ({ host, source, ...(path === undefined ? {} : { path }) });

test("the one form of a host: the URL parser host in lower-case ASCII with its port, and one dot at the end dropped", () => {
  const forms: [string, string | null][] = [
    ["blocked.example", "blocked.example"],
    ["Blocked.Example.", "blocked.example"],
    ["BÜCHER.example", "xn--bcher-kva.example"],
    ["xn--bcher-kva.example", "xn--bcher-kva.example"],
    ["localhost:8765", "localhost:8765"],
    ["localhost.:8765", "localhost:8765"],
    ["localhost:80", "localhost"], // The default ports of http and https go.
    ["localhost:443", "localhost"],
    ["localhost:8443", "localhost:8443"],
    ["[::1]:8080", "[::1]:8080"],
    ["127.1", "127.0.0.1"],
    ["a b", null],
    ["https://x.example/y", null],
    ["x.example/y", null],
    ["x.example?q", null],
    ["x.example#f", null],
    ["user@x.example", null],
    ["a..example", null],
    [".", null],
    ["", null],
  ];
  for (const [text, form] of forms) assert.equal(hostForm(text), form, text);
});

test("HOP a block entry blocks its host and each subdomain, with its source, and no other host", () => {
  setClientLists(CLIENT, { block: [block("blocked.example")] });

  assert.equal(blockOf("https://www.blocked.example/x"), "user");
  assert.equal(blockOf("https://blocked.example/"), "user");
  assert.equal(blockOf("http://blocked.example:8080/x"), "user", "an entry with no port holds each port");
  assert.equal(blockOf("https://notblocked.example/"), null);
  assert.equal(blockOf("https://blocked.example.org/"), null);
  assert.equal(blockOf("https://other.example/?u=blocked.example"), null);
});

test("R4 another spelling of a blocked host does not pass: a dot at the end, upper case, and an IDN form", () => {
  setClientLists(CLIENT, { block: [block("blocked.example"), block("xn--bcher-kva.example")] });

  assert.equal(blockOf("https://www.blocked.example./x"), "user");
  assert.equal(blockOf("https://blocked.example./"), "user");
  assert.equal(blockOf("https://BLOCKED.example/"), "user");
  assert.equal(blockOf("https://bücher.example/"), "user");
  assert.equal(blockOf("https://BÜCHER.example/a"), "user");
});

test("R4 an entry with a path blocks only that path prefix, decodes the escapes of the URL, and keeps the case", () => {
  setClientLists(CLIENT, { block: [block("example.com", "user", "/admin")] });

  assert.equal(blockOf("https://example.com/admin"), "user");
  assert.equal(blockOf("https://example.com/admin/x?q=1"), "user");
  assert.equal(blockOf("https://www.example.com/admin/x"), "user");
  assert.equal(blockOf("https://example.com/%61dmin"), "user");
  assert.equal(blockOf("https://example.com./%61dmin/x"), "user");
  assert.equal(blockOf("https://example.com/Admin"), null, "the path keeps its case");
  assert.equal(blockOf("https://example.com/other/admin"), null);
  assert.equal(blockOf("https://example.com/"), null);
});

test("R4 the escapes of an entry path are decoded too, and one bad escape in a URL does not keep the rest of its path escaped", () => {
  setClientLists(CLIENT, { block: [block("example.com", "user", "/caf%C3%A9"), block("example.org", "user", "/%E0%A4%A")] });

  assert.equal(blockOf("https://example.com/café/menu"), "user");
  assert.equal(blockOf("https://example.com/caf%c3%a9"), "user");
  assert.equal(blockOf("https://example.com/caf%C3%A9/x%ZZ"), "user", "a % with no two hex digits stays");
  assert.equal(blockOf("https://example.com/caf%C3%A9%FF"), "user", "a byte that is not UTF-8 decodes to U+FFFD");
  assert.equal(blockOf("https://example.org/%E0%A4%A"), "user");
  assert.equal(blockOf("https://example.org/x"), null);
});

test("an entry with a default port of http or https holds each port of its host", () => {
  setClientLists(CLIENT, { block: [block("bank.example:443"), block("shop.example:80")] });

  assert.deepEqual(listsUnion().block.map(({ host }: any) => host), ["bank.example", "shop.example"]);
  assert.equal(blockOf("https://bank.example/"), "user");
  assert.equal(blockOf("http://bank.example:8080/"), "user");
  assert.equal(blockOf("http://shop.example/"), "user");
  assert.equal(blockOf("https://shop.example/"), "user");
});

test("an entry with a port blocks only that port", () => {
  setClientLists(CLIENT, { block: [block("localhost:8080")] });

  assert.equal(blockOf("http://localhost:8080/x"), "user");
  assert.equal(blockOf("http://localhost.:8080/x"), "user");
  assert.equal(blockOf("http://localhost:8081/x"), null);
  assert.equal(blockOf("http://localhost/x"), null);
});

test("a URL with a scheme other than http or https, and a text that is no URL, give null", () => {
  setClientLists(CLIENT, { block: [block("blocked.example")] });

  for (const url of ["ftp://blocked.example/", "ws://blocked.example/", "about:blank", "blocked.example", ""]) {
    assert.equal(blockOf(url), null, url);
  }
});

test("D42 the built-in entry passwords.google.com blocks with the source builtin and no hello list", () => {
  assert.equal(blockOf("https://passwords.google.com/"), "builtin");
  assert.equal(blockOf("https://passwords.google.com./x"), "builtin");
  assert.equal(blockOf("https://accounts.google.com/"), null);
  assert.deepEqual(blockEntries(), [{ host: "passwords.google.com", source: "builtin" }]);
});

test("a host in the list of the user and of the organization gives organization, and a user entry wins over builtin", () => {
  setClientLists(CLIENT, { block: [block("blocked.example", "user"), block("blocked.example", "organization"), block("google.com", "user")] });

  assert.equal(blockOf("https://www.blocked.example/"), "organization");
  assert.equal(blockOf("https://passwords.google.com/"), "user");
});

test("an entry with a wrong form drops out, and the other entries of the hello stay", () => {
  setClientLists(CLIENT, {
    block: [
      block("a b"),
      block("https://x.example/y"),
      block("builtin.example", "builtin"),
      { host: "nosource.example" },
      { host: 7, source: "user" },
      block("relative.example", "user", "admin"),
      block("space.example", "user", "/a b"),
      block("star.example", "user", "/a*"),
      block("query.example", "user", "/a?b"),
      block("ok.example"),
      "not an object",
    ],
  });

  assert.deepEqual(listsUnion().block, [{ host: "ok.example", source: "user" }]);
  assert.equal(blockOf("https://x.example/y"), null);
});

test("a hello with the hosts BÜCHER.example and example.com in one list keeps both in ASCII", () => {
  setClientLists(CLIENT, { block: [block("BÜCHER.example"), block("example.com")] });

  assert.deepEqual(listsUnion().block.map(({ host }: any) => host), ["xn--bcher-kva.example", "example.com"]);
  assert.equal(blockOf("https://bücher.example/"), "user");
  assert.equal(blockOf("https://example.com/"), "user");
});

test("a category_sites entry with the site localhost:8765 stays in the union with that form, and one with a path drops out", () => {
  setClientLists(CLIENT, {
    category_sites: [
      { category: "financial", site: "localhost:8765", source: "user" },
      { category: "financial", site: "MyBank.Example.", source: "organization" },
      { category: "financial", site: "mybank.example/login", source: "user" },
      { category: "shopping", site: "shop.example", source: "user" },
      { category: "adult", site: "x.example", source: "builtin" },
    ],
  });

  assert.deepEqual(listsUnion().category_sites, [
    { category: "financial", site: "localhost:8765", source: "user" },
    { category: "financial", site: "mybank.example", source: "organization" },
  ]);
});

test("the other lists keep their items in the form of the daemon, and an item with a wrong form drops out", () => {
  setClientLists(CLIENT, {
    names: [{ text: "Confirm booking", source: "organization" }, { text: "", source: "user" }, { text: "x" }],
    autocomplete: [{ value: "cc-exp", source: "user" }, { value: 3, source: "user" }],
    paths: [{ segment: "subscribe", source: "user" }, { segment: "x", source: "builtin" }],
    block_categories: [{ category: "financial", source: "organization" }, { category: "news", source: "user" }],
    unknown: [{ x: 1 }],
  });

  assert.deepEqual(listsUnion(), {
    block: [],
    names: [{ text: "Confirm booking", source: "organization" }],
    autocomplete: [{ value: "cc-exp", source: "user" }],
    paths: [{ segment: "subscribe", source: "user" }],
    block_categories: [{ category: "financial", source: "organization" }],
    category_sites: [],
  });
});

test("a hello with no lists, {}, or a value that is not an object gives six empty lists", () => {
  for (const value of [undefined, {}, [], "lists", null]) {
    setClientLists(CLIENT, value);
    assert.deepEqual(listsUnion(), { block: [], names: [], autocomplete: [], paths: [], block_categories: [], category_sites: [] });
  }
});

test("the union holds the items of each live client once, and a second hello replaces the lists of its client", () => {
  setClientLists(CLIENT, { block: [block("a.example"), block("b.example")], paths: [{ segment: "cart", source: "user" }] });
  setClientLists(OTHER, { block: [block("b.example"), block("c.example", "organization")], paths: [{ segment: "cart", source: "user" }] });

  assert.deepEqual(listsUnion().block.map(({ host }: any) => host), ["a.example", "b.example", "c.example"]);
  assert.deepEqual(listsUnion().paths, [{ segment: "cart", source: "user" }]);

  setClientLists(CLIENT, { block: [block("d.example")] });
  assert.deepEqual(listsUnion().block.map(({ host }: any) => host), ["d.example", "b.example", "c.example"]);
  assert.equal(blockOf("https://a.example/"), null);
});

test("A24 after client_gone the entries of that client block nothing, and the entries of a second live client still block", () => {
  setClientLists(CLIENT, { block: [block("gone.example"), block("both.example")] });
  setClientLists(OTHER, { block: [block("live.example"), block("both.example")] });

  dropClientLists(CLIENT);

  assert.equal(blockOf("https://gone.example/"), null);
  assert.equal(blockOf("https://live.example/"), "user");
  assert.equal(blockOf("https://both.example/"), "user");
  dropAllLists();
  assert.equal(blockOf("https://live.example/"), null, "a teardown drops each client");
});

test("a hook of onListsChange runs after a hello with lists and after client_gone, and not for a hello that changes nothing", () => {
  setClientLists(CLIENT, { block: [block("a.example")] });
  assert.deepEqual(changes, { lists: 1, blocks: 1 });

  setClientLists(CLIENT, { block: [block("A.example.")] });
  assert.deepEqual(changes, { lists: 1, blocks: 1 }, "the same lists in the one form");

  dropClientLists(CLIENT);
  assert.deepEqual(changes, { lists: 2, blocks: 2 });

  dropClientLists(CLIENT);
  dropAllLists();
  assert.deepEqual(changes, { lists: 2, blocks: 2 }, "no client had lists");
});

test("a setCategoryBlocks entry with the source organization blocks its host and a subdomain, runs the block hook, and no list hook", () => {
  setCategoryBlocks([{ host: "MyBank.Example", source: "organization" }, { host: "bad host", source: "user" }, { host: "x.example", source: "builtin" }]);

  assert.equal(blockOf("https://mybank.example/"), "organization");
  assert.equal(blockOf("https://login.mybank.example/a"), "organization");
  assert.equal(blockOf("https://x.example/"), null);
  assert.deepEqual(changes, { lists: 0, blocks: 1 });
  assert.deepEqual(blockEntries().at(-1), { host: "mybank.example", source: "organization" });

  setCategoryBlocks([{ host: "mybank.example", source: "organization" }]);
  assert.deepEqual(changes, { lists: 0, blocks: 1 }, "the same entries change nothing");
  setCategoryBlocks([]);
  assert.equal(blockOf("https://mybank.example/"), null);
  assert.deepEqual(changes, { lists: 0, blocks: 2 });
});

test("a hook that throws or rejects is logged and does not stop the other hooks", async (t) => {
  t.mock.method(console, "error", () => {});
  let after = 0;
  onListsChange(() => {
    throw new Error("hook threw");
  });
  onListsChange(() => Promise.reject(new Error("hook rejected")));
  onListsChange(() => void after++);

  setClientLists(CLIENT, { block: [block("a.example")] });
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(after, 1);
  const logged = (console.error as any).mock.calls.map((entry: any) => entry.arguments[0].message);
  assert.deepEqual(logged.sort(), ["hook rejected", "hook threw"]);
});
