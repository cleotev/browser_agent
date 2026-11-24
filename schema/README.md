# Schemas and fixtures

This folder holds the wire contract of protocol 3: the M1 forms of spec 17.1 with the M2.1 changes of spec 17.3 and the M2.2 changes of spec 17.4. Go (#2) and TypeScript (#4) read these files in place. This schema pair is the only copy, so the two sides cannot drift. The source is spec sections 17, 17.1, 17.3, and 17.4.

| File | Content |
|---|---|
| `messages.schema.json` | Every envelope on the inner links, and the tool results |
| `mcp_result.schema.json` | The JSON text block of an MCP result, not the MCP wrapper. Its `$ref`s go one way, into `messages.schema.json` |
| `fixtures/` | Valid and invalid samples |

The `$id` values are identifiers. Nothing fetches them.

`messages.schema.json` has four kinds of `$defs`:

- Shared defs: the field shapes before the forms.
- The 20 forms in the root `oneOf`: `request`, `response_*`, `control_*`, and `event_*`.
- `fields_<tool>`: the content of `result` in the MCP block. Tab tools also use them for `result` in `result_<tool>`. There are two exceptions. The MCP block of `screenshot` uses `mcp_result.schema.json#/$defs/screenshot_result`, which has no `data`. `hint`, which only the daemon adds, is in `fields_read_page` and `fields_find`, and `result_read_page` and `result_find` refuse it with `"properties": {"hint": false}`. `browser_launch` shares `fields_browser_status`, where `started` and `stopped` are optional.
- `result_<tool>`: the inner result of one tool.

## The `client` field

`client` is the socket name, which is the daemon pid. `client_name` and `client_path` are separate fields.

The audit log key `client` (spec 17.1, Audit) holds the `client_name`. That log key is not a wire field.

`client` is optional on most forms, because the host sets it on messages from a daemon. It is required on `event_client_gone`, `event_debugger_detached`, `event_group_lost`, `event_download_pending`, `event_download_done`, `event_captcha_detected`, and `event_user_done`. An event with no `client` goes to every daemon, and these events belong to one client. `event_bind_pick` has no `client` key at all, so the host sends it to every daemon. `event_prompt_result` has no `client` key at all, as `event_bind_pick`.

## Fixture routing

The path of a fixture selects its schema. Paths are relative to `fixtures/`.

| Path | Check against | Expected |
|---|---|---|
| `valid/*.json` | `messages.schema.json` root | Pass |
| `invalid/*.json` | `messages.schema.json` root | Fail |
| `valid/mcp/*.json` | `mcp_result.schema.json` root | Pass |
| `invalid/mcp/*.json` | `mcp_result.schema.json` root | Fail |
| `valid/results/<name>.json` | `messages.schema.json#/$defs/result_<tool>` | Pass |
| `invalid/results/<name>.json` | `messages.schema.json#/$defs/result_<tool>` | Fail |

In `results/`, `<tool>` is the longest prefix of `<name>` that is `<name>` itself or ends before an `_`, and that has a `result_<tool>` entry in `$defs`. So `act_select_script.json` checks against `result_act`, and `read_page.json` checks against `result_read_page`. A name with no such prefix is an error. A results fixture is an inner result, so it has no `v`.

`results/` has no folder below it. A walker recurses, skips names that start with `.` (for example `.DS_Store`), and fails on any other file with no rule.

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
- A `required` key beside a `$ref` must also be in `properties` of the same object, as in `"properties": {"items": true}`. Ajv inlines a `$ref` only when its target has no `$ref`, and `page` has `$ref`s in `items`, `matches`, and `dialog`. Without the key in `properties`, strict mode throws `strict mode: required property "matches" is not defined at ".../messages.schema.json#" (strictRequired)`.
- A `oneOf` branch that uses `required` declares the key in its own `properties`, as in `failure_page`. A bare `{"required": ["cover"]}` branch throws `strictRequired`.
- `"properties": {"hint": false}` beside a `$ref` refuses a key that the target allows. Both validators apply it, so `result_read_page` and `result_find` refuse `hint`.

The last three traps were checked with the same two versions on 2026-11-16.

## Placeholders

`<uuid>`, `<pid>`, `<prompt id>`, `<secret>`, and `...` are literal strings. They pass as they are, and the schemas have no `format` keyword. An unknown `format` throws in Ajv, and `jsonschema-go` ignores `format`. So do not add one.

A consumer may replace the placeholders. `test/fakeext` must send the same `browser_id` in its `hello` and in `results/browser_status.json`.

`tab_id` and a group `id` have `minimum: 0`, so the Chrome values `TAB_ID_NONE` and `TAB_GROUP_ID_NONE` (-1) fail.

## Round-trip traps for #2

- Compare by decoding both sides to `any`, not by bytes. Go's `json.Marshal` escapes `<` as `\u003c`, and sample spacing differs.
- A Go `omitempty` loses `ok: false`, `paired: false`, `args: {}`, `result: {}`, `lists: {}`, `events: []`, and `label: null`. Use `json.RawMessage` or pointers.
- A pointer cannot hold all three states of a key that can be absent, `null`, or a string. `valid/event_hello_daemon.json` has no `label`, and `valid/event_hello_daemon_unpaired.json` has `label: null`. Use `json.RawMessage` with `omitempty` for `label` and `profile_directory` in the daemon `hello`.
- `control_ping` has no `args`, and `request` has `args: {}`. Absent and empty must stay distinct.
- `profiles: []` stays `[]`, so the daemon `hello` uses `omitzero` for it (`valid/event_hello_daemon_profiles_empty.json`).
- `masked: false` stays `false`, so it is a pointer (`valid/response_ok_masked.json`).
- `prompt` is an object on a response and a string on `prompt_result`, so the Go field is raw, with `ResponsePrompt` and `PromptID`.

The "no lost field" check is meaningful for `valid/*.json`. The files in `valid/mcp/` and `valid/results/` are not envelopes. #2 can hold them as raw values until #11 and #16 add types.

## Rules the schemas do not enforce

1. `events` is the first key of an MCP result.
2. In a `hello`, `v` equals `protocol_version`.
3. `browser.profile` and `browser.label` are `null` if and only if the browser is unpaired. `result.paired` is `false` for that browser. Only `browser_status` and `browser_launch` show `paired`, so #16 checks this rule.
4. Page-controlled strings appear only in a `page` object.
5. A failure has `browser` only when the daemon knows the browser, and it is the last key. Spec 17.1 (Failure form) lists each case.
6. The key order of a failure is `events`, `code`, `message`, `fix`, `source`, `page`, `browser` (spec 17.3, Failure page).
7. A failure `page` has `cover` only with `covered`, and `dialog` only with `dialog_open`. `default_prompt` is only for a `prompt` dialog.
8. An `act` result has `page.items` only with `page_changed: true`, and then at most 20 items.
9. The extension cuts `value` at 200 characters.
10. Frame ids are numbered in the order of first sight for each tab. Items of the top frame have no `frame` key.
11. `masked` is only on the response to an `act` with `action: type`.
12. `canvas` is true only for a page with a canvas and fewer than 5 interactive items.
13. A bind `label` is text only.
14. All tools share one `page` def, so the schema takes `items`, `matches`, and `dialog` in the page of any tool. `items` is only in a `read_page` or an `act` result, `matches` only in a `find` result, and `dialog` only in an `act` result (spec 17.3, Results).
15. `injection_match` and `injection_suspected` are only in the MCP result. The daemon sets them, and the extension never does.
16. A `prompt_result` holds the id of its prompt and not the kind, so the schema cannot tie `choice` or `error` to the kind.
17. A text of a list item has 100 bytes at most. The schema checks 100 characters, and the daemon checks the bytes.
18. `choice` is only on an `allow` of a site prompt. The schema refuses it on a `decline` and on a `stopped`. It cannot refuse it on the `allow` of another kind (rule 16).
19. The extension never sets `download`. The daemon writes it into the result that it held (spec 17.4, The answer, item 4). The schema takes it in an inner result all the same, because `fields_act`, `fields_navigate`, and `fields_tab_open` serve both forms.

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
| `result` for `browser_status` | `group` and `stopped` from inner; `extension_version` from inner or the daemon table; `paired`, `protocol_version`, `permissions` from the daemon |
| `result` for `browser_launch` | As for `browser_status`, plus `started` from #19 |
| `page` of a failure | Copied from the `page` of the inner error response (spec 17.3, Failure page) |
| `result` for `browser_status` in M2.2 | Also from the daemon: `user_policy`, `organization_policy`, and the four counts |
| `result.hint` | Daemon (spec 17.3, Results, item 7) |
| `result.download` | Daemon. It writes the answer of the download prompt into the result that it held (spec 17.4) |
| `injection_suspected`, `page.injection_match` | Daemon (spec 17.4, Injection) |
| `data` of a `screenshot` | Moved from the inner `result` to one MCP image block after the text block |
| `masked` | Not in the MCP result. The daemon writes it in the audit `end` line |

The daemon drops `browser_id` and `cdp`.

The MCP block has no tool name, so `result` is an `anyOf` of the twelve `fields_*` defs and `screenshot_result`. The schema does not tie `result` to a tool.

## `browser_launch`

No envelope carries `results/browser_launch.json`. It is the value that #19 hands to #11. The extension has no `browser_launch` handler, so `test/fakeext` must never send this value.

## Responses to control messages

`ping`, `set_tab_mode`, and `bind_prompt` get the generic response `{ok: true, result: {}}`. The bind answer arrives later as a `bind_result` event.

## Versions

`v` and `protocol_version` are integers of 3 or more. The current value is 3 (spec 17.4, Protocol). The values 1 and 2 fail (`invalid/v1.json`, `invalid/v2.json`). A later value passes, so that a message of a later build reaches the version compare, and the fakes play a later build with `ProtocolVersion + 1`. Every valid fixture holds the current value (`TestValidFixturesUseProtocolVersion`).

## M2.1 (protocol 2)

Spec 17.3 is normative for these changes. Section 17.1 stays in force where 17.3 does not change it.

- Protocol 2 on every link. A mixed build of M1 and M2.1 returns `protocol_mismatch` with both numbers.
- `error_code` adds `stopped` as its last value. `tab_hidden` stays in the list, and M2.1 does not return it.
- `page` adds `items` (`page_item`: `ref`, `role`, `name`, `value?`, `state?`, `frame?`; at most 500), `matches` (`page_match`: `ref`, `role`, `name`, `frame?`), and `dialog` (`page_dialog`: `message`, `default_prompt?`). A `ref` matches `^e[1-9][0-9]{0,5}$`, and a frame id matches `^f[1-9][0-9]*$`. `state` is a list of distinct values from `checked`, `pressed`, `expanded`, `selected`, `disabled`, `focused`, `required`, and `readonly`.
- `failure_page` is the `page` of `response_error` and of the MCP failure. It has `untrusted: true` and exactly one of `cover` (`role`, `name`) or `dialog` (`type`, `message`, `default_prompt?`). It has no `url`, no `title`, and no `tab_id`.
- `masked` is an optional boolean on `response_ok` and `response_error`.
- `event_group_lost` requires `client` and `tab_ids`. The MCP event has `name` and `tab_ids`.
- `event_hello_daemon` adds `profiles`, a list of `directory` and `name`.
- `event_bind_pick` has `browser_id`, `profile_directory`, and `label` (1 to 40 characters). It has no `client`, and the host sends it to every daemon. Both validators count the 40 in code points, so a label of 40 emoji passes (`TestSchemaLimits`).
- `fields_browser_status` has `permissions`, with the one value of the loopback guard of M2.1 (M2.2 replaces it, below), and an optional `stopped`. `result_browser_status` has an optional `stopped` too.
- `fields_navigate.method` adds `link_click`.
- The five new tools `read_page`, `find`, `act`, `screenshot`, and `wait_for` have `fields_<tool>` and `result_<tool>` defs. Each of their inner results has `tab_id`, `page`, and `result` (rule R2).
- `hint` is only in the MCP result of `read_page` and `find`. The daemon adds it.
- The MCP result of `screenshot` is a JSON text block with `width` and `height` (`screenshot_result`), then one image block with the PNG.

## M2.2 (protocol 3)

Spec 17.4 is normative for these changes. Sections 17.1 and 17.3 stay in force where 17.4 does not change them.

- Protocol 3 on every link. A mixed build of M2.1 and M2.2 returns `protocol_mismatch` with both numbers.
- `error_code` adds `declined` as its last value. The files `valid/response_error_<code>.json` hold the message and the fix of `declined` and of ten more codes of M2.2.
- `prompt` has `id`, `kind`, `rules`, `source`, and `site`. `kind` is one of `site`, `protected`, `download`, and `tab_add`. `rules` is a list of one or more distinct rule names (`prompt_rule`). `site` is required, but a prompt of the kind `tab_add` has no `site`.
- `grant` has the fields of `prompt` with no `id`. Both come from the base def `prompt_fields`.
- `response_ok` takes an optional `prompt` and an optional `grant`. Its `prompt` has the kind `download`, because only a download gives a success with a prompt (`invalid/response_ok_prompt_site.json`). `response_error` takes an optional `grant` and no `prompt`.
- `response_prompt` is a new form: a response with `ok: false` and `prompt`. It has no `error`, no `page`, and no `grant`. So a response has `error` or `prompt`, and never both (`invalid/response_error_and_prompt.json`).
- `event_prompt_result` is a new form. It has `prompt` (the id, a string), `answer` (`allow`, `decline`, or `stopped`), `choice?` (`once`, `session`, or `always`), and `error?`. An `allow` has no `error`, and only an `allow` has `choice`. A `stopped` requires an `error` with the code `stopped` and the source `builtin`. It has no `client`, and the host sends it to every daemon.
- `event_captcha_detected` and `event_user_done` require `client`.
- The `args` of `control_set_tab_mode` are `tab_id`, `mode: "ask_each"`, `reason: "injection"`, and `match`. `match` (`match_text`) has 1 to 200 characters. Both validators count them in code points, so a `match` of 200 emoji passes and one of 201 fails (`valid/control_set_tab_mode_match_200.json`, `invalid/set_tab_mode_match_over_200.json`).
- `lists` in `event_hello_daemon` has a type. Its keys are `block` (`host`, `path?`), `names` (`text`), `autocomplete` (`value`), `paths` (`segment`), `block_categories` (`category`), and `category_sites` (`category`, `site`). Each item has a `source`, which is `user` or `organization`. A text has 1 to 100 characters. A `category` is `financial`, `adult`, or `piracy`. `{}` is valid.
- `page` adds `injection_match`, a `match_text`.
- `fields_browser_status` takes one value of `permissions`: `site permissions (M2.2)` (D76). The value of M2.1 fails from #264 on, which removed the loopback guard. It adds the optional keys `user_policy` and `organization_policy` (`none`, `ok`, `unsafe`, or `too_large`), and four optional counts: `user_policy_rules`, `user_policy_skipped`, `organization_policy_rules`, and `organization_policy_skipped`.
- `fields_act`, `fields_navigate`, and `fields_tab_open` add an optional `download`: `allowed` or `declined`.
- `hand_over`, `tab_add`, and `secret_site` have `fields_<tool>` and `result_<tool>` defs. `fields_hand_over` has `state: "user"`, and `fields_tab_add` is empty. `secret_site` is an inner request, with no tool in the list. Its result has `tab_id` and `result` (`top_site`, `frame_site`), and no `page`. `fields_secret_site` is not in the MCP block.
- The MCP events add `captcha_detected`, `user_done`, and `download_pending`, each with `name` and `tab_id`, and `download_done`, which has `answer` too.
- An MCP success takes `injection_suspected`, and its only value is `true`.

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
| `invalid/v1.json` | `valid/event_group_lost.json` | `/v` = `1` |
| `invalid/group_lost_no_client.json` | `valid/event_group_lost.json` | Remove `/client` |
| `invalid/group_lost_no_tab_ids.json` | `valid/event_group_lost.json` | Remove `/tab_ids` |
| `invalid/failure_page_with_url.json` | `valid/response_error_covered.json` | Add `/page/url` |
| `invalid/failure_page_with_tab_id.json` | `valid/response_error_covered.json` | Add `/page/tab_id` = `12` |
| `invalid/failure_page_cover_and_dialog.json` | `valid/response_error_dialog_open.json` | Add `/page/cover` |
| `invalid/masked_string.json` | `valid/response_ok_masked.json` | `/masked` = `"false"` |
| `invalid/bind_pick_with_client.json` | `valid/event_bind_pick.json` | Add `/client` = `"<pid>"` |
| `invalid/v2.json` | `valid/event_group_lost.json` | `/v` = `2` |
| `invalid/response_error_and_prompt.json` | `valid/response_prompt_site.json` | Add `/error` |
| `invalid/prompt_unknown_kind.json` | `valid/response_prompt_site.json` | `/prompt/kind` = `"bind"` |
| `invalid/prompt_unknown_rule.json` | `valid/response_prompt_site.json` | `/prompt/rules` = `["site","magic"]` |
| `invalid/prompt_site_no_site.json` | `valid/response_prompt_site.json` | Remove `/prompt/site` |
| `invalid/prompt_tab_add_with_site.json` | `valid/response_prompt_tab_add.json` | Add `/prompt/site` = `"example.com"` |
| `invalid/response_ok_page_at_root.json` | `valid/response_ok_prompt_download.json` | Add `/page` |
| `invalid/grant_with_id.json` | `valid/response_ok_grant.json` | Add `/grant/id` = `"<prompt id>"` |
| `invalid/prompt_result_with_client.json` | `valid/event_prompt_result_allow.json` | Add `/client` = `"<pid>"` |
| `invalid/prompt_result_allow_with_error.json` | `valid/event_prompt_result_allow.json` | Add `/error` |
| `invalid/prompt_result_bad_choice.json` | `valid/event_prompt_result_allow.json` | `/choice` = `"forever"` |
| `invalid/prompt_result_decline_with_choice.json` | `valid/event_prompt_result_decline.json` | Add `/choice` = `"once"` |
| `invalid/response_ok_prompt_site.json` | `valid/response_ok_prompt_download.json` | `/prompt/kind` = `"site"` |
| `invalid/prompt_result_stopped_no_error.json` | `valid/event_prompt_result_stopped.json` | Remove `/error` |
| `invalid/captcha_detected_no_client.json` | `valid/event_captcha_detected.json` | Remove `/client` |
| `invalid/user_done_no_client.json` | `valid/event_user_done.json` | Remove `/client` |
| `invalid/set_tab_mode_unknown_mode.json` | `valid/control_set_tab_mode.json` | `/args/mode` = `"read_only"` |
| `invalid/set_tab_mode_match_over_200.json` | `valid/control_set_tab_mode.json` | `/args/match` = U+1F600 201 times |
| `invalid/lists_builtin_source.json` | `valid/event_hello_daemon_lists.json` | `/lists/block/0/source` = `"builtin"` |
| `invalid/lists_item_over_100.json` | `valid/event_hello_daemon_lists.json` | `/lists/block/0/host` = `a` 101 times |
| `invalid/results/read_page_ref_number.json` | `valid/results/read_page.json` | `/page/items/0/ref` = `5` |
| `invalid/results/read_page_ref_selector.json` | `valid/results/read_page.json` | `/page/items/0/ref` = `"button.buy"` |
| `invalid/results/read_page_hint.json` | `valid/results/read_page.json` | Add `/result/hint` = `"..."` |
| `invalid/results/find_hint.json` | `valid/results/find_empty.json` | Add `/result/hint` |
| `invalid/results/act_unknown_method.json` | `valid/results/act_select_script.json` | `/result/method` = `"magic"` |
| `invalid/results/act_download_unknown.json` | `valid/results/act_download.json` | `/result/download` = `"maybe"` |
| `invalid/results/hand_over_state_agent.json` | `valid/results/hand_over.json` | `/result/state` = `"agent"` |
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
| `invalid/mcp/group_lost_no_tab_ids.json` | `valid/mcp/success_tab_list_group_lost.json` | Remove `/events/0/tab_ids` |
| `invalid/mcp/screenshot_has_data.json` | `valid/mcp/success_screenshot.json` | Add `/result/data` |
| `invalid/mcp/injection_suspected_false.json` | `valid/mcp/success_read_page_injection.json` | `/injection_suspected` = `false` |
| `invalid/mcp/download_done_no_answer.json` | `valid/mcp/success_tab_list_events_m22.json` | Remove `/events/3/answer` |
| `invalid/mcp/browser_status_count_negative.json` | `valid/mcp/success_browser_status_policy.json` | `/result/user_policy_skipped` = `-1` |
