import assert from "node:assert/strict";
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import {
  CONTROL_NAMES,
  DETACH_REASONS,
  ERROR_CODES,
  ERROR_SOURCES,
  EVENT_NAMES,
  PROTOCOL_VERSION,
} from "../dist/proto.js";
import {
  EXT_DIR,
  FIXTURE_BUCKETS,
  FIXTURES_DIR,
  fixtureRule,
  fixtureVerdict,
  formConsts,
  loadValidators,
  MCP_RESULT,
  MESSAGES,
  readJson,
  REPO_DIR,
  sameSet,
  SCHEMA_DIR,
  schemaEnum,
  walkFixtures,
  withTempDir,
} from "./support.ts";

function withTree(files: string[], check: (root: string) => void) {
  withTempDir((root) => {
    for (const rel of files) {
      mkdirSync(dirname(join(root, rel)), { recursive: true });
      writeFileSync(join(root, rel), "{}");
    }
    check(root);
  });
}

test("fixtureRule routes each bucket", () => {
  const rows = [
    ["valid/a.json", "valid", MESSAGES, "", true],
    ["invalid/a.json", "invalid", MESSAGES, "", false],
    ["valid/mcp/a.json", "valid/mcp", MCP_RESULT, "", true],
    ["invalid/mcp/a.json", "invalid/mcp", MCP_RESULT, "", false],
    ["valid/results/navigate.json", "valid/results", MESSAGES, "result_navigate", true],
  ] as const;
  for (const [rel, bucket, schema, def, valid] of rows) {
    assert.deepEqual(fixtureRule(rel), { rel, bucket, schema, def, valid });
  }
});

test("fixtureRule rejects a path with no rule", () => {
  for (const rel of ["valid/x.txt", "other/x.json", "invalid/results/x.json", "valid/mcp/sub/x.json"]) {
    assert.throws(() => fixtureRule(rel), /no rule/, rel);
  }
});

test("walkFixtures skips dot names and reports unknown paths", () => {
  const files = [".DS_Store", ".hidden/x.json", "valid/.DS_Store", "valid/ok.json", "notes.txt", "weird/a.json"];
  withTree(files, (root) => {
    const { cases, errors } = walkFixtures(root);
    assert.deepEqual(cases.map((c) => c.rel), ["valid/ok.json"]);
    assert.equal(errors.length, 2);
    assert.match(errors[0].message, /notes\.txt/);
    assert.match(errors[1].message, /weird\/a\.json/);
  });
});

test("walkFixtures on an empty folder finds nothing", () => {
  withTree([], (root) => assert.deepEqual(walkFixtures(root), { cases: [], errors: [] }));
});

test("every fixture in schema/ is valid or invalid as named", async (t) => {
  const { cases, errors } = walkFixtures(FIXTURES_DIR);
  assert.deepEqual(errors, []);
  assert.ok(cases.length > 0, "no fixtures found");
  const { validatorFor } = loadValidators();
  for (const c of cases) {
    await t.test(c.rel, () => {
      const raw = readFileSync(join(FIXTURES_DIR, c.rel), "utf8");
      assert.equal(fixtureVerdict(validatorFor(c), raw, c.valid), null);
    });
  }
});

test("every bucket has a fixture", () => {
  const { cases } = walkFixtures(FIXTURES_DIR);
  for (const bucket of FIXTURE_BUCKETS) {
    assert.ok(cases.some((c) => c.bucket === bucket), `bucket ${bucket} is empty`);
  }
});

test("fixtureVerdict reports a valid fixture that fails", () => {
  const validate = Object.assign(() => false, { errors: [{ message: "bad field" }] });
  assert.match(fixtureVerdict(validate, "{}", true) ?? "", /want pass: .*bad field/);
});

test("fixtureVerdict reports an invalid fixture that passes", () => {
  assert.match(fixtureVerdict(() => true, "{}", false) ?? "", /want a validation failure/);
});

test("malformed JSON cannot pass as an invalid fixture", () => {
  assert.throws(() => fixtureVerdict(() => false, "{not json", false), SyntaxError);
});

test("a results fixture with no def fails", () => {
  const { validatorFor } = loadValidators();
  assert.throws(() => validatorFor(fixtureRule("valid/results/nope.json")), /no schema at .*result_nope/);
});

test("schema files are read in place", () => {
  assert.equal(SCHEMA_DIR, join(REPO_DIR, "schema"));
  assert.ok(existsSync(join(SCHEMA_DIR, MESSAGES)));
  // node_modules stays out of the walk, because proto_types.test.ts makes and
  // removes folders there at the same time, and a recursive read fails on those.
  const top = readdirSync(EXT_DIR, { withFileTypes: true }).filter((e) => e.name !== "node_modules");
  const entries = top.flatMap((e) =>
    e.isDirectory() ? readdirSync(join(EXT_DIR, e.name), { recursive: true, encoding: "utf8" }) : [e.name],
  );
  assert.deepEqual(entries.filter((p) => p.endsWith(".schema.json")), []);
  assert.equal(existsSync(join(EXT_DIR, "schema")), false);
});

test("ERROR_CODES equals the schema enum in order", () => {
  assert.deepEqual([...ERROR_CODES], schemaEnum("error_code"));
});

test("ERROR_SOURCES equals the schema enum in order", () => {
  assert.deepEqual([...ERROR_SOURCES], schemaEnum("error_source"));
});

test("DETACH_REASONS equals the schema enum", () => {
  sameSet("detach reasons", schemaEnum("detach_reason"), DETACH_REASONS);
});

test("EVENT_NAMES match the event forms", () => {
  sameSet("event names", formConsts("event", "name"), EVENT_NAMES);
});

test("CONTROL_NAMES match the control forms", () => {
  sameSet("control names", formConsts("control", "name"), CONTROL_NAMES);
});

test("PROTOCOL_VERSION matches the hello fixture", () => {
  const hello = readJson(join(FIXTURES_DIR, "valid", "event_hello_host.json"));
  assert.equal(hello.v, PROTOCOL_VERSION);
  assert.equal(hello.protocol_version, PROTOCOL_VERSION);
});

test("sameSet fails on a mismatch and on an empty schema list", () => {
  assert.doesNotThrow(() => sameSet("ok", ["a", "b", "a"], ["b", "a"]));
  assert.throws(() => sameSet("x", ["a", "b"], ["a"]), /schema a,b/);
  assert.throws(() => sameSet("x", ["a"], ["a", "b"]), /code {3}a,b/);
  assert.throws(() => sameSet("x", [], []), /schema has no values/);
});
