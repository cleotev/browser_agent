// The envelope types of proto.ts erase at runtime, so the compiler is the checker. These tests
// generate a file from the real fixtures and schema, and run tsc on it.

import assert from "node:assert/strict";
import { join } from "node:path";
import { test } from "node:test";
import { FIXTURES_DIR, messageForms, readJson, runTsc, walkFixtures } from "./support.ts";

// These break only value rules (minLength, maxLength, minimum) that types cannot
// express, or a rule of the args of a request, which the type keeps as an open record
// (spec 17.5), so tsc accepts them.
const VALUE_RULE_FIXTURES = [
  "invalid/hello_daemon_empty_client_name.json",
  "invalid/lists_item_over_100.json",
  "invalid/set_tab_mode_match_over_200.json",
  "invalid/tab_id_none.json",
  "invalid/v1.json",
  "invalid/v2.json",
  "invalid/v3.json",
  "invalid/v4.json",
  "invalid/request_clipboard_bad_op.json",
  "invalid/request_eval_js_frame.json",
  "invalid/request_eval_js_script_over.json",
  "invalid/request_file_upload_no_shown.json",
  "invalid/request_file_upload_no_size.json",
  "invalid/request_form_fill_21.json",
  "invalid/request_form_fill_field_no_secret.json",
  "invalid/request_form_fill_no_index.json",
  "invalid/request_form_fill_no_list.json",
  "invalid/request_form_fill_secret_no_field.json",
  "invalid/request_form_fill_two_kinds.json",
  "invalid/request_record_gif_bad_op.json",
  "invalid/request_secret_site_form_fill_secret.json",
];

const HEADER = [
  `import type { Envelope, EnvelopeForms } from "../../../src/proto.js";`,
  `type Keys<T> = T extends unknown ? keyof T : never;`,
  `type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false;`,
  `type Req<T, K extends string> = [T] extends [Record<K, unknown>] ? true : false;`,
];

function envelopeFixtures() {
  const buckets = ["valid", "invalid"];
  return walkFixtures(FIXTURES_DIR)
    .cases.filter((c) => buckets.includes(c.bucket))
    .map((c) => ({
      rel: c.rel,
      valid: c.valid,
      doc: readJson(join(FIXTURES_DIR, c.rel)),
    }));
}

type Fixture = ReturnType<typeof envelopeFixtures>[number];

// One fixture per line, because @ts-expect-error applies only to the next line.
function fixtureLines(fixtures: Fixture[], pinned: string[]) {
  return fixtures.flatMap((f) => {
    const line = `(${JSON.stringify(f.doc)}) satisfies Envelope;`;
    return f.valid || pinned.includes(f.rel) ? [line] : [`// @ts-expect-error ${f.rel}`, line];
  });
}

function union(names: string[]) {
  return names.map((name) => JSON.stringify(name)).join(" | ");
}

function formLines(forms: any[]) {
  const lines = [`const forms: Same<keyof EnvelopeForms, ${union(forms.map((f) => f.name))}> = true;`];
  for (const { name, properties, required } of forms) {
    const type = `EnvelopeForms["${name}"]`;
    const keys = Object.keys(properties);
    lines.push(`const ${name}_keys: Same<Keys<${type}>, ${union(keys)}> = true;`);
    for (const key of keys) {
      lines.push(`const ${name}_${key}_required: Req<${type}, "${key}"> = ${required.includes(key)};`);
    }
  }
  return lines;
}

function check(lines: string[]) {
  return runTsc([...HEADER, ...lines]);
}

test("tsc accepts valid and rejects invalid envelope fixtures", () => {
  const fixtures = envelopeFixtures();
  assert.ok(fixtures.some((f) => f.valid), "no valid fixtures");
  assert.ok(fixtures.some((f) => !f.valid), "no invalid fixtures");
  const { status, output } = check(fixtureLines(fixtures, VALUE_RULE_FIXTURES));
  assert.equal(status, 0, output);
});

test("every form has the schema keys and required keys", () => {
  const forms = messageForms();
  assert.ok(forms.length > 0, "no forms found");
  const { status, output } = check(formLines(forms));
  assert.equal(status, 0, output);
});

test("only the pinned value-rule fixtures pass the types", () => {
  const { status, output } = check(fixtureLines(envelopeFixtures(), []));
  assert.notEqual(status, 0);
  const unused = output.match(/^.*TS2578.*$/gm) ?? [];
  assert.equal(unused.length, VALUE_RULE_FIXTURES.length, output);
  for (const rel of VALUE_RULE_FIXTURES) {
    assert.ok(output.includes(`> // @ts-expect-error ${rel}`), `${rel} is not reported:\n${output}`);
  }
});

test("a fixture with a field removed fails the check", () => {
  const fixtures = envelopeFixtures();
  const fixture = fixtures.find((f) => f.rel === "valid/request_act.json");
  assert.ok(fixture);
  delete fixture.doc.tool;
  const { status, output } = check(fixtureLines(fixtures, VALUE_RULE_FIXTURES));
  assert.notEqual(status, 0);
  assert.ok(output.includes(`> (${JSON.stringify(fixture.doc)})`), output);
});

test("a schema field missing from the type fails the check", () => {
  const forms = messageForms();
  forms.find((f: any) => f.name === "request").properties.extra = { type: "string" };
  const { status, output } = check(formLines(forms));
  assert.notEqual(status, 0);
  assert.match(output, /request_keys/);
});

test("a required key typed as optional fails the check", () => {
  const forms = messageForms();
  forms.find((f: any) => f.name === "request").required.push("inner");
  const { status, output } = check(formLines(forms));
  assert.notEqual(status, 0);
  assert.match(output, /request_inner_required/);
});
