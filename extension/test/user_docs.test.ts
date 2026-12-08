// The user documents of docs/user/. The privacy statement is a public promise, so a new
// stored key must fail a test until docs/user/PRIVACY.md names it (#507).
// The guide names each control by its text, and a control text goes stale when a later
// issue changes the text in the extension. So a test reads the guide and the source in
// place, as the source scan of pages.test.ts does (#508).
// The link "Open the fault guide" opens docs/user/FAULTS.md at an anchor that GitHub makes
// from the text of a heading, so a changed heading breaks the link with no sign (#506).

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { FAULT_ANCHORS } from "../dist/program_view.js";
import { STORAGE_KEYS } from "../dist/store.js";
import { EXT_DIR, REPO_DIR } from "./support.ts";

test("PRIVACY.md names each storage key", () => {
  const privacy = readFileSync(join(REPO_DIR, "docs", "user", "PRIVACY.md"), "utf8");
  const missing = Object.values(STORAGE_KEYS).filter((key) => !privacy.includes(`\`${key}\``));
  assert.deepEqual(missing, [], "docs/user/PRIVACY.md has no code span for these keys");
});

// The controls that docs/user/GUIDE.md names: the choices of the site prompt, the buttons of
// the other prompts, of the blocks "Sites", "Categories", and "Page scripts", of the alerts,
// of the stop area, of the block "This browser", and of the block "LBA program" with its link.
const CONTROLS = [
  "Allow once",
  "Allow for this session",
  "Always allow",
  "Decline",
  "Allow",
  "Allow download",
  "Add tab",
  "Remove",
  "Ask again",
  "Done",
  "Clear",
  "Stop agent",
  "Resume agent",
  "Pick a profile",
  "Change",
  "Save",
  "Cancel",
  "Turn on",
  "Turn off",
  "Try again",
  "Open the fault guide",
];

// The text of each .ts file below src, with each line cut at its first //: a comment that
// names a control must not stand in for the string of the control. The cut also drops the
// rest of a line whose string holds //, which can only make the test fail, not pass.
function sources(): string[] {
  const src = join(EXT_DIR, "src");
  const names = readdirSync(src, { recursive: true }) as string[];
  const code = (text: string): string => text.split("\n").map((line) => line.split("//", 1)[0]).join("\n");
  return names.filter((name) => name.endsWith(".ts")).map((name) => code(readFileSync(join(src, name), "utf8")));
}

// The search has the closing mark, so "Allow once" does not stand in for "Allow".
test("GUIDE.md names the controls by their texts", () => {
  const guide = readFileSync(join(REPO_DIR, "docs", "user", "GUIDE.md"), "utf8");
  const texts = sources();
  const faults: string[] = [];
  for (const control of CONTROLS) {
    const quoted = `"${control}"`;
    if (!guide.includes(quoted)) faults.push(`docs/user/GUIDE.md has no ${quoted} in double quotation marks`);
    if (!texts.some((text) => text.includes(quoted))) faults.push(`no file of extension/src has the string ${quoted}`);
  }
  assert.deepEqual(faults, []);
});

// The six anchors of the fault guide that the panel links: the states H1, H2, H3, V1, V2,
// and B9 (#486, #485, #497). Each is the GitHub anchor of the reason text of its state.
// They are fixed addresses: an installed panel opens the guide on main, so a heading renamed
// together with FAULT_ANCHORS must still fail here (#506, step 3).
const PANEL_ANCHORS = [
  "chrome-cannot-find-the-lba-program",
  "the-lba-program-does-not-accept-this-extension",
  "the-lba-program-stopped",
  "the-lba-program-is-older-than-this-extension",
  "this-extension-is-older-than-the-lba-program",
  "macos-does-not-let-lba-read-the-profile-list",
];

// The anchor of each heading of a Markdown text, as GitHub makes it: the text in lower case,
// with each character that is no letter, digit, space, hyphen, or underscore removed, and
// each space as a hyphen. A repeated anchor gets -1, -2, and so on. A line in a fenced code
// block is no heading.
function githubAnchors(markdown: string): string[] {
  const anchors: string[] = [];
  const seen = new Map<string, number>();
  let fence = false;
  for (const line of markdown.split("\n")) {
    if (/^\s*(```|~~~)/.test(line)) fence = !fence;
    const heading = fence ? null : /^#{1,6}\s+(.*?)(?:\s+#+)?\s*$/.exec(line);
    if (heading === null) continue;
    const base = heading[1].toLowerCase().replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, "").replace(/ /g, "-");
    const count = seen.get(base) ?? 0;
    seen.set(base, count + 1);
    anchors.push(count === 0 ? base : `${base}-${count}`);
  }
  return anchors;
}

test("each fault guide link of the panel opens a heading of FAULTS.md", () => {
  assert.deepEqual(Object.values(FAULT_ANCHORS).sort(), [...PANEL_ANCHORS].sort());
  const guide = readFileSync(join(REPO_DIR, "docs", "user", "FAULTS.md"), "utf8");
  const anchors = new Set(githubAnchors(guide));
  const missing = Object.entries(FAULT_ANCHORS)
    .filter(([, anchor]) => !anchors.has(anchor))
    .map(([state, anchor]) => `${state}: #${anchor}`);
  assert.deepEqual(missing, [], "docs/user/FAULTS.md has no heading with the anchor of these panel states");
});
