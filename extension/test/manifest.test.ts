import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { createHash, createPublicKey } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { EXT_DIR, readJson, REPO_DIR, withTempDir } from "./support.ts";

const BANNED_KEYS = ["web_accessible_resources", "externally_connectable", "content_scripts", "host_permissions"];
// M2.1 adds webNavigation for the new-tab rule (spec 17.3, New tabs, D45), and
// contextMenus for the toolbar menu item of Stop (spec 17.3, Stop, item 1). M2.2 adds
// notifications for the handover (D65, #254), then declarativeNetRequest for the session rules
// of the block lists (D45, #253), which need no host permission, then downloads for the hold
// of a download of an agent tab (D40, #260; R21), with the install warning "Manage your
// downloads". M4 adds clipboardRead and offscreen for the read of the clipboard, by the
// decision of the person of 2026-12-04 (#528): Chrome leaves navigator.clipboard.readText
// pending in a background agent window and shows its own prompt (INV J2, #400).
const PERMISSIONS = [
  "debugger",
  "nativeMessaging",
  "tabs",
  "tabGroups",
  "sidePanel",
  "storage",
  "alarms",
  "webNavigation",
  "contextMenus",
  "notifications",
  "declarativeNetRequest",
  "downloads",
  "clipboardRead",
  "offscreen",
];
// The icon of the handover notification (D65, #254). The `icons` key names the set of
// `extension/icons/` (spec 17.6, Extension package).
const NOTIFICATION_ICON = "icon128.png";
// The icon set of the Extensions page and the toolbar (plan AM27, #490), which
// extension/scripts/gen_icons.mjs draws.
const ICONS = { "16": "icons/icon16.png", "48": "icons/icon48.png", "128": "icons/icon128.png" };
const GEN_ICONS = join(EXT_DIR, "scripts", "gen_icons.mjs");
// The command of the kill switch (spec 17.3, Stop, item 1, D25).
const COMMANDS = {
  "stop-agent": {
    suggested_key: { default: "Alt+Shift+S", mac: "MacCtrl+Shift+S" },
    description: "Stop agent",
  },
};

function bannedKeys(manifest: object) {
  return BANNED_KEYS.filter((key) => key in manifest);
}

function manifestPaths(manifest: any): string[] {
  return [
    manifest.background?.service_worker ?? "",
    manifest.side_panel?.default_path ?? "",
    ...Object.values<string>(manifest.icons ?? {}),
  ];
}

// pngSize returns the width and the height of a PNG: the signature, then the IHDR chunk.
function pngSize(png: Buffer) {
  assert.deepEqual([...png.subarray(0, 8)], [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  assert.equal(png.subarray(12, 16).toString("latin1"), "IHDR");
  return [png.readUInt32BE(16), png.readUInt32BE(20)];
}

function missingPaths(manifest: object, dir: string) {
  return manifestPaths(manifest).filter((path) => !statSync(join(dir, path), { throwIfNoEntry: false })?.isFile());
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

const manifest = () => readJson(join(EXT_DIR, "manifest.json"));
const packageJson = () => readJson(join(EXT_DIR, "package.json"));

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

test("manifest.json has the exact M4 permissions, with clipboardRead and offscreen, and still no banned key", () => {
  assert.deepEqual(manifest().permissions, PERMISSIONS);
  assert.deepEqual(bannedKeys(manifest()), []);
  assert.deepEqual(manifest().icons, ICONS);
});

test("the icon of the notification is a 128 by 128 PNG beside the manifest", () => {
  assert.deepEqual(pngSize(readFileSync(join(EXT_DIR, NOTIFICATION_ICON))), [128, 128]);
});

// The set is not the sign of the handover notification, which stays icon128.png.
test("each icon of the icons key is a PNG of the size of its key, and none is the notification icon", () => {
  const notification = readFileSync(join(EXT_DIR, NOTIFICATION_ICON));
  for (const [size, path] of Object.entries(manifest().icons as Record<string, string>)) {
    const png = readFileSync(join(EXT_DIR, path));
    assert.deepEqual(pngSize(png), [Number(size), Number(size)], path);
    assert.equal(png.equals(notification), false, `${path} is the notification icon`);
  }
});

// So the files come from the script, or the person replaced them and changed this test in
// the same commit (plan AM27). Two runs, so the script writes no time and no other
// changing value.
test("gen_icons.mjs gives the committed icon files, two times", () => {
  withTempDir((dir) => {
    for (const run of [1, 2]) {
      const out = join(dir, `run${run}`);
      const done = spawnSync(process.execPath, [GEN_ICONS, out], { encoding: "utf8" });
      if (done.error) throw done.error;
      assert.equal(done.status, 0, done.stderr);
      const names = Object.values(ICONS).map((path) => path.slice("icons/".length));
      assert.deepEqual(readdirSync(out).sort(), names.sort());
      for (const name of names) {
        assert.ok(readFileSync(join(out, name)).equals(readFileSync(join(EXT_DIR, "icons", name))), `run ${run}: ${name}`);
      }
    }
  });
});

test("manifest.json has the stop-agent command with its suggested keys, and still no banned key", () => {
  const m = manifest();
  assert.deepEqual(m.commands, COMMANDS);
  assert.deepEqual(bannedKeys(m), []);
});

test("manifest.json fields match the contract", () => {
  const m = manifest();
  assert.equal(m.manifest_version, 3);
  assert.deepEqual(m.background, { service_worker: "dist/worker.js", type: "module" });
  assert.deepEqual(m.side_panel, { default_path: "panel.html" });
  assert.deepEqual(m.action, {});
  assert.equal(m.minimum_chrome_version, "125");
  // Row K7 of gate step INV of M5 ran this value (spec 17.6, "No connection of its own").
  // The gate tap reports through fetch, so each tap copy removes the key.
  assert.deepEqual(m.content_security_policy, {
    extension_pages: "script-src 'self'; object-src 'self'; connect-src 'none'",
  });
});

// The file VERSION is the one source (spec 17.6, S1). The stamp step of make build writes
// it into both files, so after a change of VERSION this fails until make build runs.
test("manifest version and package version equal the file VERSION", () => {
  const version = readFileSync(join(REPO_DIR, "VERSION"), "utf8").trim();
  assert.equal(manifest().version, version);
  assert.equal(packageJson().version, version);
});

test("missingPaths reports a missing file", () => {
  withTempDir((dir) => {
    writeFileSync(join(dir, "panel.html"), "");
    const m = { background: { service_worker: "dist/worker.js" }, side_panel: { default_path: "panel.html" } };
    assert.deepEqual(missingPaths(m, dir), ["dist/worker.js"]);
  });
});

test("missingPaths rejects a directory and an empty path", () => {
  withTempDir((dir) => {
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

test("the manifest key is a 2048-bit RSA public key", () => {
  const key = createPublicKey({ key: Buffer.from(manifest().key, "base64"), format: "der", type: "spki" });
  assert.equal(key.asymmetricKeyType, "rsa");
  assert.equal(key.asymmetricKeyDetails?.modulusLength, 2048);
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

// The support list tells the person the minimum Chrome version before the install (#505).
test("SUPPORT.md records the minimum Chrome version of the manifest", () => {
  const text = readFileSync(join(REPO_DIR, "docs", "user", "SUPPORT.md"), "utf8");
  const lines = [...text.matchAll(/^Minimum Chrome version: `(\d+)`$/gm)].map((match) => match[1]);
  assert.deepEqual(lines, [manifest().minimum_chrome_version]);
});

test("package.json has the three pinned dev dependencies only", () => {
  const pkg = packageJson();
  assert.equal(pkg.dependencies, undefined);
  assert.equal(pkg.type, "module");
  assert.deepEqual(pkg.devDependencies, { "@types/chrome": "0.3.7", ajv: "8.20.0", typescript: "7.0.2" });
});
