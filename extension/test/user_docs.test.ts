// The user documents of docs/user/. The privacy statement is a public promise, so a new
// stored key must fail a test until docs/user/PRIVACY.md names it (#507).

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { STORAGE_KEYS } from "../dist/store.js";
import { REPO_DIR } from "./support.ts";

test("PRIVACY.md names each storage key", () => {
  const privacy = readFileSync(join(REPO_DIR, "docs", "user", "PRIVACY.md"), "utf8");
  const missing = Object.values(STORAGE_KEYS).filter((key) => !privacy.includes(`\`${key}\``));
  assert.deepEqual(missing, [], "docs/user/PRIVACY.md has no code span for these keys");
});
