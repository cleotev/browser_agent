// The stamp step of the release version (spec 17.6, S1; #484). The file VERSION in the
// repository root is the source, and make build gives its one line to this script.
// Usage:
//   node extension/scripts/set_version.mjs <version>
//   node extension/scripts/set_version.mjs --check <version>
// It puts <version> in each place that holds a copy:
//   - the top "version" of extension/manifest.json and of extension/package.json;
//   - the two "version" values of extension/package-lock.json (the top one and the one
//     of packages[""]);
//   - the line `var Release = "<version>"` of internal/version/version.go;
//   - the line LBA_VERSION= of install.sh, which gets the version in double quotes (as
//     test/gate/archive.sh writes the gate copies; #489).
// Each place must match exactly one time: none or two is an error.
// The files are found from this file and not from the working folder. It changes only
// the value, as text, so each file keeps its indent and its key order. It writes a file
// only when the value differs: package.json and package-lock.json are the inputs of the
// install stamp of the Makefile, and a new file time would start npm ci again. With
// --check it writes nothing, names each file that differs, and exits 1 if one differs.

import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const USAGE = "usage: node extension/scripts/set_version.mjs [--check] <version>";
const ROOT = new URL("../../", import.meta.url);
// MAJOR.MINOR.PATCH with no leading zero. Chrome refuses a manifest version with a part
// above 65535.
const VERSION = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const MAX_PART = 65535;

// The top "version" of a JSON file with an indent of two spaces.
const TOP = /^(  "version": ")([^"\n]*)(")/m;
// The "version" of the entry "" of "packages" in package-lock.json. Each other entry has
// its "version" at the same indent, so the match starts at the line of the entry.
const LOCK_ROOT = /^(    "": \{\n(?:      [^\n]*\n)*?      "version": ")([^"\n]*)(")/m;
const GO_RELEASE = /^(var Release = ")([^"\n]*)(")$/m;
// Each line that starts with LBA_VERSION=, with quotes or not, so a second line of
// another form also counts. The value is the rest of the line, and the third group is
// empty: the file option quote puts the version in double quotes.
const SH_VERSION = /^(LBA_VERSION=)(.*)()$/m;

// Each file with its places. read gives the values of the same places from the parsed
// JSON, so a place that the pattern found in a wrong part of the file fails the run.
const FILES = [
  { path: "extension/manifest.json", places: [TOP], read: (j) => [j.version] },
  { path: "extension/package.json", places: [TOP], read: (j) => [j.version] },
  {
    path: "extension/package-lock.json",
    places: [TOP, LOCK_ROOT],
    read: (j) => [j.version, j.packages?.[""]?.version],
  },
  { path: "internal/version/version.go", places: [GO_RELEASE] },
  { path: "install.sh", places: [SH_VERSION], quote: true },
];

function fail(reason) {
  console.error(`set_version: ${reason}`);
  process.exit(1);
}

// The text of a file with the version in each place. replace changes only the first
// match, so a place that matches two times is an error and not a half stamp.
function stamped(file, text, version) {
  const value = file.quote ? `"${version}"` : version;
  let out = text;
  for (const place of file.places) {
    const count = (out.match(new RegExp(place.source, place.flags + "g")) ?? []).length;
    if (count !== 1) {
      fail(`${file.path} has ${count} version lines of the form ${place}, want 1`);
    }
    out = out.replace(place, (_all, before, _old, after) => before + value + after);
  }
  if (file.read) {
    let values;
    try {
      values = file.read(JSON.parse(out));
    } catch (e) {
      fail(`${file.path} is no JSON: ${e.message}`);
    }
    if (values.some((v) => v !== version)) {
      fail(`${file.path} has a version line that is not the one of its top object`);
    }
  }
  return out;
}

const args = process.argv.slice(2);
const check = args[0] === "--check";
if (check) {
  args.shift();
}
if (args.length !== 1) {
  fail(USAGE);
}
const version = args[0];
const parts = VERSION.exec(version);
if (!parts || parts.slice(1).some((p) => Number(p) > MAX_PART)) {
  fail(`"${version}" is not MAJOR.MINOR.PATCH, each part a number from 0 to ${MAX_PART} with no leading zero`);
}

// Each file is read and checked before the first write, so a bad file changes none.
const changes = [];
for (const file of FILES) {
  const url = new URL(file.path, ROOT);
  let text;
  try {
    text = readFileSync(url, "utf8");
  } catch (e) {
    fail(`cannot read ${fileURLToPath(url)}: ${e.message}`);
  }
  const out = stamped(file, text, version);
  if (out !== text) {
    changes.push({ file, url, out });
  }
}
for (const { file, url, out } of changes) {
  if (check) {
    console.error(`set_version: ${file.path} does not hold ${version}`);
  } else {
    writeFileSync(url, out);
  }
}
process.exit(check && changes.length > 0 ? 1 : 0);
