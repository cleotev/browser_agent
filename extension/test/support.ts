// Shared helpers for the extension tests. They read schema/ in place.

import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { Ajv2020 } from "ajv/dist/2020.js";

export const EXT_DIR = dirname(dirname(fileURLToPath(import.meta.url)));
export const REPO_DIR = dirname(EXT_DIR);
export const SCHEMA_DIR = join(REPO_DIR, "schema");
export const FIXTURES_DIR = join(SCHEMA_DIR, "fixtures");

export const MESSAGES = "messages.schema.json";
export const MCP_RESULT = "mcp_result.schema.json";

// The tools that have a result_<tool> entry in $defs.
const RESULT_TOOLS = Object.keys(readMessages().$defs)
  .filter((name) => name.startsWith("result_"))
  .map((name) => name.slice("result_".length));

// The routing table of schema/README.md.
const ROUTES = new Map([
  ["valid", { schema: MESSAGES, valid: true, results: false }],
  ["invalid", { schema: MESSAGES, valid: false, results: false }],
  ["valid/mcp", { schema: MCP_RESULT, valid: true, results: false }],
  ["invalid/mcp", { schema: MCP_RESULT, valid: false, results: false }],
  ["valid/results", { schema: MESSAGES, valid: true, results: true }],
  ["invalid/results", { schema: MESSAGES, valid: false, results: true }],
]);

export const FIXTURE_BUCKETS = [...ROUTES.keys()];

type FixtureCase = {
  rel: string;
  bucket: string;
  schema: string;
  def: string; // Entry of $defs. Empty means the root of schema.
  valid: boolean;
};

export function readJson(path: string) {
  return JSON.parse(readFileSync(path, "utf8"));
}

// The declarations of each rule, by its selector with the white space collapsed. It
// drops comments first, so a comment does not become part of the next selector.
export function cssRules(css: string) {
  const rules = new Map<string, Map<string, string>>();
  const plain = css.replace(/\/\*[\s\S]*?\*\//g, "");
  for (const [, selector, body] of plain.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const declarations = new Map<string, string>();
    for (const [, property, value] of body.matchAll(/([\w-]+)\s*:\s*([^;]+);/g)) {
      declarations.set(property, value.trim());
    }
    rules.set(selector.trim().replace(/\s+/g, " "), declarations);
  }
  return rules;
}

// withTempDir returns check on a new folder under parent, and removes the folder
// after it.
export function withTempDir<T>(check: (dir: string) => T, parent = tmpdir()): T {
  const dir = mkdtempSync(join(parent, "lba-test-"));
  try {
    return check(dir);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

// resultTool returns the longest prefix of stem that is stem itself or ends
// before an "_", and that is in tools. So results/act_select_script.json checks
// against result_act. It returns "" if no prefix is a tool.
export function resultTool(stem: string, tools: readonly string[] = RESULT_TOOLS): string {
  for (let end = stem.length; end > 0; end--) {
    if (end < stem.length && stem[end] !== "_") continue;
    if (tools.includes(stem.slice(0, end))) return stem.slice(0, end);
  }
  return "";
}

// fixtureRule applies the routing table of schema/README.md to one path.
export function fixtureRule(rel: string): FixtureCase {
  const slash = rel.lastIndexOf("/");
  const bucket = rel.slice(0, Math.max(slash, 0));
  const base = rel.slice(slash + 1);
  if (!base.endsWith(".json")) {
    throw new Error(`fixture ${rel}: no rule for this file`);
  }
  const route = ROUTES.get(bucket);
  if (!route) throw new Error(`fixture ${rel}: no rule for this directory`);
  let def = "";
  if (route.results) {
    const tool = resultTool(base.slice(0, -".json".length));
    if (!tool) throw new Error(`fixture ${rel}: no rule for this name: no result_<tool> entry matches`);
    def = `result_${tool}`;
  }
  return { rel, bucket, schema: route.schema, def, valid: route.valid };
}

// walkFixtures routes every file under root. It skips names that start with a
// dot and returns one error for each other file with no rule.
export function walkFixtures(root: string) {
  const cases: FixtureCase[] = [];
  const errors: Error[] = [];
  const visit = (dir: string, prefix: string) => {
    const entries = readdirSync(dir, { withFileTypes: true });
    entries.sort((a, b) => (a.name < b.name ? -1 : 1));
    for (const entry of entries) {
      if (entry.name.startsWith(".")) continue;
      const rel = prefix + entry.name;
      if (entry.isDirectory()) {
        visit(join(dir, entry.name), `${rel}/`);
        continue;
      }
      try {
        cases.push(fixtureRule(rel));
      } catch (err) {
        errors.push(err as Error);
      }
    }
  };
  visit(root, "");
  return { cases, errors };
}

export function loadValidators() {
  const messages = readMessages();
  const mcpResult = readJson(join(SCHEMA_DIR, MCP_RESULT));
  const ajv = new Ajv2020({ strict: true, schemas: [messages, mcpResult] });
  // validatorFor throws on a def with no schema, so a route to a missing def
  // cannot pass.
  const validatorFor = (c: FixtureCase) => {
    const id = c.schema === MESSAGES ? messages.$id : mcpResult.$id;
    const ref = c.def ? `${id}#/$defs/${c.def}` : id;
    const validate = ajv.getSchema(ref);
    if (!validate) throw new Error(`fixture ${c.rel}: no schema at ${ref}`);
    return validate;
  };
  return validatorFor;
}

// fixtureVerdict returns a failure message, or null if the result is as named.
// Bad JSON throws, so that it cannot count as the expected failure of an invalid
// fixture.
export function fixtureVerdict(validate: any, rawText: string, wantValid: boolean) {
  const doc = JSON.parse(rawText);
  const passed = validate(doc);
  if (wantValid && !passed) return `want pass: ${JSON.stringify(validate.errors)}`;
  if (!wantValid && passed) return "passed, want a validation failure";
  return null;
}

// sameSet throws unless schema and code hold the same values, ignoring order and
// repeats. Several forms can share one value, such as hello.
export function sameSet(label: string, schema: readonly string[], code: readonly string[]) {
  const inSchema = [...new Set(schema)].sort();
  const inCode = [...new Set(code)].sort();
  if (inSchema.length === 0) throw new Error(`${label}: schema has no values`);
  if (inSchema.join() !== inCode.join()) {
    throw new Error(`${label}:\nschema ${inSchema}\ncode   ${inCode}`);
  }
}

function readMessages() {
  return readJson(join(SCHEMA_DIR, MESSAGES));
}

// messageForms returns the forms of the root oneOf of the messages schema.
export function messageForms() {
  const schema = readMessages();
  return schema.oneOf.map((branch: { $ref: string }) => {
    const name = branch.$ref.replace("#/$defs/", "");
    const form = schema.$defs[name];
    if (!form) throw new Error(`root oneOf entry ${branch.$ref} is not a $defs reference`);
    return { name, properties: form.properties, required: form.required };
  });
}

export function schemaEnum(def: string): string[] {
  return readMessages().$defs[def].enum;
}

// formConsts returns the const of prop over the forms whose type const is type.
export function formConsts(type: string, prop: string): string[] {
  return messageForms()
    .filter((form: any) => form.properties.type.const === type)
    .map((form: any) => form.properties[prop].const);
}

// runTsc type-checks one generated file with the local compiler. The folder sits
// under extension/, so that the relative imports reach src/.
export function runTsc(lines: string[]) {
  const cache = join(EXT_DIR, "node_modules", ".cache");
  mkdirSync(cache, { recursive: true });
  return withTempDir((dir) => {
    writeFileSync(join(dir, "check.ts"), lines.join("\n"));
    writeFileSync(
      join(dir, "tsconfig.json"),
      JSON.stringify({
        extends: "../../../tsconfig.json",
        compilerOptions: { noEmit: true, rootDir: "../../..", types: [] },
        files: ["check.ts"],
        include: [],
      }),
    );
    const tsc = join(EXT_DIR, "node_modules", ".bin", "tsc");
    const run = spawnSync(tsc, ["-p", join(dir, "tsconfig.json")], { encoding: "utf8" });
    if (run.error) throw run.error;
    // Print the failing generated line under each error.
    const output = (run.stdout + run.stderr).replace(
      /.*check\.ts\((\d+),\d+\).*/g,
      (text, line) => `${text}\n  > ${lines[Number(line) - 1]}`,
    );
    return { status: run.status, output };
  }, cache);
}

export const DETACHED_TEXT = "Detached while handling command.";
export const TAB_STRIP_TEXT = "Tabs cannot be edited right now (user may be dragging a tab).";

export function notAttachedText(tabId: number) {
  return `Debugger is not attached to the tab with id: ${tabId}.`;
}

// chrome.debugger rejects with a plain string or with the protocol error as JSON.
export function chromeFailure(text: string, form: "plain" | "json") {
  return new Error(form === "json" ? JSON.stringify({ code: -32000, message: text }) : text);
}
