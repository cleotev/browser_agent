// The prompts of M2.2 (plan section 6, boards P, Q, R, and T): a render test for each
// state with the exact copy and the order of the children, and a press test for each
// button. A view is a pure function, so a test needs only the fake DOM.

import assert from "node:assert/strict";
import { test } from "node:test";
import {
  queueLine,
  renderDownloadPrompt,
  renderProtectedPrompt,
  renderSitePrompt,
  renderTabPicker,
} from "../dist/prompt_kinds_view.js";
import { cutText } from "../dist/view_parts.js";
import { FakeDocument, type FakeElement, find, findAll, shape, textsOf } from "./fake_dom.ts";

const CLAUDE = { client_name: "Claude Code", client_path: "/opt/homebrew/bin/claude" };
const HERMES = { client_name: "hermes", client_path: "/bin/hermes" };
const QWEN = { client_name: "qwen", client_path: "/usr/local/bin/qwen" };
const SITE_NOTE =
  "The agent can read this site and act on it in its own tabs. It asks again before a purchase, a sign-up, or a download.";
const SAVED_NOTE = "A saved answer holds for every client on this computer.";
const SITE_BUTTONS = ["Allow once", "Allow for this session", "Always allow", "Decline"];
const MARKUP = '<img src=x onerror="alert(1)">';
const OLD_ASK_EACH = "This tab asks before each action.";

// The values that the caller functions got, in order.
function recorder<T>() {
  const calls: T[] = [];
  return { calls, call: (value: T) => void calls.push(value) };
}

const noAnswer = { answer: () => assert.fail("no press") };

function site(view: object, queue: object | null = null, on: object = noAnswer) {
  return renderSitePrompt(new FakeDocument(), { ...CLAUDE, site: "example.com", ...view }, queue, on);
}

function protectedPrompt(view: object, queue: object | null = null, on: object = noAnswer) {
  const base = { ...CLAUDE, site: "shop.example", action: "click", rules: ["pattern"], source: "builtin" };
  return renderProtectedPrompt(new FakeDocument(), { ...base, ...view }, queue, on);
}

function download(view: object, queue: object | null = null, on: object = noAnswer) {
  const base = { client_name: "Claude Code", exited: false, host: "files.example", file_name: "report-2026.pdf" };
  return renderDownloadPrompt(new FakeDocument(), { ...base, ...view }, queue, on);
}

const TABS = [
  { tab_id: 11, title: "Inbox (3)", host: "mail.example" },
  { tab_id: 12, title: "Order 1042", host: "shop.example" },
  { tab_id: 13, title: "Quarterly report draft, version 12", host: "docs.example" },
];

// The picker is in the body of its document, because a radio finds its group there.
function picker(tabs: object[], queue: object | null = null, on: object = {}) {
  const doc = new FakeDocument();
  const handlers = { pick: () => assert.fail("no pick"), decline: () => assert.fail("no decline"), ...on };
  const block = renderTabPicker(doc, { ...CLAUDE, tabs }, queue, handlers);
  doc.body.append(block);
  return block;
}

test("cutText cuts at the code point count and adds an ellipsis", () => {
  assert.equal(cutText("abc", 3), "abc");
  assert.equal(cutText("abcd", 3), "abc…");
  assert.equal(cutText("", 3), "");
  // A code point outside the BMP counts as one, and a cut does not split it.
  assert.equal(cutText("😀😀😀", 2), "😀😀…");
  assert.equal(cutText("😀😀", 2), "😀😀");
});

test("the queue line reads Request 2 of 3 as a help line", () => {
  const line = queueLine(new FakeDocument(), { position: 2, count: 3 });
  assert.equal(line.tag, "p");
  assert.equal(line.className, "help");
  assert.equal(line.textContent, "Request 2 of 3");
});

test("each prompt puts the queue line first, and has none for null or for one open prompt", () => {
  const renders = [
    (queue: object | null) => site({}, queue),
    (queue: object | null) => protectedPrompt({}, queue),
    (queue: object | null) => download({}, queue),
    (queue: object | null) => picker(TABS, queue),
    (queue: object | null) => picker([], queue),
  ];
  for (const render of renders) {
    const first = render({ position: 2, count: 3 }).nodes[0] as FakeElement;
    assert.equal(first.className, "help");
    assert.equal(first.textContent, "Request 2 of 3");
    for (const queue of [null, { position: 1, count: 1 }]) {
      assert.equal(textsOf(render(queue)).some((text) => text.startsWith("Request ")), false);
    }
  }
});

test("P1 the site prompt of the panel has the copy and the children in order", () => {
  const block = site({}, { position: 1, count: 2 });
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["p.help", "p", "p.path", "p", "p", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Request 1 of 2",
    "Allow Claude Code to use example.com?",
    "/opt/homebrew/bin/claude",
    SITE_NOTE,
    SAVED_NOTE,
    ...SITE_BUTTONS,
  ]);
  assert.deepEqual(shape(block.nodes[5] as FakeElement), ["button", "button", "button", "button"]);
});

test("P2 the site prompt of the window has no queue line with one open prompt", () => {
  const block = site({});
  assert.deepEqual(shape(block), ["p", "p.path", "p", "p", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Allow Claude Code to use example.com?",
    "/opt/homebrew/bin/claude",
    SITE_NOTE,
    SAVED_NOTE,
    ...SITE_BUTTONS,
  ]);
});

test("P3 the site prompt of a frame names the frame site and the top site", () => {
  const block = site({ site: "pay.example", top_site: "shop.example" });
  assert.deepEqual(shape(block), ["p", "p.path", "p", "p", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Allow Claude Code to use pay.example in a frame of shop.example?",
    "/opt/homebrew/bin/claude",
    SITE_NOTE,
    SAVED_NOTE,
    ...SITE_BUTTONS,
  ]);
});

test("P a site prompt with two waiting clients names both and has two path lines, in order", () => {
  const block = site({ clients: [HERMES, CLAUDE] });
  assert.deepEqual(shape(block), ["p", "p.path", "p.path", "p", "p", "div.buttons"]);
  assert.deepEqual(textsOf(block).slice(0, 5), [
    "Allow hermes and Claude Code to use example.com?",
    "/bin/hermes",
    "/opt/homebrew/bin/claude",
    SITE_NOTE,
    SAVED_NOTE,
  ]);
});

test("P a site prompt with three waiting clients lists them with commas", () => {
  const block = site({ clients: [HERMES, CLAUDE, QWEN], top_site: "shop.example" });
  assert.deepEqual(textsOf(block).slice(0, 4), [
    "Allow hermes, Claude Code, and qwen to use example.com in a frame of shop.example?",
    "/bin/hermes",
    "/opt/homebrew/bin/claude",
    "/usr/local/bin/qwen",
  ]);
});

test("P a site prompt with one entry or no entry in clients is P1", () => {
  const p1 = textsOf(site({}));
  assert.deepEqual(textsOf(site({ clients: [CLAUDE] })), p1);
  assert.deepEqual(textsOf(site({ clients: [] })), p1);
});

test("P each button of the site prompt gives its value one time", () => {
  const values = ["once", "session", "always", "decline"];
  SITE_BUTTONS.forEach((text, index) => {
    const { calls, call } = recorder<string>();
    find(site({}, null, { answer: call }), "button", text)!.click();
    assert.deepEqual(calls, [values[index]]);
  });
});

test("Q1 a click with two rules has the copy and the children in order", () => {
  const block = protectedPrompt({ name: "Buy now", rules: ["pattern", "r_form"] }, { position: 2, count: 3 });
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["p.help", "p", "p.path", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Request 2 of 3",
    'Claude Code wants to click "Buy now" on shop.example.',
    "/opt/homebrew/bin/claude",
    "The name is a purchase or sign-up word.",
    "The form asks for a new password or for card data.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
  assert.deepEqual(shape(block.nodes[3] as FakeElement), ["li", "li"]);
});

test("Q the first text has a form for each action, with and with no name", () => {
  const text = (view: object) => textsOf(protectedPrompt(view))[0];
  assert.equal(text({ action: "type", name: "Amount" }), 'Claude Code wants to type into "Amount" on shop.example.');
  assert.equal(text({ action: "select", name: "Plan" }), 'Claude Code wants to select "Plan" on shop.example.');
  assert.equal(text({ action: "click" }), "Claude Code wants to click on shop.example.");
  assert.equal(text({ action: "type" }), "Claude Code wants to type on shop.example.");
  assert.equal(text({ action: "hover", name: "" }), "Claude Code wants to hover on shop.example.");
  assert.equal(
    text({ action: "navigate", target: "shop.example/checkout" }),
    "Claude Code wants to open shop.example/checkout.",
  );
  assert.equal(
    text({ action: "tab_open", target: "shop.example/signup" }),
    "Claude Code wants to open shop.example/signup.",
  );
  assert.equal(text({ action: "clipboard_read" }), "Claude Code wants to read the clipboard on shop.example.");
  assert.equal(
    text({ action: "file_upload", file_name: "note.txt" }),
    "Claude Code wants to upload note.txt to shop.example.",
  );
  // The protected step on the control of a file_upload has no file_name: a click (#404).
  assert.equal(text({ action: "file_upload", name: "Delete file" }), 'Claude Code wants to click "Delete file" on shop.example.');
});

test("Q each rule has its reason line, and each source its source line", () => {
  const REASONS = {
    pattern: "The name is a purchase or sign-up word.",
    sticky: "This control had a purchase or sign-up name before the page changed it.",
    r_form: "The form asks for a new password or for card data.",
    r_url: "The address of the page is a sign-up or checkout page.",
    target_path: "The target is a sign-up or checkout address.",
    no_focus: "LBA cannot see which control gets the key.",
    clipboard_read: "The clipboard can hold data from outside the browser.",
    file_upload: "The file leaves this computer.",
  };
  for (const [rule, reason] of Object.entries(REASONS)) {
    const items = findAll(protectedPrompt({ rules: [rule] }), "li");
    assert.deepEqual(items.map((item) => item.textContent), [reason], rule);
  }
  const SOURCES = {
    builtin: "Source: built-in rule",
    user: "Source: your rule",
    organization: "Source: rule of your organization",
  };
  for (const [source, line] of Object.entries(SOURCES)) {
    const block = protectedPrompt({ source });
    const help = block.nodes[3] as FakeElement;
    assert.equal(help.className, "help");
    assert.equal(help.textContent, line);
  }
});

test("Q a view with three rules has three reason lines in the order of rules", () => {
  const items = findAll(protectedPrompt({ key: "Enter", name: "Place order", rules: ["pattern", "r_url", "sticky"] }), "li");
  assert.deepEqual(items.map((item) => item.textContent), [
    "The name is a purchase or sign-up word.",
    "The address of the page is a sign-up or checkout page.",
    "This control had a purchase or sign-up name before the page changed it.",
  ]);
});

test("Q2 a target that was declined before has the warning line and no list line for it", () => {
  const block = protectedPrompt({
    action: "navigate",
    target: "shop.example/checkout",
    rules: ["declined_target", "target_path"],
  });
  assert.deepEqual(shape(block), ["p", "p.path", "div.warn", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Claude Code wants to open shop.example/checkout.",
    "/opt/homebrew/bin/claude",
    "You declined this before.",
    "The target is a sign-up or checkout address.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
  const warning = block.nodes[2] as FakeElement;
  assert.deepEqual(shape(warning), ["svg", "span"]);
  const icon = warning.nodes[0] as FakeElement;
  assert.equal(icon.namespaceURI, "http://www.w3.org/2000/svg");
  assert.deepEqual(
    ["aria-hidden", "width", "height"].map((name) => icon.getAttribute(name)),
    ["true", "16", "16"],
  );
  assert.equal(findAll(block, "li").length, 1);
});

test("Q2 a view with only declined_target has the warning line and no list", () => {
  const block = protectedPrompt({ action: "navigate", target: "shop.example/cart", rules: ["declined_target"] });
  assert.deepEqual(shape(block), ["p", "p.path", "div.warn", "p.help", "div.buttons"]);
});

test("Q no view without declined_target has the warning line", () => {
  assert.equal(shape(protectedPrompt({ name: "Buy now" })).includes("div.warn"), false);
});

test("Q3 the ask_each line of a category names the category and the block Categories", () => {
  const block = protectedPrompt({
    site: "mybank.example",
    action: "type",
    name: "Amount",
    rules: ["ask_each"],
    source: "organization",
    ask_each_reason: "financial",
  });
  assert.deepEqual(shape(block), ["p", "p.path", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    'Claude Code wants to type into "Amount" on mybank.example.',
    "/opt/homebrew/bin/claude",
    "This site is in the category Financial services. You can change this under Categories in the side panel.",
    "Source: rule of your organization",
    "Allow",
    "Decline",
  ]);
  const line = (reason: string) =>
    findAll(protectedPrompt({ rules: ["ask_each"], ask_each_reason: reason }), "li").map((item) => item.textContent);
  assert.deepEqual(line("adult"), [
    "This site is in the category Adult content. You can change this under Categories in the side panel.",
  ]);
  assert.deepEqual(line("piracy"), [
    "This site is in the category Pirated content. You can change this under Categories in the side panel.",
  ]);
});

test("Q3 the ask_each line of the detector names Clear in the alert", () => {
  const block = protectedPrompt({ action: "type", name: "Amount", rules: ["ask_each"], ask_each_reason: "injection" });
  assert.deepEqual(findAll(block, "li").map((item) => item.textContent), [
    "A page in this tab may hold instructions for the agent. Click Clear in the alert to end that.",
  ]);
});

test("Q3 a scroll with no name has the form with no name and the one line of ask_each", () => {
  const block = protectedPrompt({ action: "scroll", rules: ["ask_each"], ask_each_reason: "injection" });
  assert.equal(textsOf(block)[0], "Claude Code wants to scroll on shop.example.");
  assert.equal(findAll(block, "li").length, 1);
});

test("Q no state shows the old ask_each line", () => {
  const views = [
    { rules: ["ask_each"], ask_each_reason: "financial" },
    { rules: ["ask_each"], ask_each_reason: "injection" },
    { rules: ["ask_each"] },
    { rules: ["pattern", "ask_each"], ask_each_reason: "adult" },
  ];
  for (const view of views) assert.equal(textsOf(protectedPrompt(view)).includes(OLD_ASK_EACH), false);
});

test("Q4 a key press has the form with the name and the form with no focused node", () => {
  const named = protectedPrompt({ action: "key", key: "Enter", name: "Place order", source: "user" });
  assert.deepEqual(shape(named), ["p", "p.path", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(named), [
    'Claude Code wants to press Enter on "Place order" on shop.example.',
    "/opt/homebrew/bin/claude",
    "The name is a purchase or sign-up word.",
    "Source: your rule",
    "Allow",
    "Decline",
  ]);
  const bare = protectedPrompt({ action: "key", key: "Enter", rules: ["no_focus"] });
  assert.deepEqual(textsOf(bare), [
    "Claude Code wants to press Enter on shop.example.",
    "/opt/homebrew/bin/claude",
    "LBA cannot see which control gets the key.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
});

// Q6 (#416; spec 17.5, clipboard, item 2): the prompt of a clipboard read names no text of the
// clipboard, because the read runs only after the allow.
test("Q6 a clipboard_read view reads <client> wants to read the clipboard on <site>., the reason line, Source: built-in rule, and the buttons Allow and Decline", () => {
  const block = protectedPrompt({ action: "clipboard_read", rules: ["clipboard_read"] });
  assert.deepEqual(shape(block), ["p", "p.path", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Claude Code wants to read the clipboard on shop.example.",
    "/opt/homebrew/bin/claude",
    "The clipboard can hold data from outside the browser.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
});

// Q7 (#419; spec 17.5, clipboard and the chords, item 4; AM16): the paste chord is the key press of
// Q4 with the key text of the chord and the reason of clipboard_read.
test('Q7 a paste chord view reads <client> wants to press Meta+V on "Notes" on <site>., the clipboard reason, Source: built-in rule, and Allow and Decline, and with no name it reads <client> wants to press Meta+V on <site>.', () => {
  const named = protectedPrompt({ action: "key", key: "Meta+V", name: "Notes", rules: ["clipboard_read"] });
  assert.deepEqual(shape(named), ["p", "p.path", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(named), [
    'Claude Code wants to press Meta+V on "Notes" on shop.example.',
    "/opt/homebrew/bin/claude",
    "The clipboard can hold data from outside the browser.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
  const bare = protectedPrompt({ action: "key", key: "Meta+V", rules: ["clipboard_read"] });
  assert.deepEqual(textsOf(bare), [
    "Claude Code wants to press Meta+V on shop.example.",
    "/opt/homebrew/bin/claude",
    "The clipboard can hold data from outside the browser.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
});

// Q5 (#404; spec 17.5, Copy, item 3): the prompt of a file_upload names the file with no quotes,
// and its file line "<shown> · <size>" comes right after the client path line, with the class
// cut-start, so a long line loses its start and keeps the file name and the size in view.
const UPLOAD = {
  client_name: "gate-alpha",
  client_path: "/usr/local/bin/gate-alpha",
  site: "127.0.0.1:8765",
  action: "file_upload",
  file_name: "note.txt",
  file_line: "~/browser_agent/test/pages/m4/files/note.txt · 26 bytes",
  rules: ["file_upload"],
  source: "builtin",
};

test("Q5 a file_upload prompt has the copy, the file line after the client path with the classes path and cut-start, a bdi and a title, and the children in order", () => {
  const block = protectedPrompt(UPLOAD);
  assert.deepEqual(shape(block), ["p", "p.path", "p.path cut-start", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "gate-alpha wants to upload note.txt to 127.0.0.1:8765.",
    "/usr/local/bin/gate-alpha",
    "~/browser_agent/test/pages/m4/files/note.txt · 26 bytes",
    "The file leaves this computer.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
  const line = block.nodes[2] as FakeElement;
  assert.equal(line.getAttribute("title"), UPLOAD.file_line, "the title holds the full line");
  assert.deepEqual(shape(line), ["bdi"]);
  assert.deepEqual(textsOf(line), [UPLOAD.file_line]);
});

test("Q5 with a queue has the queue line first, and with ask_each of a tab mode the reason of the mode, then the file reason", () => {
  const queued = protectedPrompt(UPLOAD, { position: 1, count: 2 });
  assert.deepEqual(shape(queued), ["p.help", "p", "p.path", "p.path cut-start", "ul", "p.help", "div.buttons"]);
  assert.equal(textsOf(queued)[0], "Request 1 of 2");
  // The rules of a prompt come in the order of PROMPT_RULES, so ask_each is first.
  const moded = protectedPrompt({ ...UPLOAD, rules: ["ask_each", "file_upload"], ask_each_reason: "injection" });
  assert.deepEqual(shape(moded), ["p", "p.path", "p.path cut-start", "ul", "p.help", "div.buttons"]);
  assert.deepEqual(findAll(moded, "li").map((item) => item.textContent), [
    "A page in this tab may hold instructions for the agent. Click Clear in the alert to end that.",
    "The file leaves this computer.",
  ]);
});

test("Q5 a long file name is cut at 80 code points with an ellipsis in the action text, the file line shows as it is, and the prompt has no warning line", () => {
  const long = `${"a".repeat(81)}.txt`;
  const line = `~/Documents/${long} · 3.1 KB`;
  const block = protectedPrompt({ ...UPLOAD, file_name: long, file_line: line });
  assert.equal(textsOf(block)[0], `gate-alpha wants to upload ${"a".repeat(80)}… to 127.0.0.1:8765.`);
  assert.equal(textsOf(block)[2], line, "the class cut-start cuts the line, not the view");
  assert.equal(shape(block).includes("div.warn"), false);
});

test("Q each button of the protected action prompt gives its value one time", () => {
  for (const [text, value] of [["Allow", "allow"], ["Decline", "decline"]]) {
    const { calls, call } = recorder<string>();
    find(protectedPrompt({ name: "Buy now" }, null, { answer: call }), "button", text)!.click();
    assert.deepEqual(calls, [value]);
  }
});

test("R1 the download prompt of the panel has the copy and the children in order", () => {
  const block = download({}, { position: 1, count: 2 });
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["p.help", "p", "p.path", "p", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Request 1 of 2",
    "A tab of Claude Code started a download from files.example.",
    "report-2026.pdf",
    "The download is paused. A decline removes it.",
    "Allow download",
    "Decline",
  ]);
});

test("R2 the download prompt after the client exited marks the client", () => {
  const block = download({ exited: true });
  assert.deepEqual(shape(block), ["p", "p.path", "p", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "A tab of Claude Code (exited) started a download from files.example.",
    "report-2026.pdf",
    "The download is paused. A decline removes it.",
    "Allow download",
    "Decline",
  ]);
});

test("R each button of the download prompt gives its value one time", () => {
  for (const [text, value] of [["Allow download", "allow"], ["Decline", "decline"]]) {
    const { calls, call } = recorder<string>();
    find(download({}, null, { answer: call }), "button", text)!.click();
    assert.deepEqual(calls, [value]);
  }
});

test("T1 the tab picker with three tabs has the copy, one radio group, and a disabled Add tab", () => {
  const block = picker(TABS, { position: 1, count: 2 });
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["p.help", "p", "p.path", "fieldset", "p.help", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Request 1 of 2",
    "Claude Code asks for one of your tabs.",
    "/opt/homebrew/bin/claude",
    "Your tabs",
    "Inbox (3) · mail.example",
    "Order 1042 · shop.example",
    "Quarterly report draft, version 12 · docs.example",
    "The agent sees only the tab that you pick. The tab joins the group of the agent.",
    "Add tab",
    "Decline",
  ]);
  const fieldset = block.nodes[3] as FakeElement;
  assert.deepEqual(shape(fieldset), ["legend", "label", "label", "label"]);
  for (const row of findAll(fieldset, "label")) assert.deepEqual(shape(row), ["input", "span"]);
  const radios = findAll(block, "input");
  assert.deepEqual(radios.map(({ type }) => type), ["radio", "radio", "radio"]);
  assert.equal(new Set(radios.map(({ name }) => name)).size, 1);
  assert.notEqual(radios[0].name, "");
  assert.deepEqual(radios.map(({ checked }) => checked), [false, false, false]);
  assert.equal(find(block, "button", "Add tab")!.disabled, true);
  assert.equal(find(block, "button", "Decline")!.disabled, false);
});

test("T1 a press of Add tab with no checked radio calls nothing", () => {
  const { calls, call } = recorder<number>();
  const block = picker(TABS, null, { pick: call });
  const add = find(block, "button", "Add tab")!;
  add.click();
  // The listener itself calls nothing with no pick, even if the control took the press.
  add.fire("click");
  assert.deepEqual(calls, []);
});

test("T2 the tab picker with no tab has only Decline, no fieldset, and no help line", () => {
  const block = picker([], null);
  assert.deepEqual(shape(block), ["p", "p.path", "p", "div.buttons"]);
  assert.deepEqual(textsOf(block), [
    "Claude Code asks for one of your tabs.",
    "/opt/homebrew/bin/claude",
    "You have no tab that the agent can use.",
    "Decline",
  ]);
  assert.equal(findAll(block, "button").length, 1);
});

test("T3 a checked radio makes Add tab active, and its press gives the tab id of that radio", () => {
  const { calls, call } = recorder<number>();
  const block = picker(TABS, null, { pick: call });
  const add = find(block, "button", "Add tab")!;
  const radios = findAll(block, "input");

  radios[1].click();
  assert.equal(add.disabled, false);
  assert.deepEqual(radios.map(({ checked }) => checked), [false, true, false]);
  add.click();
  assert.deepEqual(calls, [12]);

  // A click on the row of another tab moves the pick.
  findAll(block, "label")[2].click();
  assert.deepEqual(radios.map(({ checked }) => checked), [false, false, true]);
  add.click();
  assert.deepEqual(calls, [12, 13]);
});

test("T Decline calls decline one time in each state, and never pick", () => {
  for (const tabs of [TABS, []]) {
    const { calls, call } = recorder<string>();
    const block = picker(tabs, null, { decline: () => call("decline") });
    find(block, "button", "Decline")!.click();
    assert.deepEqual(calls, ["decline"]);
  }
  const { calls, call } = recorder<string>();
  const block = picker(TABS, null, { decline: () => call("decline") });
  findAll(block, "input")[0].click();
  find(block, "button", "Decline")!.click();
  assert.deepEqual(calls, ["decline"]);
});

test("a name, a title, and a file name of 100 characters show as 80 and an ellipsis", () => {
  const long = "n".repeat(100);
  const cut = `${"n".repeat(80)}…`;
  assert.equal(
    textsOf(protectedPrompt({ name: long }))[0],
    `Claude Code wants to click "${cut}" on shop.example.`,
  );
  assert.equal(textsOf(download({ file_name: long }))[1], cut);
  const row = find(picker([{ tab_id: 1, title: long, host: "a.example" }]), "span", `${cut} · a.example`);
  assert.notEqual(row, undefined);
  // A text of 80 characters is not cut.
  assert.equal(textsOf(download({ file_name: "n".repeat(80) }))[1], "n".repeat(80));
});

test("markup in a name, a title, or a file name shows as text", () => {
  const named = protectedPrompt({ name: MARKUP });
  assert.equal(textsOf(named)[0], `Claude Code wants to click "${MARKUP}" on shop.example.`);
  const file = download({ file_name: MARKUP });
  assert.equal(textsOf(file)[1], MARKUP);
  const tabs = picker([{ tab_id: 1, title: MARKUP, host: "a.example" }]);
  assert.notEqual(find(tabs, "span", `${MARKUP} · a.example`), undefined);
  for (const block of [named, file, tabs]) {
    assert.deepEqual(findAll(block, "img"), []);
    assert.deepEqual(findAll(block, "script"), []);
  }
});
