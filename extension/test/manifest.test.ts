import assert from "node:assert/strict";
import { createHash, createPublicKey } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { EXT_DIR, readJson, REPO_DIR } from "./support.ts";

const BANNED_KEYS = ["web_accessible_resources", "externally_connectable", "content_scripts", "host_permissions"];
const M1_PERMISSIONS = ["debugger", "nativeMessaging", "tabs", "tabGroups", "sidePanel", "storage", "alarms"];

function bannedKeys(manifest: object) {
  return BANNED_KEYS.filter((key) => key in manifest);
}

function manifestPaths(manifest: any): string[] {
  return [manifest.background?.service_worker ?? "", manifest.side_panel?.default_path ?? ""];
}

function missingPaths(manifest: object, dir: string) {
  return manifestPaths(manifest).filter((path) => {
    if (path === "") return true;
    try {
      return !statSync(join(dir, path)).isFile();
    } catch {
      return true;
    }
  });
}

// extensionId is the formula of Chrome: the first 32 hex digits of the SHA-256 of
// the public key, with the digits 0 to f changed to the letters a to p.
function extensionId(keyB64: string) {
  const hex = createHash("sha256").update(Buffer.from(keyB64, "base64")).digest("hex");
  return [...hex.slice(0, 32)].map((c) => String.fromCharCode(97 + parseInt(c, 16))).join("");
}

// documentedId returns the ID from the single "Extension ID:" line of DEV_SETUP.
function documentedId(text: string) {
  const lines = text.split("\n").filter((line) => line.startsWith("Extension ID:"));
  if (lines.length !== 1) throw new Error(`want one "Extension ID:" line, got ${lines.length}`);
  const match = /^Extension ID: `([a-p]{32})`$/.exec(lines[0]);
  if (!match) throw new Error(`bad "Extension ID:" line: ${lines[0]}`);
  return match[1];
}

function parsePublicKey(keyB64: string) {
  return createPublicKey({ key: Buffer.from(keyB64, "base64"), format: "der", type: "spki" });
}

const manifest = () => readJson(join(EXT_DIR, "manifest.json"));
const packageJson = () => readJson(join(EXT_DIR, "package.json"));

function withDir(check: (dir: string) => void) {
  const dir = mkdtempSync(join(tmpdir(), "lba-manifest-"));
  try {
    check(dir);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

test("bannedKeys finds each banned key", () => {
  for (const key of BANNED_KEYS) {
    assert.deepEqual(bannedKeys({ name: "x", [key]: ["a"] }), [key]);
  }
});

test("bannedKeys counts an empty value as present", () => {
  assert.deepEqual(bannedKeys({ content_scripts: [] }), ["content_scripts"]);
});

test("bannedKeys is empty on a clean object", () => {
  assert.deepEqual(bannedKeys({ name: "x", permissions: ["tabs"] }), []);
});

test("manifest.json has no banned key", () => {
  assert.deepEqual(bannedKeys(manifest()), []);
});

test("manifest.json has the exact M1 permissions", () => {
  assert.deepEqual(manifest().permissions, M1_PERMISSIONS);
});

test("manifest.json fields match the contract", () => {
  const m = manifest();
  assert.equal(m.manifest_version, 3);
  assert.deepEqual(m.background, { service_worker: "dist/worker.js", type: "module" });
  assert.deepEqual(m.side_panel, { default_path: "panel.html" });
  assert.deepEqual(m.action, {});
  assert.equal(m.minimum_chrome_version, "125");
});

test("manifest version equals package version", () => {
  assert.equal(manifest().version, packageJson().version);
});

test("missingPaths reports a missing file", () => {
  withDir((dir) => {
    writeFileSync(join(dir, "panel.html"), "");
    const m = { background: { service_worker: "dist/worker.js" }, side_panel: { default_path: "panel.html" } };
    assert.deepEqual(missingPaths(m, dir), ["dist/worker.js"]);
  });
});

test("missingPaths rejects a directory and an empty path", () => {
  withDir((dir) => {
    mkdirSync(join(dir, "dist"));
    const m = { background: { service_worker: "dist" }, side_panel: { default_path: "" } };
    assert.deepEqual(missingPaths(m, dir), ["dist", ""]);
    assert.deepEqual(missingPaths({}, dir), ["", ""]);
  });
});

test("every path in manifest.json exists", () => {
  assert.deepEqual(missingPaths(manifest(), EXT_DIR), []);
});

test("extensionId matches a known vector", () => {
  assert.equal(extensionId(""), "odlameecjipmbmbejkplpemijjgpljce");
});

test("extensionId gives 32 letters a to p for the real key", () => {
  assert.match(extensionId(manifest().key), /^[a-p]{32}$/);
});

test("the manifest key is a 2048-bit RSA public key", () => {
  const key = parsePublicKey(manifest().key);
  assert.equal(key.asymmetricKeyType, "rsa");
  assert.equal(key.asymmetricKeyDetails?.modulusLength, 2048);
});

test("parsePublicKey rejects garbage and an empty key", () => {
  assert.throws(() => parsePublicKey("bm90IGEga2V5"));
  assert.throws(() => parsePublicKey(""));
});

test("documentedId reads one line", () => {
  const id = "a".repeat(32);
  assert.equal(documentedId(`# Title\n\nExtension ID: \`${id}\`\n\nMore text.\n`), id);
});

test("documentedId fails on no line, two lines, a wrong length, or uppercase", () => {
  const good = `Extension ID: \`${"a".repeat(32)}\``;
  assert.throws(() => documentedId("no such line"), /got 0/);
  assert.throws(() => documentedId(`${good}\n${good}`), /got 2/);
  assert.throws(() => documentedId(`Extension ID: \`${"a".repeat(31)}\``), /bad/);
  assert.throws(() => documentedId(`Extension ID: \`${"A".repeat(32)}\``), /bad/);
  assert.throws(() => documentedId(`Extension ID: \`${"q".repeat(32)}\``), /bad/);
});

test("DEV_SETUP records the ID the key gives", () => {
  const text = readFileSync(join(REPO_DIR, "docs", "DEV_SETUP.md"), "utf8");
  assert.equal(documentedId(text), extensionId(manifest().key));
});

test("package.json has the three pinned dev dependencies only", () => {
  const pkg = packageJson();
  assert.equal(pkg.dependencies, undefined);
  assert.equal(pkg.type, "module");
  assert.deepEqual(pkg.devDependencies, { "@types/chrome": "0.3.7", ajv: "8.20.0", typescript: "7.0.2" });
});
