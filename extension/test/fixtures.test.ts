import assert from "node:assert/strict";
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import {
  CATEGORIES,
  CONTROL_NAMES,
  DETACH_REASONS,
  DIALOG_TYPES,
  ERROR_CODES,
  ERROR_SOURCES,
  EVENT_NAMES,
  ITEM_STATES,
  LIST_SOURCES,
  PROMPT_CHOICES,
  PROMPT_KINDS,
  PROMPT_RULES,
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
  resultTool,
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
    ["valid/results/read_page.json", "valid/results", MESSAGES, "result_read_page", true],
    ["valid/results/act_select_script.json", "valid/results", MESSAGES, "result_act", true],
    ["invalid/results/read_page_ref_number.json", "invalid/results", MESSAGES, "result_read_page", false],
  ] as const;
  for (const [rel, bucket, schema, def, valid] of rows) {
    assert.deepEqual(fixtureRule(rel), { rel, bucket, schema, def, valid });
  }
});

test("fixtureRule rejects a path with no rule", () => {
  const rels = [
    "valid/x.txt",
    "other/x.json",
    "invalid/results/x.json",
    "valid/mcp/sub/x.json",
    "valid/results/actx.json",
    "valid/results/nope.json",
    "valid/results/sub/act.json",
  ];
  for (const rel of rels) {
    assert.throws(() => fixtureRule(rel), /no rule/, rel);
  }
});

test("resultTool takes the longest prefix at an _ boundary", () => {
  const rows = [
    ["act", ["act"], "act"],
    ["act_dialog", ["act"], "act"],
    ["act_select_script", ["act", "act_select"], "act_select"],
    ["read_page", ["read", "read_page"], "read_page"],
    ["actx", ["act"], ""],
    ["nope", ["act"], ""],
    ["_act", ["act"], ""],
  ] as const;
  for (const [stem, tools, want] of rows) {
    assert.equal(resultTool(stem, tools), want, stem);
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
  const validatorFor = loadValidators();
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

test("validatorFor throws on a def with no schema", () => {
  const validatorFor = loadValidators();
  const c = { rel: "x", bucket: "valid/results", schema: MESSAGES, def: "result_nope", valid: true };
  assert.throws(() => validatorFor(c), /no schema at .*result_nope/);
});

test("extension/ holds no copy of the schema", () => {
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

test("DIALOG_TYPES equals the schema enum", () => {
  sameSet("dialog types", schemaEnum("dialog_type"), DIALOG_TYPES);
});

test("ITEM_STATES equals the schema enum in order", () => {
  const states = readJson(join(SCHEMA_DIR, MESSAGES)).$defs.item_state.items.enum;
  assert.deepEqual([...ITEM_STATES], states);
});

test("PROMPT_KINDS equals the schema enum in order", () => {
  assert.deepEqual([...PROMPT_KINDS], schemaEnum("prompt_kind"));
});

test("PROMPT_RULES equals the schema enum in order", () => {
  assert.deepEqual([...PROMPT_RULES], schemaEnum("prompt_rule"));
});

test("PROMPT_CHOICES equals the schema enum in order", () => {
  assert.deepEqual([...PROMPT_CHOICES], schemaEnum("prompt_choice"));
});

test("LIST_SOURCES equals the schema enum in order", () => {
  assert.deepEqual([...LIST_SOURCES], schemaEnum("list_source"));
});

test("CATEGORIES equals the schema enum in order", () => {
  assert.deepEqual([...CATEGORIES], schemaEnum("category"));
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
