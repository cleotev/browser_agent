// The blocks "Sites" and "Categories" (plan section 6, board U): a render test for each
// state with the exact copy and the order of the children, and a press test for each
// button.

import assert from "node:assert/strict";
import { test } from "node:test";
import { renderCategories, renderSites } from "../dist/sites_view.js";
import { FakeDocument, type FakeElement, find, findAll, textsOf } from "./fake_dom.ts";

const SITES = [
  { site: "example.com", kind: "always" },
  { site: "shop.example", kind: "session" },
  { site: "127.0.0.1:8765", kind: "always" },
];
const U1_CATEGORIES = [
  { id: "financial", state: "ask" },
  { id: "adult", state: "blocked_organization" },
  { id: "piracy", state: "allowed" },
];

function shape(block: FakeElement): string[] {
  return block.nodes.map((node) => {
    const { tag, className } = node as FakeElement;
    return className === "" ? tag : `${tag}.${className}`;
  });
}

const labels = (block: FakeElement) => findAll(block, "button").map((control) => control.getAttribute("aria-label"));

const quiet = {
  remove: () => assert.fail("no remove"),
  allow: () => assert.fail("no allow"),
  askAgain: () => assert.fail("no askAgain"),
};

function sites(list: object[], on: object = {}): FakeElement {
  return renderSites(new FakeDocument(), list, { ...quiet, ...on });
}

function categories(list: object[], on: object = {}): FakeElement {
  return renderCategories(new FakeDocument(), list, { ...quiet, ...on });
}

test("U1 the block Sites has one line for each saved site, with a labeled Remove", () => {
  const block = sites(SITES);
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["h2", "div.line", "div.line", "div.line"]);
  assert.deepEqual(textsOf(block), [
    "Sites",
    "example.com · always",
    "Remove",
    "shop.example · this session",
    "Remove",
    "127.0.0.1:8765 · always",
    "Remove",
  ]);
  for (const line of block.nodes.slice(1)) assert.deepEqual(shape(line as FakeElement), ["span", "button"]);
  assert.deepEqual(labels(block), ["Remove example.com", "Remove shop.example", "Remove 127.0.0.1:8765"]);
});

test("U1 the block Categories has the three lines in order, each with the button of its state", () => {
  const block = categories(U1_CATEGORIES);
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["h2", "div.line", "div.line", "div.line"]);
  assert.deepEqual(textsOf(block), [
    "Categories",
    "Financial services · asks before each action",
    "Allow",
    "Adult content · blocked by your organization",
    "Pirated content · allowed",
    "Ask again",
  ]);
  assert.deepEqual(block.nodes.slice(1).map((line) => shape(line as FakeElement)), [
    ["span", "button"],
    ["span"],
    ["span", "button"],
  ]);
  assert.deepEqual(labels(block), ["Allow Financial services", "Ask again for Pirated content"]);
});

test("U a category that you blocked reads blocked by you and has no button", () => {
  const block = categories([{ id: "piracy", state: "blocked_user" }]);
  assert.deepEqual(textsOf(block).slice(-1), ["Pirated content · blocked by you"]);
  assert.deepEqual(shape(block.nodes[3] as FakeElement), ["span"]);
});

test("U the lines of Categories keep their order for a list in another order", () => {
  const block = categories([...U1_CATEGORIES].reverse());
  assert.deepEqual(textsOf(block), textsOf(categories(U1_CATEGORIES)));
});

test("U each label of Allow and Ask again names its category", () => {
  const ask = categories([]);
  assert.deepEqual(labels(ask), ["Allow Financial services", "Allow Adult content", "Allow Pirated content"]);
  const allowed = categories(["financial", "adult", "piracy"].map((id) => ({ id, state: "allowed" })));
  assert.deepEqual(labels(allowed), [
    "Ask again for Financial services",
    "Ask again for Adult content",
    "Ask again for Pirated content",
  ]);
});

test("U2 Sites with no entry has the help line, and Categories always has three lines", () => {
  const empty = sites([]);
  assert.equal(empty.className, "block");
  assert.deepEqual(shape(empty), ["h2", "p.help"]);
  assert.deepEqual(textsOf(empty), ["Sites", "No saved site."]);
  assert.deepEqual(findAll(empty, "button"), []);

  const U2 = [
    "Categories",
    "Financial services · asks before each action",
    "Allow",
    "Adult content · asks before each action",
    "Allow",
    "Pirated content · asks before each action",
    "Allow",
  ];
  const block = categories(["financial", "adult", "piracy"].map((id) => ({ id, state: "ask" })));
  assert.deepEqual(shape(block), ["h2", "div.line", "div.line", "div.line"]);
  assert.deepEqual(textsOf(block), U2);
  // A list with no entry gives the same three lines.
  assert.deepEqual(textsOf(categories([])), U2);
});

test("U Remove gives the site of its line one time", () => {
  for (const { site } of SITES) {
    const removed: string[] = [];
    const block = sites(SITES, { remove: (value: string) => removed.push(value) });
    const control = findAll(block, "button").find((button) => button.getAttribute("aria-label") === `Remove ${site}`)!;
    control.click();
    assert.deepEqual(removed, [site]);
  }
});

test("U Allow and Ask again give the category of their line one time", () => {
  const allowed: string[] = [];
  const asked: string[] = [];
  const on = { allow: (id: string) => allowed.push(id), askAgain: (id: string) => asked.push(id) };
  const block = categories(U1_CATEGORIES, on);
  find(block, "button", "Allow")!.click();
  assert.deepEqual([allowed, asked], [["financial"], []]);
  find(block, "button", "Ask again")!.click();
  assert.deepEqual([allowed, asked], [["financial"], ["piracy"]]);

  const each: string[] = [];
  const all = categories([], { allow: (id: string) => each.push(id) });
  for (const control of findAll(all, "button")) control.click();
  assert.deepEqual(each, ["financial", "adult", "piracy"]);
});
