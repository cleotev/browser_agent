// The user documents of docs/user/. The privacy statement is a public promise, so a new
// stored key must fail a test until docs/user/PRIVACY.md names it (#507).
// The guide names each control by its text, and a control text goes stale when a later
// issue changes the text in the extension. So a test reads the guide and the source in
// place, as the source scan of pages.test.ts does (#508).

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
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
