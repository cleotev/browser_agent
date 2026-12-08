// The user documents of docs/user/ (#508). The guide names each control by its text, and a
// control text goes stale when a later issue changes the text in the extension. So this test
// reads the guide and the source in place, as the source scan of pages.test.ts does.

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { EXT_DIR, REPO_DIR } from "./support.ts";

// The controls that docs/user/GUIDE.md names: the choices of the site prompt, the buttons of
// the other prompts, of the blocks "Sites", "Categories", and "Page scripts", of the alerts,
// of the stop area, and of the block "This browser".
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
  "Turn on",
  "Turn off",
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
