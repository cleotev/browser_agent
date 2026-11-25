// The protected rules (#255; spec 17.4, Protected actions, items 1, 3, 5 to 8, and 13; plan D27,
// D28, D30 to D33, D36). matchRules makes no Chrome call, so these tables call it with a target
// as target.ts gives it, the sticky ids of a tab, and the lists of the hello. target.test.ts
// covers the reader, and act.test.ts the step at the three call places.

import assert from "node:assert/strict";
import { test } from "node:test";
import { declinedKey, matchedName, matchRules, nameSource, ruleOrder, targetUrl, topSource } from "../dist/rules.js";

const NO_LISTS = { names: [], autocomplete: [], paths: [] };
const PAGE = "http://127.0.0.1:8765/m22/plain-a.html";

type Info = {
  node?: { frame?: string; node: number };
  parent?: { node: { frame?: string; node: number }; name: string };
  name?: string;
  href?: string;
  form?: { action: string; autocomplete: string[]; submit: boolean; submits: number[] };
  frameUrl?: string;
};

function info(fields: Info = {}) {
  return { node: { node: 10 }, name: "", role: "button", frameUrl: PAGE, ...fields };
}

function rules(fields: Info, sticky: object[] = [], lists: object = NO_LISTS, declined: string[] = []) {
  return matchRules(info(fields), sticky, lists, declined).map(({ rule }: { rule: string }) => rule);
}

test("pattern: a name of D28 matches as whole words with no case, so Pay $10 holds pay and Payment does not", () => {
  for (const name of ["Buy now", "BUY NOW!", "Pay $10", "Sign up for the newsletter", "  Place\n order ", "Check out", "Join now!"]) {
    assert.deepEqual(rules({ name }), ["pattern"], name);
  }
  for (const name of ["Payment methods", "Paypal", "Continue", "Buyer guide", "Registered users", "", "   "]) {
    assert.deepEqual(rules({ name }), [], name);
  }
});

test("pattern: a names entry of the lists matches with its own source, and the best source wins", () => {
  const lists = { ...NO_LISTS, names: [{ text: "confirm booking", source: "organization" }, { text: "Buy", source: "user" }] };
  assert.equal(nameSource("Confirm booking now", lists.names), "organization");
  assert.equal(nameSource("Buy now", lists.names), "user", "the user entry outranks the built-in one");
  assert.equal(nameSource("Booking", lists.names), null);
  assert.deepEqual(matchRules(info({ name: "Confirm booking" }), [], lists, []), [{ rule: "pattern", source: "organization" }]);
});

const CARD_FORM = { action: PAGE, autocomplete: ["section-a", "cc-number"], submit: true, submits: [10] };

test("r_form: a submit control of a form with a cc-number field asks, and a control that does not submit does not", () => {
  assert.deepEqual(rules({ form: CARD_FORM }), ["r_form"]);
  assert.deepEqual(rules({ form: { ...CARD_FORM, submit: false } }), []);
  for (const value of ["new-password", "cc-csc"]) {
    assert.deepEqual(rules({ form: { ...CARD_FORM, autocomplete: [value] } }), ["r_form"], value);
  }
  assert.deepEqual(rules({ form: { ...CARD_FORM, autocomplete: ["email", "current-password"] } }), []);
  const lists = { ...NO_LISTS, autocomplete: [{ value: "cc-exp", source: "user" }] };
  assert.deepEqual(matchRules(info({ form: { ...CARD_FORM, autocomplete: ["cc-exp"] } }), [], lists, []), [{ rule: "r_form", source: "user" }]);
});

test("r_url and target_path: a whole path segment of the frame URL or of the target, in any case and decoded, and /cartoon is no cart", () => {
  assert.deepEqual(rules({ name: "Continue", frameUrl: "http://127.0.0.1:8765/checkout/step2" }), ["r_url"]);
  assert.deepEqual(rules({ name: "Continue", href: "http://127.0.0.1:8765/cart", frameUrl: "http://127.0.0.1:8765/shop" }), ["target_path"]);
  assert.deepEqual(rules({ href: "http://127.0.0.1:8765/cartoon" }), []);
  assert.deepEqual(rules({ href: "http://127.0.0.1:8765/shop/Cart?x=1" }), ["target_path"]);
  assert.deepEqual(rules({ href: "http://127.0.0.1:8765/%63art" }), ["target_path"]);
  assert.deepEqual(rules({ frameUrl: "http://127.0.0.1:8765/a?next=/signup#/register" }), [], "no segment of the query or the fragment");
  assert.deepEqual(rules({ form: { ...CARD_FORM, autocomplete: [], action: "http://127.0.0.1:8765/register/" } }), ["target_path"]);
  assert.deepEqual(rules({ form: { ...CARD_FORM, autocomplete: [], submit: false, action: "http://127.0.0.1:8765/register/" } }), [], "a control that does not submit does not go to the action");
  const lists = { ...NO_LISTS, paths: [{ segment: "subscribe", source: "organization" }] };
  assert.deepEqual(matchRules(info({ frameUrl: "http://127.0.0.1:8765/subscribe/" }), [], lists, []), [{ rule: "r_url", source: "organization" }]);
});

test("sticky: the node or its named parent is in the sticky ids, by frame and backend node id", () => {
  assert.deepEqual(rules({ name: "Continue" }, [{ node: 10 }]), ["sticky"]);
  assert.deepEqual(rules({ name: "Continue" }, [{ node: 11 }]), []);
  assert.deepEqual(rules({ name: "Continue" }, [{ frame: "F1", node: 10 }]), [], "another frame is another node");
  assert.deepEqual(rules({ parent: { node: { node: 7 }, name: "Go" } }, [{ node: 7 }]), ["sticky"]);
  assert.deepEqual(matchRules(info({ name: "Continue" }), [{ node: 10 }], NO_LISTS, []), [{ rule: "sticky", source: "builtin" }]);
  assert.deepEqual(rules({ name: "Buy now" }, [{ node: 10 }]), ["pattern"], "a name that matches now asks with pattern alone");
});

test("D35 pattern reads the name of the target and of its nearest named parent, and the prompt shows the name that matched", () => {
  const icon = { name: "cart icon", parent: { node: { node: 7 }, name: "Buy now" } };
  assert.deepEqual(rules(icon), ["pattern"]);
  assert.equal(matchedName(info(icon), []), "Buy now");
  assert.equal(matchedName(info({ name: "Subscribe", parent: { node: { node: 7 }, name: "Buy now" } }), []), "Subscribe", "the own name first");
  assert.equal(matchedName(info({ name: "Continue" }), []), "Continue", "no match keeps the name");
  assert.deepEqual(rules({ name: "cart icon", parent: { node: { node: 7 }, name: "Shop" } }), []);
  const lists = { ...NO_LISTS, names: [{ text: "cart icon", source: "organization" }] };
  assert.deepEqual(matchRules(info(icon), [], lists, []), [{ rule: "pattern", source: "organization" }], "the best source of both names");
});

test("the rules come in the fixed order, once each, and the source is organization, then user, then builtin", () => {
  const lists = { ...NO_LISTS, paths: [{ segment: "checkout", source: "user" }] };
  const matches = matchRules(info({ name: "Continue", form: CARD_FORM, href: "http://x.example/cart", frameUrl: "http://x.example/checkout" }), [{ node: 10 }], lists, []);
  assert.deepEqual(ruleOrder(matches), ["sticky", "r_form", "r_url", "target_path"]);
  const named = matchRules(info({ name: "Buy now", form: CARD_FORM, frameUrl: "http://x.example/checkout" }), [], lists, []);
  assert.deepEqual(ruleOrder(named), ["pattern", "r_form", "r_url"]);
  assert.equal(topSource(matches), "user", "the checkout entry of the user");
  assert.deepEqual(ruleOrder([{ rule: "no_focus", source: "builtin" }, { rule: "pattern", source: "builtin" }, { rule: "pattern", source: "user" }]), ["pattern", "no_focus"]);
  assert.equal(topSource([{ rule: "pattern", source: "user" }, { rule: "r_url", source: "organization" }]), "organization");
  assert.equal(topSource([]), "builtin");
});

test("targetUrl is the href, else the action of a form that the control submits", () => {
  assert.equal(targetUrl(info({ href: "http://a.example/x", form: CARD_FORM })), "http://a.example/x");
  assert.equal(targetUrl(info({ form: CARD_FORM })), PAGE);
  assert.equal(targetUrl(info({ form: { ...CARD_FORM, submit: false } })), undefined);
  assert.equal(targetUrl(info()), undefined);
});

test("declinedKey gives the scheme, host, port, and path with no query and no fragment, in the form of the block match", () => {
  const cases: [string, string | null][] = [
    ["https://shop.example/cart?x=1#y", "https://shop.example/cart"],
    ["https://Shop.Example./%63art?x=1", "https://shop.example/cart"],
    ["http://127.0.0.1:8765/m22/cart/", "http://127.0.0.1:8765/m22/cart/"],
    ["https://shop.example:443/Cart", "https://shop.example/Cart"],
    ["http://[::1]:8765/a%2", "http://[::1]:8765/a%2"],
    ["https://shop.example", "https://shop.example/"],
    ["mailto:a@shop.example", null],
    ["javascript:void(0)", null],
    ["not a url", null],
  ];
  for (const [url, key] of cases) assert.equal(declinedKey(url), key, url);
  assert.equal(declinedKey("https://Shop.Example./%63art?x=1"), declinedKey("https://shop.example/cart"));
});

// --- declined_target (#256; spec 17.4, Protected actions, items 8 and 15 (6); plan D33, R4). The
// URLs of a click (targetUrls) read declined_targets by declinedKey, so another spelling of a
// declined target matches and the frame URL does not count.

const DECLINED = ["https://shop.example/item/7"];

test("declined_target: an href or the action of a submit control whose declined key is in the list asks with the source builtin after target_path, and the action of a field that does not submit and another path do not", () => {
  const form = { ...CARD_FORM, autocomplete: [], action: "https://shop.example/item/7" };
  assert.deepEqual(matchRules(info({ href: "https://shop.example/item/7?ref=1#top" }), [], NO_LISTS, DECLINED), [{ rule: "declined_target", source: "builtin" }]);
  assert.deepEqual(rules({ href: "https://Shop.Example./%69tem/7" }, [], NO_LISTS, DECLINED), ["declined_target"], "R4: the key of the block match");
  assert.deepEqual(rules({ form }, [], NO_LISTS, DECLINED), ["declined_target"], "the action of a submit control");
  assert.deepEqual(rules({ href: "https://shop.example/item/8", form }, [], NO_LISTS, DECLINED), ["declined_target"], "the action beside an href of another path");

  const lists = { ...NO_LISTS, paths: [{ segment: "item", source: "user" }] };
  const both = matchRules(info({ name: "Buy now", href: "https://shop.example/item/7" }), [], lists, DECLINED);
  assert.deepEqual(both, [
    { rule: "pattern", source: "builtin" },
    { rule: "target_path", source: "user" },
    { rule: "declined_target", source: "builtin" },
  ]);
  assert.deepEqual(ruleOrder(both), ["pattern", "target_path", "declined_target"]);
  assert.equal(topSource(both), "user");

  assert.deepEqual(rules({ form: { ...form, submit: false } }, [], NO_LISTS, DECLINED), [], "a field that does not submit does not go to the action");
  for (const href of ["https://shop.example/item/8", "https://shop.example/item", "https://shop.example:8443/item/7", "http://shop.example/item/7", "https://www.shop.example/item/7"]) {
    assert.deepEqual(rules({ href }, [], NO_LISTS, DECLINED), [], href);
  }
  assert.deepEqual(rules({ frameUrl: "https://shop.example/item/7" }, [], NO_LISTS, DECLINED), [], "the frame URL is no target");
  assert.deepEqual(rules({ href: "https://shop.example/item/7" }), [], "an empty list");
});
