# Schemas and fixtures

This folder holds the M1 wire contract. Go (#2) and TypeScript (#4) read these files in place. This schema pair is the only copy, so the two sides cannot drift. The source is spec sections 17 and 17.1.

| File | Content |
|---|---|
| `messages.schema.json` | Every envelope on the inner links, and the tool results |
| `mcp_result.schema.json` | The JSON text block of an MCP result, not the MCP wrapper. Its `$ref`s go one way, into `messages.schema.json` |
| `fixtures/` | Valid and invalid samples |

The `$id` values are identifiers. Nothing fetches them.

`messages.schema.json` has four kinds of `$defs`:

- Shared defs: the field shapes before the forms.
- The 17 forms in the root `oneOf`: `request`, `response_*`, `control_*`, and `event_*`.
- `fields_<tool>`: the content of `result` in the MCP block. Tab tools also use them in `result_<tool>`. `browser_launch` shares `fields_browser_status`, where `started` is optional.
- `result_<tool>`: the inner result of one tool.

## The `client` field

`client` is the socket name, which is the daemon pid. `client_name` and `client_path` are separate fields.

The audit log key `client` (spec 17.1, Audit) holds the `client_name`. That log key is not a wire field.

`client` is optional on most forms, because the host sets it on messages from a daemon. It is required on `event_client_gone`, `event_debugger_detached`, `event_download_pending`, and `event_download_done`. An event with no `client` goes to every daemon, and these events belong to one client.

## Fixture routing

The path of a fixture selects its schema. Paths are relative to `fixtures/`.

| Path | Check against | Expected |
|---|---|---|
| `valid/*.json` | `messages.schema.json` root | Pass |
| `invalid/*.json` | `messages.schema.json` root | Fail |
| `valid/mcp/*.json` | `mcp_result.schema.json` root | Pass |
| `invalid/mcp/*.json` | `mcp_result.schema.json` root | Fail |
| `valid/results/<tool>.json` | `messages.schema.json#/$defs/result_<tool>` | Pass |

`results/` exists only under `valid/`. A walker recurses, skips names that start with `.` (for example `.DS_Store`), and fails on any other file with no rule.

## Validator recipes

The two recipes below ran on `github.com/google/jsonschema-go` v0.4.3 and `ajv` v8.20.0 on 2026-11-04.

### Go

The package path is `github.com/google/jsonschema-go/jsonschema`. `dir` is this folder. `data` is the text of a schema file. `raw` is the text of a fixture.

```go
load := func(u *url.URL) (*jsonschema.Schema, error) {
    data, err := os.ReadFile(filepath.Join(dir, path.Base(u.Path)))
    if err != nil { return nil, err }
    var s jsonschema.Schema
    return &s, json.Unmarshal(data, &s)
}
var s jsonschema.Schema; json.Unmarshal(data, &s)
rs, err := s.Resolve(&jsonschema.ResolveOptions{Loader: load})   // whole file
w := &jsonschema.Schema{Ref: s.ID + "#/$defs/result_navigate"}
rs, err = w.Resolve(&jsonschema.ResolveOptions{Loader: load})    // one $defs entry
var v any; json.Unmarshal(raw, &v); err = rs.Validate(v)
```

Traps:

- Pass the Loader. `Resolve(nil)` on `mcp_result.schema.json` fails with `cannot resolve remote schemas: no loader passed to Schema.Resolve`.
- Use the wrapper for one `$defs` entry. `Resolve` on `s.Defs["result_navigate"]` fails on the sibling `#/$defs/...` refs.
- Decode into `any`. Do not validate a struct, and do not use `UseNumber`. At the root, a struct or `UseNumber` failure shows only the `oneOf` text. On a single form, a struct gives `cannot validate against a struct`, and `UseNumber` gives `type: 1 has type "string", want "integer"`.
- Do not assert on the `oneOf` error text. It is `did not validate against any of [<anonymous schema> ...]` and names no branch. An invalid fixture test checks only that validation fails.

### TypeScript

`messages` and `mcpResult` are the parsed schema files. `messagesId` is `messages.$id`.

```js
import { Ajv2020 } from "ajv/dist/2020.js";
const ajv = new Ajv2020({ strict: true, schemas: [messages, mcpResult] });
const validate = ajv.getSchema(messagesId);                        // whole file
const one = ajv.getSchema(`${messagesId}#/$defs/result_navigate`); // sibling refs work
validate(doc); ajv.errorsText(validate.errors);
```

Traps:

- Import `ajv/dist/2020.js` with the `.js`. Without it, ESM gives `ERR_MODULE_NOT_FOUND`.
- Do not call `compile` on a listed schema. Use `getSchema`. `compile` on a fresh parse of a listed schema throws `schema with key or id "..." already exists`.
- `strict: true` throws at compile time on a `required` with no `type: "object"` beside it. Keep `type: "object"` on each form.

## Placeholders

`<uuid>`, `<pid>`, and `...` are literal strings. They pass as they are, and the schemas have no `format` keyword. An unknown `format` throws in Ajv, and `jsonschema-go` ignores `format`. So do not add one.

A consumer may replace the placeholders. `test/fakeext` must send the same `browser_id` in its `hello` and in `results/browser_status.json`.

`tab_id` and a group `id` have `minimum: 0`, so the Chrome values `TAB_ID_NONE` and `TAB_GROUP_ID_NONE` (-1) fail.

## Round-trip traps for #2

- Compare by decoding both sides to `any`, not by bytes. Go's `json.Marshal` escapes `<` as `\u003c`, and sample spacing differs.
- A Go `omitempty` loses `ok: false`, `paired: false`, `args: {}`, `result: {}`, `lists: {}`, `events: []`, and `label: null`. Use `json.RawMessage` or pointers.
- A pointer cannot hold all three states of a key that can be absent, `null`, or a string. `valid/event_hello_daemon.json` has no `label`, and `valid/event_hello_daemon_unpaired.json` has `label: null`. Use `json.RawMessage` with `omitempty` for `label` and `profile_directory` in the daemon `hello`.
- `control_ping` has no `args`, and `request` has `args: {}`. Absent and empty must stay distinct.

The "no lost field" check is meaningful for `valid/*.json`. The files in `valid/mcp/` and `valid/results/` are not envelopes. #2 can hold them as raw values until #11 and #16 add types.

## Rules the schemas do not enforce

1. `events` is the first key of an MCP result.
2. In a `hello`, `v` equals `protocol_version`.
3. `browser.profile` and `browser.label` are `null` if and only if the browser is unpaired. `result.paired` is `false` for that browser. Only `browser_status` and `browser_launch` show `paired`, so #16 checks this rule.
4. Page-controlled strings appear only in a `page` object.
5. A failure has `browser` only when the daemon knows the browser, and it is the last key. Spec 17.1 (Failure form) lists each case.

For rule 1, check the raw bytes against the regex `^\s*\{\s*"events"\s*:`. This check applies to `valid/mcp/*.json`, and `checkProbeResults` in `cmd/lba/mcp_probe_test.go` applies it to probe output.

## Composition of an MCP result

Spec 17.1 (Result composition) states the inner keys. The daemon table of spec 17.1 uses four keys of the `browser_status` inner result (`browser_id`, `name`, `os`, `chrome_version`), but `result_browser_status` requires all six, so #10 sends `extension_version` and `group` too.

| MCP key | Source |
|---|---|
| `events` | Daemon queue |
| `browser.name`, `os`, `chrome_version` | Inner result or daemon table |
| `browser.host`, `label`, `profile` | Daemon |
| `browser` of a failure | Daemon. The same shape as the header of a success, or no key (spec 17.1, Failure form) |
| `tab_id`, `page` | Copied from inner |
| `result` | Copied from inner |
| `result` for `browser_status` | `group` from inner; `extension_version` from inner or the daemon table; `paired`, `protocol_version`, `permissions` from the daemon |
| `result` for `browser_launch` | As for `browser_status`, plus `started` from #19 |

The daemon drops `browser_id` and `cdp`.

The MCP block has no tool name, so `result` is an `anyOf` of the six `fields_*` defs. The schema does not tie `result` to a tool.

## `browser_launch`

No envelope carries `results/browser_launch.json`. It is the value that #19 hands to #11. The extension has no `browser_launch` handler, so `test/fakeext` must never send this value.

## Responses to control messages

`ping`, `set_tab_mode`, and `bind_prompt` get the generic response `{ok: true, result: {}}`. The bind answer arrives later as a `bind_result` event.

## Versions

`v` and `protocol_version` accept any positive integer, so that a message from another build can reach the compare. The current value is 1. `valid/event_hello_extension_other_version.json` shows the value 2.

## Invalid fixtures

Each invalid fixture has one defect: it is its base file with one change. The base passes and the invalid file fails, so the defect is the only reason for the failure.

| File | Base | Change |
|---|---|---|
| `invalid/no_v.json` | `valid/event_group_lost.json` | Remove `/v` |
| `invalid/unknown_type.json` | `valid/event_group_lost.json` | `/type` = `"notify"` |
| `invalid/error_no_fix.json` | `valid/response_error.json` | Remove `/error/fix` |
| `invalid/error_unknown_code.json` | `valid/response_error.json` | `/error/code` = `"not_a_code"` |
| `invalid/hello_no_from.json` | `valid/event_hello_host.json` | Remove `/from` |
| `invalid/client_gone_no_client.json` | `valid/event_client_gone.json` | Remove `/client` |
| `invalid/debugger_detached_no_client.json` | `valid/event_debugger_detached.json` | Remove `/client` |
| `invalid/request_extra_field.json` | `valid/request_act.json` | Add `/extra` = `true` |
| `invalid/download_pending_no_client.json` | `valid/event_download_pending.json` | Remove `/client` |
| `invalid/download_done_no_client.json` | `valid/event_download_done.json` | Remove `/client` |
| `invalid/hello_daemon_partial.json` | `valid/event_hello_daemon_paired.json` | Remove `/paired` |
| `invalid/hello_daemon_empty_client_name.json` | `valid/event_hello_daemon.json` | `/client_name` = `""` |
| `invalid/tab_id_none.json` | `valid/event_user_done.json` | `/tab_id` = `-1` |
| `invalid/mcp/no_events.json` | `valid/mcp/error_no_browser.json` | Remove `/events` |
| `invalid/mcp/has_cdp.json` | `valid/mcp/success_navigate.json` | Add `/cdp` = `["Page.navigate"]` |
| `invalid/mcp/result_has_cdp.json` | `valid/mcp/success_navigate.json` | Add `/result/cdp` = `["Page.navigate"]` |
| `invalid/mcp/has_browser_id.json` | `valid/mcp/success_navigate.json` | Add `/browser/browser_id` = `"<uuid>"` |
| `invalid/mcp/page_not_untrusted.json` | `valid/mcp/success_navigate.json` | `/page/untrusted` = `false` |
| `invalid/mcp/text_at_top_level.json` | `valid/mcp/success_navigate.json` | Add `/text` = `"..."` |
| `invalid/mcp/page_no_tab_id.json` | `valid/mcp/success_navigate.json` | Remove `/tab_id` |
| `invalid/mcp/page_skipped_editable_false.json` | `valid/mcp/success_page_text_skipped_editable.json` | `/page/skipped_editable` = `false` |
| `invalid/mcp/page_skipped_editable_count.json` | `valid/mcp/success_page_text_skipped_editable.json` | `/page/skipped_editable` = `2` |
| `invalid/mcp/page_skipped_editable_no_text.json` | `valid/mcp/success_page_text_skipped_editable.json` | Remove `/page/text` |
| `invalid/mcp/error_has_tab_id.json` | `valid/mcp/error_known_browser.json` | Add `/tab_id` = `12` |
| `invalid/mcp/error_browser_no_host.json` | `valid/mcp/error_known_browser.json` | Remove `/browser/host` |
