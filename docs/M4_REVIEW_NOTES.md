# M4 review notes (2026-11-29)

The second-pass review of Phase 5.5 (workflow run `wf_3c1389f5-946`): one agent for each of the 11 checks, and one refuter for each finding. 81 findings, 63 not refuted (12 blockers, 44 should-fix, 7 defer). Plan section 9.6 (AM40 to AM56) has the answers, and plan section 11 has the outcome.

# Part 1: the findings that the refuters did not refute

## 1-wire: raw 9, confirmed 9
1-wire.1 [blocker] A1, Concrete changes (no `internal/daemon/result.go` item); A8/A9/A10, Scope Out
  PROBLEM: None of the six new page keys (`console`, `requests`, `headers`, `script`, `clipboard`, `downloads`) gets added to the Go `pageBlock` (`internal/daemon/result.go:58-68`). The daemon decodes each inner result into that struct (`readSuccess`, `:315`), and `encoding/json` silently drops any key the struct does not have. So `console_read`, `network_read`, `eval_js`, `clipboard` read and `downloads_list` would return MCP results with no page content, with no error. Because the walk (`eachPageString`, `:415-441`) never sees those strings, the R7(2) mask and the detector never run on them. A8, A9 and A10 (Scope Out) say #A1 adds 'the page key in the Go type ... and the daemon walk' and give no fallback. B1 and B3 assume the same but have an 'if #A1 did not' fallback. A1's Concrete changes touch only `internal/proto`, the schema, `store.ts`, `prompts.ts`, `detect.go` and the config. They never touch `result.go`.
  FIX: Add an `internal/daemon/result.go` item to A1's Concrete changes. It adds typed fields to `pageBlock`: `Console []pageConsole`, `Requests []pageRequest`, `Headers *pageHeaders`, `Script *string`, `Clipboard *string`, `Downloads []pageDownload`, with `omitzero`/`omitempty` as for `Items`. It extends `eachPageString` to visit console `text`/`url`, request `url`/`method`/`type`, each header `name`/`value`, `script`, `clipboard`, and download `name`/`path`/`url`. Add one Go table test: each new `schema/fixtures/valid/results/<tool>.json` goes through `compose`, and the key with its strings is found in the MCP block. Remove the 'if #A1 did not' fallbacks from B1 and B3.

1-wire.2 [blocker] A1, Concrete changes (mcp_result dependentRequired item); A10, Concrete changes Daemon and acceptance criterion 'A Go test with the fake host ... injection_suspected'
  PROBLEM: `downloads_list` returns a page with no `tab_id` (AM6), but the daemon compose path rejects or crashes on that shape. `readSuccess` (`result.go:321`) treats `inner.Page != nil && inner.TabID == nil` as a broken wire contract, so every `downloads_list` becomes `cdp_error` 'the browser sent a bad response'. On a detector hit, `scanPages` (`:396`) dereferences `*tab.TabID`, which is a nil pointer panic. `markTabs` would also need a tab for set_tab_mode. A1 relaxes only the MCP schema (`dependentRequired`, `mcp_result.schema.json:90`). A10 changes no daemon code but expects `injection_suspected` on `page.downloads[0].name` (A10 acceptance).
  FIX: In A1 (or A10), change `readSuccess` to accept a nil `TabID` only when the page has `downloads`, the same rule as the schema. Change `scanPages` to record a hit with no tab, setting `injection_suspected` and `injection_match` without calling `markTabs`. State the rule in spec 17.5: an injection on the tabless `downloads_list` page sets no tab mode. Add a Go test with a `downloads_list` reply that carries an injection text.

1-wire.3 [blocker] A1, Concrete changes (FormFillArgs/FillField) and New shape sample; A6, Concrete changes Daemon step 4 and Chain
  PROBLEM: The contract and its consumer disagree on the shape of a secret field in the inner `form_fill` request. A1 defines `FillField{Index, Ref, Value?, Option?, Secret?}` and `args_form_fill` with exactly one of `value`/`option`/`secret` (`oneOf`, `additionalProperties: false`). A6 sends `{index, ref, field: "Password", secret: {site, value}}` (daemon step 4, Chain, and the acceptance criterion that pins `args.fields` byte for byte). That copies `act` `type_secret`, which carries `field` (`tools.go:159`, `tool_secret.go:107`). The extension needs `field` for the R7(1) password-key rule (A6 extension step 2). With A1's types the key name never reaches the extension, and A6's request fails A1's own schema and fixture `request_form_fill.json`. Also, A1's New shape sample of the `form_fill` request has no `index` (or `field`), yet A1's acceptance says 'Each JSON sample of 17.5 is a valid fixture' and A1 adds `request_form_fill_no_index.json` as invalid. A6's Chain gives the MCP output as `fields: [{ref, ok, error?}]` without `index`, against AM23/AM37.
  FIX: In A1, add `Field string `json:"field,omitempty"`` to `FillField`. In `args_form_fill`, a secret item is `{index, ref, field, secret}`, with `field` required exactly when `secret` is present. Update `request_form_fill.json` and the 17.5 sample to `[{index:0,ref,value},{index:1,ref,option},{index:2,ref,field:"Password",secret:{site,value}}]`. In A6's Chain, write the MCP output as `fields: [{index, ref, ok, error?}]`.

1-wire.4 [should-fix] A1, Concrete changes (Go arg types and the `args_<tool>` defs); A6/A7, Concrete changes Daemon step 4
  PROBLEM: The `form_fill` and `file_upload` requests carry `quiet_ms`, but the contract types leave it out. Both tools are `quiet: true` (A6 and A7 rows), so `forward`/`withQuietMS` (`tools.go:272-274`, `:286-288`) add `quiet_ms` to the inner args, and A6 step 4 and A7 step 4 state it outright. A1's `FormFillArgs`, `FileUploadArgs`, `args_form_fill` and `args_file_upload` have no `quiet_ms` and set `additionalProperties: false`, so the fixtures describe a request the daemon never sends, and the real request fails the schema.
  FIX: Add an optional `quiet_ms` (integer 0 to `config.MaxQuietMS`; Go `QuietMS *int `json:"quiet_ms,omitempty"``) to `FormFillArgs`, `FileUploadArgs`, `args_form_fill` and `args_file_upload`. Put `quiet_ms` in `request_form_fill.json` and `request_file_upload.json`.

1-wire.5 [should-fix] A1, Concrete changes (`extension/src/prompts.ts:152` hashInput item, `args_secret_site`); A6, Concrete changes Daemon steps 2-4 and Extension hashInput item
  PROBLEM: A1 and A6 give two different bodies for the `form_fill` grant hash, and neither stays equal across both requests in every case. A1's `dropSecrets` (A1 Concrete changes, prompts.ts) drops only `secret`. The real `form_fill` request carries `index`, `field` and `quiet_ms`, while the `secret_site.form_fill` that A6 builds is 'the form_fill input of the client with each secret dropped', with no index, field or quiet_ms. So A1's code gives two different hashes, and the 'Allow once' of AM21 does not carry over. A6 writes its own `formFillHash`, which drops `secret`, `field`, `index` and `quiet_ms`. That is two drafts owning one function with two bodies. Even with A6's body, AM23 and A6 step 3 leave a field that failed in the daemon (`stale_ref` from secret_site, `secret_not_found`) out of the `form_fill` request, while every `secret_site.form_fill` holds every field. The hashes then differ and a second site prompt opens, which breaks A6's acceptance 'one Allow once ... lets the form_fill request pass with no second prompt'. A1 also types `secret_site.form_fill` as `args_form_fill`, where `index` is required, but A6 sends the client form with no index.
  FIX: Write one hash body in A1, A6's `formFillHash`: `{tool: "form_fill", args: {tab_id, fields: [{ref, value?, option?}]}}`. Define `args_secret_site.form_fill` as that client form, with no `index`, `field` or `secret`. Make the hash independent of which fields failed in the daemon. For example, the daemon sends every client field in the `form_fill` request, and a field that failed in the daemon carries its daemon error and no value, so the extension skips it while the hash list stays the same. Add a hash test for the partial case.

1-wire.6 [should-fix] A1, Concrete changes (sentence after the Go types; ConsoleReadArgs/NetworkReadArgs/DownloadsListArgs); A8, A10, B1, Concrete changes (toolTable row, 'The handler is forward')
  PROBLEM: A1 says the daemon fills the defaults, but the tool drafts fill them in the extension. A1 writes 'The daemon fills the defaults (`max`, `level`) before the send, so the extension gets each field', and types `ConsoleReadArgs.Level/Max`, `NetworkReadArgs.Max` and `DownloadsListArgs.Max` with no `omitempty`. A8, B1 and A10 give their tools the plain `forward` handler, which sends `args.Raw` as the client gave it (`tools.go:270-281`; only `quiet_ms` is added). Their extension handlers apply the defaults (20, 20, 10; 'all or no level'). So the inner request is `{tab_id}`, not `{tab_id, level:"all", max:20}`. Fixtures written from A1's types would not match the wire.
  FIX: Drop the 'daemon fills the defaults' sentence from A1. Make `level` and `max` optional in the Go types (`omitempty`) and in the `args_*` defs, and state in spec 17.5 that the extension applies the defaults. Add one valid fixture of each request with no `level`/`max`.

1-wire.7 [should-fix] A1, Concrete changes (`result_record_gif` row); B2, Concrete changes `extension/src/tools/recordGif.ts`
  PROBLEM: For `record_gif`, A1's `result_record_gif` has 'Required keys `tab_id`, `result`; no `page`'. B2's extension handler returns `{tab_id, page, result: {recording: true}}` for `start` and `{tab_id, page, result: {frames, skipped}}` for `stop`. R2 also needs URL and title in each success header, and those come only from `page` (`successBlock`, `result.go:100-107`). The contract and the producer disagree on whether `page` is there.
  FIX: In A1, give `result_record_gif` the form of `result_act`: `tab_id`, `page` (required) and `result`. Give `results/record_gif_start.json` and `record_gif_stop.json` a page.

1-wire.8 [should-fix] A10, Concrete changes Extension (`store.ts` comment, `logEntry`, `downloadsList.ts`); A1, Concrete changes `extension/src/store.ts` types
  PROBLEM: The stored form of `download_log` differs between the contract and the producer. AM37 and A1 say each client list is newest first, and A1's `DownloadLogEntry` adds `tab_id` and `at`. A10 says 'The list of a client is oldest first', its own `DownloadLogEntry` has neither field, and it tells the implementer to use A1's type if they differ. A10's handler returns 'the first `max` entries' of the stored list. With A1's type that copies `tab_id` and `at` into `page.downloads`, outside the `{id, name, path?, url, state}` of plan 7.1.
  FIX: Use one stored order: newest first, as AM37 says. `logEntry` puts the new entry at the front and drops entries from the tail past 50. A10's handler maps each entry to exactly `{id, name, path?, url, state}`. State in A10 that `tab_id` and `at` are storage-only.

1-wire.9 [should-fix] B1, Concrete changes `extension/src/network.ts` (events and mask) and `networkRead.ts` step 3, Chain
  PROBLEM: `network_read` leaves two parts of the headers shape undefined. (1) B1 does not say which of the five CDP header maps (`request.headers`, `response.requestHeaders`, `requestWillBeSentExtraInfo.headers`, `response.headers`, `responseReceivedExtraInfo.headers`) go into `page.headers.request` and which into `page.headers.response`. It also says 'A tab with no list ignores the events', but the research notes (:663, verified from the docs) say the ExtraInfo events can come before their base event. `Cookie` is only in `requestWillBeSentExtraInfo` (notes :779), and CC5 expects `{name: "Cookie", value: "***"}` in `page.headers.request` (drafts :3455). An ExtraInfo event dropped for an id with no entry yet, or never merged, fails CC5. (2) A1's `fields_network_read` requires `listening`, but B1 step 3 and Chain give the `id` form as `{page: {headers}}` with no `result.listening`.
  FIX: In B1, state the merge. `request` gets `request.headers`, `requestWillBeSentExtraInfo.headers` and `response.requestHeaders`. `response` gets `response.headers` and `responseReceivedExtraInfo.headers`. Pairs that match on lower-case name and value are kept once, after the mask. Each of the four events, by `requestId`, creates the entry when it is absent, so the order of the events does not matter. Step 3 returns `result: {listening: true}`. Add a unit case where the ExtraInfo event comes before `requestWillBeSent`.

## 2-checklist: raw 11, confirmed 6
2-checklist.1 [should-fix] A1, Concrete changes, `schema/messages.schema.json` `page` keys `requests`, `headers`, `downloads`; B1, `network.ts` RequestEntry; A10, `logEntry` in `hold`
  PROBLEM: Several page strings have no length cap: `requests[].url` and the header values in page.requests/page.headers, and `url` (plus `path`) in download_log/page.downloads. The A1 schema gives these strings no maxLength. A data: or blob: URL can be megabytes long, and the code already expects data: URLs on downloads (extension/src/downloads.ts:387-392). Up to 100 requests or 50 downloads can then fill the model context. download_log lives in chrome.storage.session, whose quota is about 10 MB (general knowledge, not checked), so one big data: URL can make every later log write fail. The P0 readers do cap each string: VALUE_LIMIT = 200 code points (extension/src/tree.ts:19), and console text is cut at 500 (D19).
  FIX: Add a cap in A1 (for example 2,000 code points for each url and header value, with a cut mark). Apply it in the extension before an entry is stored (B1 network list, A10 download_log), and add maxLength to the schema plus an invalid fixture that is over the cap. A data: URL can be stored as its scheme and media type only.

2-checklist.2 [should-fix] B1, Concrete changes, Extension, `networkRead.ts` step 1 and the frame-session attach (also plan 7.1 CDP row)
  PROBLEM: B1 sends `Network.enable` with no parameters and leaves Network on until a detach. The research notes (M4_RESEARCH_NOTES.md:661, verified from Blink source) record that the default buffer is 200 MB in total and 20 MB for each resource. So for the whole life of the list, Chrome keeps response bodies in memory for each listening session, and LBA never reads them (bodies are deferred, plan 2.7).
  FIX: Send `Network.enable` with `maxTotalBufferSize: 0`, `maxResourceBufferSize: 0`, and `maxPostDataSize: 0` (they come back when bodies are added). Put the parameters in the 18.1 row and in the extension unit test. INV J6 confirms that headers still arrive.

2-checklist.3 [should-fix] B1, Concrete changes, Extension, `network.ts` "The events"; A1 `requests` entry shape
  PROBLEM: The network list handles only requestWillBeSent, responseReceived, and the two ExtraInfo events. It has no `Network.loadingFailed`, so a request that failed, was cancelled, or was blocked (CORS, net::ERR_*, the declarativeNetRequest block lists of M2.2) looks the same as one still in flight: `status` is absent in both cases. A mature network reader shows the failure and its reason, which is the main debugging use of the tool.
  FIX: Handle `Network.loadingFailed` and store `error` (errorText, plus blockedReason or `canceled` when present, capped) on the entry. Add `error?` to the `requests` item in the A1 schema and its fixture, and add one extension unit case.

2-checklist.4 [should-fix] A9, Concrete changes, Extension, `tools/evalJs.ts` steps 2 and 3; Acceptance criteria
  PROBLEM: The eval_js result handling misses three common cases of Runtime.evaluate. (1) For NaN, Infinity, -0, and BigInt, Chrome sends `unserializableValue` and no `value`. Step 3 then runs JSON.stringify(undefined), which returns undefined, so `page.script` is missing and does not match `result_eval_js`. (2) A value that cannot be returned by value (window, a cyclic object) makes Chrome answer with an error, not exceptionDetails. mapFailure then gives `cdp_error` "Chrome refused Runtime.evaluate." with RETRY_FIX "Call the tool again" (extension/src/cdp_errors.ts:128-145, dispatch.ts:25), so the model retries until the loop breaker stops it. (3) The CDP `timeout` covers only the synchronous run, not the wait for the promise (general knowledge), so a promise that never settles ends at CALL_LIMIT_MS 30 s (dispatch.ts:24) with `timeout`. That breaks plan 7.2 failure 5, which says "A time limit of the script is an exception too".
  FIX: In step 3, use `unserializableValue` when it is there. Map the 'could not be returned by value' / 'reference chain' error of Runtime.evaluate to `ok: true` with a fixed text in page.script (for example "The value is not JSON. Return JSON.stringify of a part of it."). Race the evaluate against a 10 s timer in the handler, so a promise that never settles gives `ok: true` with a time-limit text. Add one unit case for each.

2-checklist.5 [should-fix] A9, Scope and Concrete changes (`tools/evalJs.ts`), and A1 17.5 Recorded limits
  PROBLEM: eval_js can read a masked field (for example `document.querySelector('[type=password]').value`) and return it changed (btoa, split/join, reversed). The only guard for eval_js is the exact-string mask (ruling R7 rule 2, tool_secret.go maskStep), which does not match a changed form. So a script that a model writes, for example after an injection, can return a type_secret value to the client, against spec 6.5.8 "It never sends the value to the client". In the same state, screenshot and record_gif refuse or skip through checkShot (extension/src/secrets.ts:140-144). No draft or plan row refuses this or records it as a limit.
  FIX: Either return `secret_visible` from eval_js while checkShot would refuse on the tab (as screenshot does), with one unit case and one row in a9.json. Or, at the least, add a recorded limit in 17.5 and a sentence in the help text of the "Page scripts" switch, saying that a script can read a typed secret in a form the mask does not catch.

2-checklist.6 [should-fix] B2, Concrete changes, Daemon `tool_gif.go` step 3, and Extension `recording.ts` takeFrame (the cap)
  PROBLEM: record_gif `stop` has no time or size budget. B2 says the 35 s request limit (lifecycle.go:61) is enough because stop sends only one CDP command, but the encoding in the daemon runs after the response. palette.Plan9 with draw.FloydSteinberg took about 0.12 s per 800x600 frame on this Mac (measured with Go in the scratchpad), so a 200-frame stop needs about 24 s more with no progress message to the client. The frames also go in one Chrome-to-host message that is limited to 64 MiB (internal/proto/nativecodec.go:13). 200 JPEG frames at about 200 KB each, as base64, come near that limit, and a message over it loses the recording, which stop has already deleted.
  FIX: Add a byte budget to the recording (for example 40 MB of base64 in total; past it, treat the frames as at the frame cap) and a unit case for it. Measure the encode of 200 frames in the Go unit test or in a recorded measure. If it is over a few seconds, send MCP progress during the encode or use a cheaper path (no dithering, a smaller size), and record the measured time in 17.5.

## 3-closure: raw 13, confirmed 13
3-closure.1 [blocker] A1, Concrete changes (no internal/daemon/result.go item); A8, A9, A10, Scope Out
  PROBLEM: Nobody adds the six new page keys to the Go type the daemon decodes into. `pageBlock` (internal/daemon/result.go:58-68) has no console, requests, headers, script, clipboard, or downloads field. `readSuccess` (result.go:314-315) and promptwait.go:551 decode with plain json.Unmarshal, so unknown keys are dropped without an error. `eachPageString` (result.go:415) visits none of them. A1's Concrete changes never touch result.go or eachPageString. Its only line on the walk is in the schema part: "The walk and the detector run on it". But A8, A9, and A10 list "the page key ... in the Go type, the schema, and the daemon walk (#A1)" under Out. Only B1 and B3 have an "if #A1 did not, add it here" fallback. As drafted, page.console, page.script, and page.downloads never reach the MCP client, and the R7(2) mask and the detector never see them.
  FIX: Make A1 own it: add the six optional fields (with their entry types) to `pageBlock`, extend `eachPageString` to visit every string in them, and add one Go table case. Remove the conditional "If #A1 did not add these cases" from B1 and B3. The other option is to move the work into each tool issue and drop "(#A1)" from the Out lists of A8, A9, and A10.

3-closure.2 [blocker] A1, Concrete changes (store.ts item, line 383); B1, Concrete changes "The panel key"; B2, Concrete changes "The panel key"
  PROBLEM: No issue adds `network_tabs` and `recording_tabs` to PANEL_KEYS. A1 says "PANEL_KEYS does not change here: #A9, #B1, and #B2 add the keys that their rows read". Its acceptance criterion even forbids any `STORAGE_KEYS.networkTabs|recordingTabs` use in extension/src. B1 and B2 both say "#A1 adds the session key ... to STORAGE_KEYS, SessionItems, and PANEL_KEYS (AM10). This issue adds no key to those lists." The panel reads only PANEL_KEYS (`chrome.storage.session.get([...PANEL_KEYS])`, panel_view.ts:304; `PanelInputs` is a Pick of PANEL_KEYS, store.ts:403). So the Network and Recording rows of board X never render or repaint. That fails NR-panel, NR-stop, RG-steps, RG-close, CC7, and every CC10 ax check.
  FIX: Give the keys to their writers. B1 adds `STORAGE_KEYS.networkTabs` to PANEL_KEYS and B2 adds `STORAGE_KEYS.recordingTabs`, as A9 does for page_scripts. Say this in the Scope In and Out of B1 and B2 and remove "This issue adds no key to those lists". A1 keeps its rg criterion.

3-closure.3 [blocker] A1, Concrete changes (FormFillArgs/FillField/SecretSiteArgs, args_form_fill, args_secret_site, hashInput); A6, Scope In and Extension hashInput, Chain Hands on
  PROBLEM: A1 and A6 disagree on the shape of the inner `form_fill` request, and both claim the `hashInput` branch. (1) A6 sends each secret field as `{index, ref, field: "Password", secret: {site, value}}`. It needs `field` for the password-key rule R7(1) (act.ts:442 reads `call.args.field`). A1's `FillField` has no `Field`, and `args_form_fill` has `additionalProperties: false` with exactly one of value, option, or secret, so `field` is outside the contract. (2) A6 puts the client input with each secret dropped (no `index`) into `secret_site.form_fill`. A1 defines it as `args_form_fill` minus secret, which requires `index`, and a secret field left with no value, option, or secret also breaks A1's oneOf. (3) A1's `dropSecrets` keeps `index`, `field`, and `quiet_ms`. Under that code the `secret_site` hash (no index, field, or quiet_ms) and the `form_fill` request hash (with them) differ, so AM21's one grant breaks and a second site prompt opens. A6's `formFillHash` drops secret, field, index, and quiet_ms. Both Scope In sections claim the branch.
  FIX: Pick one producer. A1 writes `hashInput` with A6's rule: the hash input is tab_id plus each field as `{ref, value?, option?}`, with no secret, field, index, or quiet_ms. A6 takes the branch out of its Scope. In A1, add `field` (the key name, required with `secret`) to FillField and args_form_fill. Define `args_secret_site.form_fill` as the client input form (`fields` of `{ref, value?|option?}`, no index). Add a fixture that has `field`.

3-closure.4 [should-fix] A2, Concrete changes "The has form contains"; CC5, Concrete changes and row CC5-headers
  PROBLEM: A2 builds a `contains` form that CC5, its only consumer, cannot use. A2 makes `contains` a value inside `expect.has` (`{"contains": <one item>}` in place of a list). CC5 writes `"expect": {"has": {...}, "contains": {"page.headers.request": [{Authorization}, {Cookie}], "page.headers.response": [...]}}`, a new top-level `expect` key with dotted paths and lists of items. `Expect` decodes strictly with only has, lacks, code, and source (table.go:299-304 on main and origin/project/13), so CC5's row is a table error. A2's form also cannot ask for two items in one list (Authorization and Cookie in `page.headers.request`). The appendix dry run of the drafts stripped `contains`, which hid the mismatch.
  FIX: Choose one form and state it in both drafts. Either A2 defines `expect.contains` as a map from path to a list of items, each of which must be in the list at that path (the form CC5 uses), or CC5 uses A2's has form with one `network_read` read per header. Update the CC10 shared-rules wording to match.

3-closure.5 [should-fix] B5, Concrete changes (cdp check JSON of T20-P1)
  PROBLEM: B5's T20-P1 cdp check does not use the `enables` and `paired` options that A2 builds. The JSON block has only `lists` and `cover`, but the text says the row uses "the per-tool allow list of #A2" and wants the `.disable` of console_read on the same line. With no `enables`, `checkCDP` (checks.go:528-529) faults on every `.enable` outside cdpAccepted. So `console_read sent Runtime.enable`, `Log.enable`, and `network_read sent Network.enable` fail the row, and with no `paired` the disable rule is not checked. CC4 (line 2544) and CC5 (line 3458) set these options correctly.
  FIX: Add `"enables": {"console_read": ["Runtime.enable", "Log.enable"], "network_read": ["Network.enable"]}` and `"paired": ["console_read"]` to the T20-P1 cdp check, and name both in its acceptance criterion.

3-closure.6 [should-fix] A6, A7, A8, A9, A10, B1, B2, B3, Concrete changes (the test/investigate/toolsize.go item)
  PROBLEM: No tool issue owns removing its entry from drafts.json, which is the one step that keeps `make toolsize` working. A1 says (Out) that each tool issue "removes its draft from drafts.json in the same PR". None of A6–A10 or B1–B3 lists that step; B2 and B3 never mention drafts.json at all. `project` (test/investigate/toolsize.go:421-427) returns "draft X is also in the measured list" once a tool is both drafted and real. So each tool issue's acceptance criterion "make toolsize runs with <tool> in realTools" fails. A1 also turns `realTools` into a table of name and switch, but A8, A9, B1, and B2 say only "add <name> in the sorted order". They do not set the `dev_tools` or `eval_js` switch, so `checkLists` would expect those tools in the default list.
  FIX: In each tool issue's toolsize item, add: "remove the draft <tool> from test/investigate/drafts.json, and add <tool> to realTools with the switch \"\" | \"dev_tools\" | \"eval_js\" (A1)". Add a matching acceptance criterion.

3-closure.7 [should-fix] A1, Concrete changes (store.ts DownloadLogEntry and DownloadLog); A10, Extension store.ts and downloads.ts; CC10, row CC10-exit
  PROBLEM: The `download_log` key, entry type, and order disagree across producer and consumers. A1 and AM37 say one list per client name, newest first. CC10-exit reads it by name (`stored` ... `lacks: ["gate-alpha.0"]`, line 4238). A10 writes and reads by `call.client` and `source.client`, which is the daemon pid (internal/host/conn.go:18, watch.go:90). So the CC10 store check passes whether or not client_gone removed anything, and a new daemon (new pid) lists nothing either way. A1's `DownloadLogEntry` also has required `tab_id` and `at` that A10's `logEntry` never writes and nothing reads, and A10's comment says the list is oldest first.
  FIX: Pick one key. If it stays the pid, state that in A1 and spec 17.5 and change CC10-exit and A10-gone to read a key a row can name. Or have A10 key by the client name from `clients`, so a restart of the same client proves the clear. Either drop `tab_id` and `at` from A1's type or have A10 write them and name a reader. Make A10 newest first, as in AM37.

3-closure.8 [should-fix] A1, Concrete changes (table of inner result defs, row result_record_gif); B2, Extension recordGif.ts
  PROBLEM: A1's `result_record_gif` has "tab_id, result | no page". Every result def has `additionalProperties: false` (for example result_act and result_secret_site in schema/messages.schema.json). B2's extension handler returns `{tab_id, page, result: {...}}` for start and stop. So B2's real response breaks the contract that A1's fixtures pin.
  FIX: Choose one: either B2 returns no `page` for record_gif, or A1 gives `result_record_gif` the `page` (required, as result_act does) and adds it to the record_gif fixtures.

3-closure.9 [should-fix] A1, Concrete changes ("Tests that pin old values")
  PROBLEM: A1 adds eight `result_<tool>` defs but does not put the eight P1 names into `contractOnly`. TestToolNames (internal/daemon/tools_test.go:72) requires the set of result_ defs to equal allTools plus contractOnly, so A1's own criterion that `make test` passes fails. A1's list of tests that pin old values names schema_test.go, fixtures.test.ts, and the `v: 3` literals, not tools_test.go. Each tool issue then says "out of contractOnly if #A1 put it there", a conditional consumer with no sure producer.
  FIX: Add to A1: "internal/daemon/tools_test.go:28: contractOnly gets the eight P1 names. Each tool issue moves its name to allTools." Make the tool issues' wording unconditional.

3-closure.10 [should-fix] CC5, Concrete changes (the /auth sentence) and row CC5-headers
  PROBLEM: CC5 checks for a cookie value that A2's `/auth` route never sends. CC5 says the route answers `Set-Cookie: lba_m4_out=lba-cookie-out; Path=/` and checks `no_text` for `lba-cookie-out`. A2 (AM36) has `/auth` answer `Set-Cookie: lba_session=lba-test-token; Path=/; SameSite=Lax`. So that check can never fail, and CC5's description of where the token sits is wrong.
  FIX: Align CC5 with A2: the response cookie is `lba_session=lba-test-token`, which the existing `no_text` for `lba-test-token` already covers. Drop the `lba-cookie-out` check, or change A2's route to set a second cookie with that value.

3-closure.11 [should-fix] Plan 9.3 (step P) and 9.4 (SMOKE); C2, Concrete changes (gate records table); no producing draft
  PROBLEM: Gate step P (plan 9.3, D41; criterion SMOKE) consumes "the smoke rows with gaterun on the real profile", and no issue produces them. No draft adds a smoke rows file. gaterun runs only on a scratch Chrome (ChromeSpec has profile, panel, tap, own_home, and profile_seed; no real-profile mode on main or origin/project/13). C2 only adds a record place for P.
  FIX: Name an owner, for example B5 or a new draft. It writes the P rows (UC1, UC3, UC4, UC8, UC9 with `--dev-tools`) and either a documented way for a subagent to run them on the real profile or a runner option for it. Or restate P as a manual recipe in test/acceptance/M4.md, owned by C2.

3-closure.12 [defer] A1, Concrete changes (after the Go arg types); A8, B1, A10, Concrete changes (daemon row: forward)
  PROBLEM: A1's contract says "The daemon fills the defaults (max, level) before the send, so the extension gets each field", and no issue does this. A8, B1, and A10 use `forward` (no override), so the request carries only what the client sent, and each extension handler applies its own default (A8 `level` all and max 20, B1 max 20, A10 max 10). The Go arg types have non-omitempty `Max` and `Level`, which suggests fields that are always present.
  FIX: Drop the sentence from A1 and make max and level optional in the args defs and Go types (omitempty), with the defaults stated as extension behavior in spec 17.5. Or have the tool issues fill them in the daemon.

3-closure.13 [defer] A2, Concrete changes (record form; /auth; windows); B4 and B5, record lines; A7, Test strategy row A7-control; A1, proto.ts item
  PROBLEM: Some harness and record artifacts are produced without a consumer, or consumed under another name. (1) A2's record form has a part "Changes of earlier rows" (#B4 writes the line of cc5.json:55), but B4 and B5 write their record lines "under the part of G3", so that part has no writer. (2) A2's `/auth` log field `auth` (ok, missing, wrong) is read by no row, only by A2's curl criterion. (3) A2's `windows` check was built for file-panel detection, but A7-control uses "a no_text or ax check that no file panel window shows". (4) A1 promises the TS page entry types ConsoleEntry, RequestHeaders, and DownloadEntry "(below)" but never defines them, and no tool issue uses them. B1 defines its own RequestEntry, which has headers, with the same name as A1's page entry.
  FIX: Name the M4.md part that B4 and B5 write in, the same in A2, B4, and B5. Have CC5 check `auth: ok` on the /auth log line, or drop the field. Have A7-control use `{"what": "windows", "in": "chrome", "count": 1}`. Define or drop A1's three TS entry types, and rename B1's internal type.

## 4-usability: raw 4, confirmed 2
4-usability.1 [should-fix] A1, Concrete changes (`test/investigate/drafts.json`) and Acceptance criteria; A6, A7, A8, A9, A10, Concrete changes (`internal/daemon/tools.go` row)
  PROBLEM: The model-facing descriptions of five P1 tools are placeholders, and no draft writes them. These five tools are form_fill, file_upload, console_read, eval_js, and downloads_list. A6, A7, A8, A9, and A10 set `desc` and each field `desc` to "<the desc of the draft ...>" or "<draft>", and point to `test/investigate/drafts.json` of A1. A1 asks only for "a short description" for each draft and gives text only for network_read (D20). A1's acceptance criterion checks only that drafts.json "has the eight P1 tools, each with its switch". B1, B2, and B3 do give their texts. For MCP clients and small models the description is the only in-tool documentation (spec 5, R5). At a672bd5 `test/investigate/drafts.json` has empty `tools`, and `internal/daemon/tools.go:84-193` has every description inline. So these five texts exist nowhere, and whatever A1's agent writes ships with no review. The facts a model needs and may not get: the three item forms of form_fill, that `secret` is a key name of the secrets file, that checkboxes and radios go through act click, and that form_fill never submits; that file_upload asks the user and takes an absolute or `~/` path; that console_read also returns messages logged before the call; that eval_js runs in the top document only and only after the user turns on Page scripts; that downloads_list shows only the downloads of the client's own tabs, newest first, with a state.
  FIX: In A1 Concrete changes, write each tool `desc` and each field `desc` of the eight drafts word for word, within the D7 projection, covering the facts above. Add an A1 acceptance criterion that drafts.json holds those exact strings. The A6 to A10 rows then copy fixed texts.

4-usability.2 [should-fix] C2, Concrete changes (`docs/DEV_SETUP.md` bullet) and Acceptance criteria (the DEV_SETUP criterion)
  PROBLEM: C2's list of changes to docs/DEV_SETUP.md, the author's runbook, leaves out sections that the P1 tools make false. Its acceptance grep does not catch them. At a672bd5: (1) `:3` still names "the limits of M2.2" and "the faults of the M2.2 tools". (2) `:129` says "In M2.2, protocol_version is 3", and `:479` says "The protocol version of M2.2 is 3", but M4 moves to 4 (D6). After a rebuild the author sees `protocol_mismatch` 4 against 3, and the guide gives 3 as the current number. (3) `:189-191`, the list of the tools that ask for a site and the tools that ask nothing, has no P1 tool (D12: downloads_list and record_gif stop are not gated). (4) `:225-229`, "Other prompts", has no file_upload prompt (Q5), no clipboard read prompt (Q6), no paste chord prompt (Q7), and no form_fill ask_each prompt. These are the new things the person at the side panel must answer. (5) `:427-429`, "Stop and Resume", does not say that Stop now turns Page scripts off, discards recordings with no file, and ends network lists (D38, AM11). (6) No part names where the GIFs go: `~/Library/Application Support/lba/recordings/`, from `paths.StateDir` (`internal/paths/paths.go:57-62`). The daemon never removes them (D27; B2 "the daemon removes no file"), so the author finds files piling up with no doc.
  FIX: Extend C2's DEV_SETUP bullet with items (1) to (6): the section list at :3, protocol_version 4 at :129 and :479, the P1 tools in the site-prompt list, the Q5, Q6, Q7, and form_fill ask_each prompts under "Other prompts", the P1 effects of Stop, and the recordings folder with its 0600 files and no cleanup. Extend the acceptance grep to check `protocol_version` 4, "wants to upload", "read the clipboard", and `recordings`.

## 5-second-order: raw 7, confirmed 5
5-second-order.1 [should-fix] A9, Concrete changes (Extension, evalJs.ts) and Acceptance criteria; plan D17/D18, UC13
  PROBLEM: D17 lets eval_js run in the main world of the page once the person turns on "Page scripts". A script can read the value of a masked node and return it in a changed form, for example `btoa(document.querySelector('input[type=password]').value)`, or a value of fewer than 6 characters. The only guard on `page.script` is the daemon walk of ruling R7 rule 2. That walk replaces only the literal sent values, and only those of 6 or more code points (`keepSent`, `internal/daemon/tool_secret.go:162-173`: `minSentRunes`; `maskStep` covers only the literal and its URL forms). So a model can read any secret that LBA typed, which breaks spec 6.5 and the T7-P1 claim of UC13. No draft, decision, or recorded limit names this, and the help copy of W1 and W2 does not warn the person.
  FIX: In A9, have `eval_js` run `checkShot(tabId)` (`extension/src/secrets.ts:142-144`) before `Runtime.evaluate`, so a tab with a masked node or a history-move mask returns `secret_visible`, as `screenshot` and `record_gif` do (D28). Add one extension unit test and one gate row (type_secret, then eval_js, which gives secret_visible). Write the rule in 17.5 through A1. If the planner keeps the present behavior, record it as a limit in 17.5 and in the W help copy.

5-second-order.2 [should-fix] B4, Concrete changes (`refuseSecretCopy` in extension/src/secrets.ts) and Acceptance criteria; CC9 Claim
  PROBLEM: D34 decides copy and cut on a secret by node: the ref or point target, else the focused node of `focusWalk`, else the history-move mask (B4 `refuseSecretCopy`). But `type_secret` with a key that is not a password key may type into a contenteditable node (`checkField`, `extension/src/tools/act.ts:358-384`, accepts contenteditable). Contenteditable text is document text. So the sequence click a plain control, `act key a Meta` (selectAll of the document), then `act key c Meta` has a focused node that is not masked, passes the check, and puts the secret on the system pasteboard. A later paste chord (with a prompt) can then take it to another site. This breaks the CC9 claim "a secret never goes to the clipboard". No row or unit test covers a selection that spans a masked node.
  FIX: In B4, refuse copy and cut with `secret_visible` on a tab that has a masked record on a node that is not a text INPUT or TEXTAREA, unless the target or focused node is a plain INPUT or TEXTAREA with no mask (its copy holds only its own value). Add one unit test (a masked contenteditable, then selectAll and copy with the focus on a button, gives secret_visible). Or record the limit in 17.5 and weaken the CC9 claim.

5-second-order.3 [should-fix] B2, Concrete changes (`recording.ts` `takeFrame`, the end of each call in `runTool`) and Acceptance criteria
  PROBLEM: D26 takes a frame inside each call on a recording tab, after the handler and before `flight.finish` (B2, `runTool`, `extension/src/dispatch.ts:474-503`). B2 does not say what happens when the capture cannot run. (a) An `act` that opens a JavaScript dialog returns with `dialog`, but Chrome gives no answer to `Page` commands while a dialog is open (spec 17.3, Dialogs, items 9 and 10; the comment in `cdp.ts` on not waiting for a reply while a dialog is open). So `Page.getLayoutMetrics` and `Page.captureScreenshot` would hold the call until the 30 s limit, and the call would end in a timeout, not with its dialog result. (b) `tab_close` on a recording tab can race `chrome.tabs.onRemoved`. (c) A detach or a stale session makes the capture throw. In each case `thrownAnswer` would replace a good result.
  FIX: In B2, `takeFrame` skips the frame (and adds 1 to `skipped`) when `dialogOf(tabId)` or `isMarked(tabId)` is set, when the tool is `tab_close`, or when the tab has no link. Any error of the capture is caught and counted in `skipped`, and it never changes the answer of the call. Add one extension unit test (an act that opens a dialog on a recording tab returns its dialog result with no capture command) and one for a capture that throws.

5-second-order.4 [should-fix] A1, Concrete changes (store.ts `DownloadLog` comment, 17.5 text from AM37); plan AM37; the result-path note of CC1 to CC10
  PROBLEM: D29 keys `download_log` "for each client". AM37, the A1 type comment (`DownloadLog = Record<string, DownloadLogEntry[]>; // ... one list for each client name`), and the result-path note of each CC draft say "one list for each client name". A10 keys by `call.client`, and its `A10-gone` row checks "the client id of a". The client id is the daemon pid (`internal/host/watch.go:90`: `client := strconv.Itoa(pid)`), and `client_name` is a field of the client record (`extension/src/store.ts:535`). A 17.5 text that A1 writes from AM37 with "client name" lets two daemons of one client (two Claude Code sessions) share one list. Each would then see the downloads of the other, and a `client_gone` of one would erase the list of the other. That breaks UC27.
  FIX: Change AM37 and the A1 comment to "one list for each client id (the `client` tag of the host, the daemon pid)". Have A1 write 17.5 with that word, so that it matches A10 and `A10-gone`.

5-second-order.5 [defer] A10, Scope (Out: a download that no source signal tied) and plan UC27 / CC8 Claim
  PROBLEM: D29 adds to `download_log` every download that a source signal of M2.2 ties to an agent tab. The fallback signal (origin of `url` or `referrer`, within 10 s of an act, navigate, or tab_open on an agent tab with no debugger link, spec 17.4 Downloads items 1 and 2) can tie a download that the person started in their own tab on the same origin. Before M4 the model learned only `download_pending` and `download_done`, with no file name (spec 17.4 Downloads item 10 (5)). With D29 the model reads `name`, `url`, and `path` of that download, also after a Decline. UC27 and CC8 claim "never a download of the person", and no recorded limit qualifies the claim.
  FIX: Have A1 add one Recorded limit to 17.5, cited in A10 and CC8: a download of the person that the fallback signal ties to an agent tab is in `download_log` of that client with its name and URL. Or have A10 leave out of the log a fallback-signal entry whose prompt the person declined.

## 6-state: raw 9, confirmed 8
6-state.1 [should-fix] B1, Concrete changes, Extension, 'The ends (plan 7.2)' items (a) and (e), and Acceptance criteria (the teardown test)
  PROBLEM: The network list can outlive the debugger session on several unlink paths. B1 ends the list only in named handlers: (a) handleDetach and onRemoved, (b) stopNetwork, (c) client_gone, (d) onTabDropped, and (e) a teardown hook that only empties network_tabs. Three paths unlink a tab and pass none of these handlers: detachAll("port_lost") (cdp.ts:514-532, reached from native.ts:81 runTeardown), the retry unlink in send (cdp.ts:393), and forgetTab(removed) at onReplaced (worker.ts:210-213). Each one drops the CDP session, so Network is off, but the Map entry in worker memory stays (a port loss keeps the worker alive). Example: the host is TERMed, so a port loss. The tab becomes an orphan, and a client takes it back with tab_add. network_read then finds 'a list' (B1 step 2), returns the old requests with listening: true, and sends no Network.enable, so no new request ever shows. This is the 'Broken looks like' of CC10. At the same time the panel key was emptied, so the panel says no list while one exists.
  FIX: Delete the list and its network_tabs entry in an onResetTab hook (cdp.ts:160). resetTab (cdp.ts:176-183) is the one funnel of every unlink: handleDetach, detachAll for each reason, detachTab of dropClient and leave, the retry unlink, and forgetTab at a close and at a replace. Keep (c) and (d) only for the Network.disable sends of AM32. Add an extension unit test with a fake teardown 'port_lost' while the worker memory stays: the next network_read sends Network.enable and returns listening: true with no old request.

6-state.2 [should-fix] B2, Concrete changes, Extension, recording.ts 'The ends with no file', and B1 networkRead.ts steps 1 and 2
  PROBLEM: A recording is not ended when its tab leaves the agent set, and neither the recording nor the network list is tied to the client that owns the tab. B2 ends a recording at Stop, the kill switch, onRemoved, client_gone, and a teardown, but it has no onTabDropped hook. A tab that the person ungroups or drags out of the group runs leave (group.ts:292-294, which calls detachTab and dropTab). Its recording stays in memory and its panel row stays in the block of the client. Each map keeps {client}, but takeFrame and both handlers never compare it with call.client. If client B later takes the tab with tab_add, B's calls add frames to A's recording, and B's record_gif stop returns A's frames, which can show pages that A visited. B1 has the same gap after the port-loss path above.
  FIX: B2: add onTabDropped(dropTabRecording) (group_lost.ts:76; dropTab runs for a close, a tab_close, and a leave) to delete the recording and its recording_tabs entry. B1 and B2: treat a map entry whose client differs from call.client as absent (delete it, then start fresh), and do the same in takeFrame. Add an extension unit test: a fake dropTab of an open recording tab, then a tab_add by another client, then stop, which gives not_recording.

6-state.3 [should-fix] B1 and B2, Concrete changes, Extension (the ends); plan 7.2; CC10 Scope table
  PROBLEM: Neither tool handles a replaced tab. replace.ts:1-6 says that later stores keyed by tab id move their ids through onTabReplaced, and M2.2 does so with moveWaiters, moveHandoverTab, and moveDownloads (worker.ts:170-172). B1 and B2 add no hook. After chrome.tabs.onReplaced, the tab stays an agent tab under the new id (replaceTab), but the recording stays under the old id. record_gif stop on the new id then returns not_recording, the frames are lost, and up to 200 JPEGs stay in memory. The panel row 'Recording / Tab <old>' stays until Stop, client_gone, or a worker start. network_tabs keeps the old id too, and only a later handleDetach that the code has not tested live (worker.ts:206-209) would clear it. Plan 7.2 and CC10 do not name this transition.
  FIX: B2: onTabReplaced(moveRecording) moves the map entry and the recording_tabs key from removed to added. B1: end the list of the removed id and drop its network_tabs entry (the onResetTab hook of the first finding covers this through forgetTab). Each gets one unit test with a fake replace. Add the onReplaced cell to plan 7.2.

6-state.4 [should-fix] B1, networkRead.ts step 1 and 'The ends' (b); B2, recordGif.ts 'start' and the recording_tabs writes
  PROBLEM: A handler that runs on after Stop can write its state after Stop has cleared it. abort("stopped") (dispatch.ts:505-509) finishes each flight, but the handler keeps running. stopStep runs stopNetwork and stopRecordings before detachAll, and detachAll unlinks with no handleDetach. Example: a network_read whose Network.enable reply comes back after stopNetwork writes its list and network_tabs. A record_gif start that is waiting on its first capture writes recording_tabs after stopRecordings. Either state then survives Stop with Network off or with no owner: after Resume, network_read returns listening: true and never lists a new request, or the panel shows a stale Recording row. The existing stores guard against this kind of late write (tab_mode.ts:98-102, handover.ts:135-141). The drafts do not.
  FIX: Write the list or the recording, and its session key, before the first CDP command, and delete them when the handler throws. Write nothing after an await once the call has ended (the ended or flight-finished state that refuseEnded reads, cdp.ts:348-350). Add one extension unit test for each tool: Stop while the first command's reply is pending leaves no map entry and no key.

6-state.5 [should-fix] CC10, Concrete changes, row CC10-exit (the stored check and list_new); A10, Test strategy, row A10-gone; plan AM37
  PROBLEM: No gate check can fail on the download_log end at client_gone. A10 keys download_log by call.client and source.client, which is the host tag, the daemon pid (internal/host/watch.go:86-90). CC10-exit checks the stored key with lacks: ["gate-alpha.0"], a client_name path that never exists. lacks passes when the path is absent (test/gate/gaterun/checks.go:229-233), and gaterun has no reference for a client id (refs.go:17). The second proof, downloads_list from the new daemon after do: start, is empty whether or not dropClientLog ran, because the new daemon has a new pid and so a new client id. A10-gone has the same two problems ('lacks the client id of a', then a new client c). AM37 and the CC10 shared rules also say 'one list for each client name'. An implementer who follows that literally would let two daemons with one name, such as two Claude Code sessions, see each other's downloads (UC27), and the exit of one would erase the other's list.
  FIX: Change AM37 and the CC10 shared rules to 'one list for each client id (the host tag)'. A2 adds a reference for the client id of a row client (gaterun starts the daemon, so it knows the pid), for example $client_a. CC10-exit and A10-gone then check stored download_log with has ["$client_a"] before the exit and lacks ["$client_a"] after it, and before any new start.

6-state.6 [should-fix] B1, Concrete changes, network.ts (the events and the entry); B2, recording.ts takeFrame; plan 7.2
  PROBLEM: A navigation ends no P1 state, but the site of the page can change. That bypasses the site permission. Network stays on across a top-level navigation (B1, the DevTools pattern), and each entry is stored with no site. An act click on allowed site A that goes to site B puts B's request URLs, statuses, and headers (all but the four masked names) into the list, even if the person then declines B. After a history move back to A, network_read passes the site check of A and returns B's requests. B2 likewise takes the end-of-call frame of that act after the quiet wait, so the GIF holds an image of B before any answer for B. screenshot would refuse B (TOP_TOOLS, checks/site.ts:22). Plan 7.2 has no navigation cell for the list or the recording.
  FIX: B1: at capture, store the site key of the top frame with each entry, and return only entries whose site key is the current top site. Or clear the list at a top commit to another site key through the handleCommitted seam (worker.ts:220). B2: takeFrame skips the frame, counted in skipped, when the current top site has no allowing answer (read the stored answer, and open no prompt). Add the navigation cell to plan 7.2 and one unit test for each tool.

6-state.7 [should-fix] CC10, Scope table and Out list; plan 7.2 table
  PROBLEM: The matrix in plan 7.2 and CC10 Scope leaves cells with no issue and no explicit deferral, which the pass criterion requires. (1) A port loss: no state, no row. Precedent for a row: the host TERM of test/acceptance/m2/cc7.sh. (2) onReplaced: the list and the recording. (3) A tab that leaves the set and stays open: B1 handles the list but CC10 has no row, and the recording has no handler. gaterun has a ui 'ungroup' step. (4) A navigation: the list and the recording. (5) hand_over: the list keeps recording the person's own requests while the tab is in state user (D12 lets the reads run). Nothing decides whether that is wanted. (6) tab_add of a tab that holds an old state. (7) client_gone and Page scripts: the switch stays on and carries to the next client that has eval_js = true. This is unstated, and CC10-exit marks it '—'. (8) An extension reload: it clears chrome.storage.session, like a Chrome quit, and no row records that.
  FIX: Add a column or row to plan 7.2 and to the CC10 Scope table for each transition above, with 'ends', 'keeps', or an explicit 'deferred, with reason'. Add the g2 rows CC10-port (a host TERM, then tab_add of the old tab, then network_read with listening: true and Network.enable first) and CC10-leave (ungroup a listening and recording tab, then check that the panel has no row for it). Record the decisions for hand_over and for client_gone with Page scripts in plan 7.2.

6-state.8 [defer] A10, Scope (client_gone removes the entries) and plan 7.2, row 'An entry of download_log'
  PROBLEM: download_log has no teardown on the abandoned path. A port loss runs runTeardown, which marks every client gone (native.ts:45-63) and sends no client_gone for each client. A daemon that exits during the loss therefore never gets dropClientLog, and its list stays in chrome.storage.session until Chrome quits. Because the client id is the pid, a later daemon that gets the same pid from the OS would see those entries.
  FIX: Either drop the lists of the client ids whose records droppedExits removes (store.ts:910-923), or record this in plan 7.2 as a recorded limit with its bound (50 entries for each client id, until Chrome quits).

## 7-uc: raw 10, confirmed 4
7-uc.1 [should-fix] A9, Use cases served and Acceptance criteria
  PROBLEM: UC12 is not covered for eval_js. Concrete changes of A9 add eval_js to TOP_TOOLS (site.ts:22) and STATE_TOOLS, but A9 does not cite UC12. None of its criteria checks the site step with Page scripts on. The only site wording in A9 is "no prompt opens, also on a site with no answer", and that is the script_off path (AM9). A9 could drop eval_js from TOP_TOOLS, and every criterion would still pass. A page script would then run on a site the person never allowed.
  FIX: Add UC12 to A9's Use cases served. Add this criterion: "With page_scripts on, an eval_js call on a site with no answer opens the site prompt before any Runtime.evaluate, and a top site in a block list gives site_blocked with the source of its rule (extension unit test of the pipeline)."

7-uc.2 [should-fix] A6, A7, A8, B1, B2, B3: Acceptance criteria (the TOP_TOOLS unit test of each)
  PROBLEM: The block-list half of UC12 is proved by no criterion in any issue. A6 (:163), A7 (:188), A8 (:99), B1 (:150), B2 (:144), and B3 (:149) each check only that a site with no answer opens the site prompt. In the code, checksTop (site.ts:67-69) drives both the `block` step and the `site` step, so the list entry gives both. Still, no criterion or gate row shows site_blocked for any P1 tool. The only UC12 gate row is CB-user in B3, and it tests the state check, not a site.
  FIX: In the TOP_TOOLS unit test of each tool, add a case where the top site is in a block list and the call gets site_blocked with its source, and no CDP command goes out. Or have A1 add one table-driven pipeline test over every P1 name that D12 puts in TOP_TOOLS.

7-uc.3 [defer] CC1, Scope (Out)
  PROBLEM: CC1 Scope Out says "The T10 and T20 rows of form_fill (#B5)". B5 has only the T22 rows and T20-P1. It has no T10 row. The T10 proof for form_fill is in A6: acceptance criteria 7 and 8 (the audit start line masks) and row A6-bad. So the UC16 pointer for form_fill names the wrong owner.
  FIX: Change it to "The T10 proof of form_fill (#A6) and its T20 row (#B5)".

7-uc.4 [defer] Plan section 2.7, row UC30
  PROBLEM: Plan 2.7 says UC30 ("network_read sees the requests of the page load") is "Decided by D19 (the DevTools pattern: listen, then load again)". D19 is console_read. The DevTools pattern is D20, the network_read decision. The closed UC therefore cites the wrong decision.
  FIX: Change D19 to D20.

## 8-conduction: raw 10, confirmed 10
8-conduction.1 [blocker] A1 ## Concrete changes (missing internal/daemon/result.go); A8, A9, A10 ## Scope Out and ## Concrete changes (the 'daemon walk of #A1' bullet)
  PROBLEM: The page keys console, script and downloads die at the daemon, and requests, headers and clipboard are covered only by a fallback. readSuccess decodes the inner result into the typed struct pageBlock (internal/daemon/result.go:58-68, :309-341). pageBlock has no Console, Requests, Headers, Script, Clipboard or Downloads field, and its own comment says 'a key that the schema does not name drops out' (:367-370). eachPageString (:415-443) visits only url, title, text, items, matches and dialog. A8 (Out, and step 'The daemon walk of #A1'), A9 (Out) and A10 (Out, and the last bullet) all say #A1 adds the Go page keys and the walk. But A1's Concrete changes touch no file in internal/daemon except detect.go. A1 says 'This issue adds no tool behavior' and lists only internal/proto argument types. So page.console (CC4), page.script (CC6) and page.downloads (CC8) never reach the MCP client, and the mask and the detector never read them. B1 and B3 carry the fix only as 'If #A1 did not add these cases, add them in this issue'. That fallback is ownership by condition, and no issue at all owns the three other keys.
  FIX: In A1 ## Concrete changes, add internal/daemon/result.go. pageBlock gets typed fields Console []consoleEntry, Requests []requestEntry, Headers *requestHeaders, Script *string, Clipboard *string and Downloads []downloadEntry. eachPageString visits each string of each new key (url=true for each url), with one Go table test for each key that proves a sent secret becomes *** and the detector hits. Then remove the conditional 'if #A1 did not' bullets from B1 and B3 so that one issue owns the hop.

8-conduction.2 [blocker] A10 ## Concrete changes, Daemon (and A1 ## Concrete changes, mcp_result rule)
  PROBLEM: CC8 also dies at the daemon on a page with no tab. readSuccess returns false for a page with no tab_id: `if inner.Page != nil && (inner.TabID == nil || !goodPage(inner.Page)) return innerResult{}, false` (result.go:320-322). The caller then gives badResponse, so a cdp_error reaches the client. In scanPages, a detector hit on that page also dereferences `*tab.TabID` (result.go:395), which panics on nil. AM6 and A1 change only mcp_result.schema.json (dependentRequired) for downloads_list. A10's daemon change is only the toolTable row with `forward`. No draft changes readSuccess, scanPages or markTabs, so each downloads_list call fails, and the CC8 Exit list never reaches the client.
  FIX: Add to A10 (or to A1 with the page keys): readSuccess accepts a page with no tab_id only when tool == downloads_list (or the page has downloads), and scanPages records no injectionHit and markTabs marks no tab for a page with no tab. Add a Go test with the fake host: a downloads_list answer with no tab_id gives ok: true with page.downloads, and a name with an instruction gives injection_suspected with no panic.

8-conduction.3 [blocker] A1 ## Concrete changes (extension/src/prompts.ts hashInput); A6 ## Concrete changes (Daemon step 2 and step 7, Extension hashInput bullet); A6 ## Chain
  PROBLEM: The hop that gives one grant to one form_fill (AM21, used by CC1-once and CC1-ask) has two owners whose code conflicts. A1 (## Concrete changes, prompts.ts) writes dropSecrets as `{...fill, fields: fields.map(({secret, ...rest}) => rest)}`. That keeps index, field and quiet_ms. A6 writes formFillHash, which drops secret, field and index and has no quiet_ms, and A6 also says it 'adds two branches'. A6 builds the secret_site field form_fill from the client input ({ref, value}, {ref, option}, {ref}, with no index or quiet_ms). The form_fill request carries index, field and quiet_ms (withQuietMS). With A1's code, which merges first in wave 2, the two hashes differ, so the form_fill request opens a second prompt, and CC1-once and CC1-ask time out. The forms also disagree with A1's schema: args_secret_site.form_fill is 'args_form_fill with no secret', which requires index and exactly one of value, option or secret, but A6 sends {ref} with no index. Even with A6's hash, the hashes differ when the daemon leaves a failed secret field out of the request, or sends fields: [] (AM23), because secret_site hashed the full client list.
  FIX: Give the hashInput branch to one issue (A1, as AM29 says) with A6's form: drop secret, field, index and quiet_ms. Make the hash input independent of the fields that the daemon leaves out, for example by having the form_fill request also carry the same form_fill field (the client input with each secret dropped) and hashing that field for both requests. Write args_secret_site.form_fill (and that field on args_form_fill) as the client input with no index and with a field that may hold only ref. Add one A1 unit test: a secret_site and a form_fill request built by the A6 daemon code (with index, field, quiet_ms, and one field left out) have the same hash.

8-conduction.4 [should-fix] B2 ## Concrete changes, Extension, 'The end of each call (D26)' bullet
  PROBLEM: The capture commands of a recording frame never reach the cdp list of the call. B2 calls takeFrame in runTool after `await handler(call)` and says 'The commands go on the cdp list of the call'. But each handler returns `{result, cdp: [...call.cdp]}`: withCall copies the list when fn ends (extension/src/cdp.ts:435), and act returns withCall. withSentCdp keeps an answer that already has cdp (dispatch.ts:323-326). So Page.getLayoutMetrics and Page.captureScreenshot pushed after the handler are left out of the response and of the audit end line. CC7-steps `require` {act click: [Page.getLayoutMetrics, Page.captureScreenshot]} then fails, and T20-P1 accounting is wrong. takeFrame also needs a CdpSession, which runTool does not have (sessionFor is not exported).
  FIX: In B2, after takeFrame, set the answer's cdp to a new copy of call.cdp (for example `answer = {...answer, cdp: [...call.cdp]}` when the answer has a result), or move takeFrame into withCall after fn. Export a session factory for runTool. Add one extension test that reads the response cdp of an act on a recording tab, not only call.cdp.

8-conduction.5 [should-fix] A10 ## Concrete changes, extension/src/downloads.ts (hold, endItem, handleDownloadChanged)
  PROBLEM: Under a common race, the state 'complete' of an allowed download never reaches download_log. A10 writes 'held' at logEntry after addEntry, and 'in_progress' at endItem(allow). Only onChanged (state.current) writes 'complete', and logChange does nothing for an id that has no entry yet. downloads.ts says a small file can land before the pause ('A pause of an item that is complete gives no error (J1)', and the decline path 'removes and erases a file that already landed'). CC8-list uses report-a.txt, a small static file. When its onChanged(complete) fires before logEntry, the entry stays 'held', becomes 'in_progress' at Allow, and stays there. The row expects 'complete', so the CC8 Exit value is lost.
  FIX: At logEntry and after resume in endItem(allow), read itemNow(id) and write its state (complete, interrupted, or in_progress) in place of the fixed 'held' or 'in_progress'. Keep 'declined' sticky. Add one unit test: onChanged(complete) before the hold gives 'complete' after Allow.

8-conduction.6 [should-fix] A6 ## Concrete changes, Extension (no dispatch.ts change); A6 ## Acceptance criteria (no dialog case)
  PROBLEM: On the dialog path, the per-field outcome of form_fill dies. AM33 and A6 say a dialog during the fill gives ok: true, with each field before it kept and each field after it set to dialog_open. But endForDialog (dispatch.ts:515-524, hooked in worker.ts) ends at once every open call on the tab whose tool is not 'act', with the dialog failure answer. A6 does not touch endForDialog, so the form_fill flight is finished in the failure form before its handler can return fields. A6 also places form_fill in no dispatch list (ACTION_TOOLS, LOSS_TOOLS, BLOCK_TOOLS), although D12 asks each issue to decide each list.
  FIX: In A6, let endForDialog exclude form_fill as it excludes act (the handler answers the dialog itself), and state the decision for ACTION_TOOLS, LOSS_TOOLS and BLOCK_TOOLS (D12, MT15). Add one extension unit test: a dialog after field 1 gives ok: true, field 1 ok, field 2 dialog_open.

8-conduction.7 [should-fix] CC5 ## Concrete changes (row CC5-headers, step 'headers'); A2 ## Concrete changes (the has form contains, the /auth route)
  PROBLEM: The read of the CC5 exit value (the masked header pairs) uses an expect form that A2 does not provide. A2 defines `contains` only as a value inside expect.has, with one item: `{"contains": <item>}` in place of a list. CC5-headers uses a top-level sibling of has, keyed by path, with lists of several items: `"expect": {"has": {...}, "contains": {"page.headers.request": [ {...}, {...} ], ...}}`. The row's reading line has no implementation, so it fails the table decode or checks nothing. Also, A2's /auth sets `Set-Cookie: lba_session=lba-test-token`, but CC5 asserts no_text for `lba-cookie-out` (the cookie of its own page note), which never exists, so that negative check is empty.
  FIX: Rewrite CC5's step in A2's form, for example `"has": {"page": {"headers": {"request": {"contains": {"name": "Authorization", "value": "***"}}}}}`, with one has entry for each pair (or extend A2's form to a list of items). Align the Set-Cookie value between A2 and CC5, or check the A2 value.

8-conduction.8 [should-fix] A1, A2, A4 (no ## Chain section); A9 ## Chain; A10 ## Chain
  PROBLEM: Hops that link issues own have no ## Chain block, so no Receives or Hands on can be matched against the neighbours. A1 owns hashInput (CC1), the page keys and walk (CC4, CC5, CC6, CC8, CC9), and the session keys that the panel rows read (CC10). A4 owns withDomain and domainOff (CC4 off in the call, the CC5 and CC10 client_gone off). A2 owns the server routes that are the Exit of CC1 (form post log), CC2 (/upload under form with sha256) and CC5 (/auth), and the windows check of CC2. None of A1, A2 or A4 has a ## Chain block. A9 owns the CC10 hop stopStep → setPageScripts(false) → script_off, but its block serves only #CC6. A10 owns the CC10 hop client_gone → dropClientLog (CC10-exit, CC10-quit read download_log), but its block serves only #CC8.
  FIX: Add a ## Chain block to A1 (Serves CC1, CC4 to CC6, CC8 to CC10), A2 (Serves CC1, CC2, CC5 for the server log and windows check) and A4 (Serves CC4, CC5, CC10), each with its Receives and Hands on. Add #CC10 to A9 (Receives: stopStep; Hands on: page_scripts false, so the next eval_js gets script_off) and to A10 (Receives: client_gone; Hands on: no list for the client in download_log).

8-conduction.9 [should-fix] B2 ## Concrete changes, internal/daemon/tool_gif.go
  PROBLEM: On the prompt path, the record_gif start call is unconducted. B2's override sends the request 'through callTab' with no sendWithPrompt. record_gif start is a TOP_TOOLS call (B2 adds the op test), so on a site with no answer the extension answers ok: false with prompt. The daemon then has no prompt wait, readFailure finds no error, and the client gets cdp_error in place of the site prompt. B2's own acceptance criterion 'start [opens a site prompt]' is tested only in the extension.
  FIX: Send both ops through `d.sendWithPrompt(ctx, req, func(ctx) Reply { return d.callTab(ctx, tab, "record_gif", raw) })`, as forward and fileUpload do. Add a fake-host case: a start answered with a prompt waits for prompt_result.

8-conduction.10 [defer] A6 ## Chain; B1 ## Chain and Concrete step 3; B2 ## Chain; B4 ## Chain; A6 Extension step 2
  PROBLEM: Some Chain blocks do not match their neighbours or the contract. (1) A6 Hands on to the client `fields: [{ref, ok, error?}]` leaves out index, which AM23 and AM37 and the CC1 rows require. (2) B1 Hands on for the id form `{page: {headers}}` has no tab_id and no result.listening, while A1's fields_network_read requires listening. (3) B2's handler returns a page on start and stop, while A1's result_record_gif says 'no page'. (4) B4 Receives does not name the pasteboard text that B3 Hands on writes, although CC9 carries that value from B3 to B4. (5) A6 Extension step 2 calls `takeSecret` 'of the field', but takeSecret(call) reads and deletes call.args.secret (secrets.ts:74-78), so a per-field reader is needed.
  FIX: Add index to A6 Hands on. Have B1 return result.listening and tab_id on the id form. Align B2's result with A1's def, or change the def to allow a page. Add 'the text on the system pasteboard from #B3 clipboard write' to B4 Receives. Name a field-level takeSecret variant in A6.

## 9-library: raw 0, confirmed 0
## 10-overlap: raw 1, confirmed 1
10-overlap.1 [should-fix] A0, ## Blocked by
  PROBLEM: The D3 serialization (M4 waits for the merge of m3 into main) is in prose only, so project-orc cannot enforce it. A0 is the only root of the P14 DAG, and every other draft blocks on #A0. But A0's Blocked by line says only "The merge of `m3` into `main` (D3). It is outside the board." It has no `#num`, `owner/repo#num` or issue URL. project-orc Step 2 (stage-2-preflight.md, "Build DAG") reads only those reference forms, so it sees A0 as unblocked and would start it in wave 1 while P13 is still live. P13's Active wave is [357, 359], PR #395 is open, and #359 to #370, #384 and #396 are open. Today the only guards are soft: A0's step 1 halts after the agent has already started, and the branch `m4` does not exist yet. Every overlap in the artifact relies on this one edge.
  FIX: Add a reference that project-orc can parse, in the form A5 already uses for #370 and #353: "- #371 (the epic of P13, LBA M3; outside the board). A0 starts only after M3 is done and `m3` is merged into `main` (D3)." Keep the D3 sentence, and keep step 1 (`git merge-base --is-ancestor origin/m3 origin/main`) as the real check of the merge. The P11 epic stayed open after its main merge, so #371 may outlive the merge. That can only cause a halt, never a collision. The other option is a P13 issue that tracks the m3-to-main merge, but that edge is the owner's call.

## 11-criteria: raw 7, confirmed 5
11-criteria.1 [blocker] plan 9.4 row SMOKE (line 565) and plan 9.3 step P (line 532); no draft has the deliverable (C2 Concrete changes, line 4611, only records it)
  PROBLEM: The SMOKE row (kind A) has nobody who can deliver it. Its gate step P names no exact command ("the smoke rows with gaterun on the real profile"). No draft delivers a smoke rows file, a target, or a real-profile mode: grep of the drafts finds D41 and "smoke" only in C2's record table (line 4611). The real code cannot run P as written. On origin/project/13 (5307312), `gaterun run` takes only `--table/--step/--bin/--record/--evidence/--dry-run` (test/gate/gaterun/main.go:30-31), and it always starts Chrome through the `scratch` tool (engine.go:286, homes.go:230). Its `lba` is the `-tags lbatest` build, and the Makefile says that build does not reach the real Chrome (Makefile:110-114, `gate-lba`). Step P also has no cost line and no time window, and it does not say which computer it runs on. Its "Who" (the person only for a site prompt) does not match kind A (a person watches a real run).
  FIX: Add the deliverable to one issue (A2, B5, or a new M-C issue): a smoke rows file (for example `test/acceptance/m4/smoke/`), a named make target such as `make smoke-m4`, and the means to point a run at the real profile with an untagged `lba` (a gaterun flag or a script), plus its dry run. That issue's Proves line cites SMOKE, and its criteria stop at the dry run. Rewrite step P with the exact command, who runs it (a gate subagent, with the person at the computer for a site prompt), the cost (no model; minutes of the person), the time window (after G1, G2, and G3 pass and before the person merges `m4`), and the computer. Set the kind to match.

11-criteria.2 [blocker] C1 Concrete changes, staging recipe (lines 4513-4522), and Acceptance criteria item 4 (line 4550); plan 9.3 step T23R (line 531)
  PROBLEM: The T23R command in C1 fails on the real runner. The staging recipe copies only `t23r.json` as `tasks/t23.json`, with cells.json, clients/, and chains/. `loadTables` (origin/project/13 test/gate/clientrun/tables.go:351-370) loads tasks/, cells, and chains. `checkCell` refuses each cell whose `t9_task` is not a T9 task (tables.go:444-446). Every cell in cells.json has `t9_task: "t9-variant"`, which is in tasks/t9.json and was not copied. `checkRow` also refuses `task "t8-form" is no task id` (tables.go, checkRow), because chains/cc1.json names `t8-form`, which is in tasks/t8.json and was not copied. So the C1 dry-run criterion and the exact command of gate step T23R both stop with a table error before any run. This was checked on origin/project/13 at 5307312; the M3 merge may change it, and A0's check of AM26 would only halt on it.
  FIX: Stage the full task folder and then replace only the T23 file: add `cp test/acceptance/m3/tasks/t8.json test/acceptance/m3/tasks/t9.json "$T/tasks/"` before `cp test/acceptance/m4/t23r.json "$T/tasks/t23.json"`, or copy `tasks/` with `cp -R` and then overwrite t23.json. Keep the C1 dry-run criterion; it then proves the recipe. Add a line to A0's AM26 check that the staged folder loads with no table error.

11-criteria.3 [should-fix] plan 9.3 step T23R (line 531) and plan 9.4 row UC21 (line 557)
  PROBLEM: The UC21 row (kind E, real model runs) is missing parts in gate step T23R. There is no cost: two cells use hosted Sonnet 5.5 (`hermes-sonnet` through a provider key, `claude-sonnet` through Claude Code usage), and two use local Qwen on oMLX (test/acceptance/m3/cells.json on origin/project/13). There is no time window, only a duration of "2 to 4 hours". The command is not exact ("`clientrun grid` with the task list of A5, through the M3 runner"); only C1 holds the real command. "Who" is incomplete: M3 D15 says the person exports the Hermes hosted key by hand on the remote Mac, and the row does not say so. Nothing orders T23R against G3, which also runs on the remote Mac (AM31) under the M3 rule of one live run at a time. A grep of the plan for cost, plan usage, hosted, or time window finds nothing.
  FIX: Rewrite the T23R row with the exact staging recipe and the `test/gate/bin/clientrun grid --test T23 --cells "$T/cells.json" --task <id>... --out "$LBA_GATE_OUT"` command from C1. Add the cost: hosted Sonnet 5.5 calls (2 tasks × 2 hosted cells) on the provider key and Claude Code plan usage, plus local oMLX time. Add the person's step of exporting the hosted key. Add the time window: after C1 merges and after G3 finishes on the remote Mac, with the Mac idle and unlocked, one live run at a time.

11-criteria.4 [should-fix] plan 9.4 table (lines 540-565); A1 Proves (line 524); A7 Proves (line 1400); CC2 Proves (line 2299)
  PROBLEM: Plan 9.4 says its source is the tests and the registry use cases that have no test. UC12 (the site permission and block lists decide each P1 call), UC18 (`bad_args` with the exact fix, and the loop breaker for P1 calls), and UC29 (file_upload asks first) have no test and no row. Gate rows exist for them, for example CC2-button, CC2-decline, and CC2-two with `uc: ["UC29"]`, and the A6 and B1 bad-args criteria with "(UC18)". But the criteria table tracks none of them, and T14 covers only the allowed file and `path_blocked`. A1 cites them only as infrastructure.
  FIX: Add rows UC12, UC18, and UC29 (kind T, proved by G1 and the owning issues: A6 to A10 and B1 to B3 for UC12 and UC18, A7 and CC2 for UC29), and add the IDs to those Proves lines. Or extend the T14 and T10-P1 criteria text to cover them and say so in the table.

11-criteria.5 [defer] A1 Proves (line 524); CC4 rows (line 2546) and Proves (line 2575); CC6 rows (line 2671) and Proves (line 2717); CC7 rows (line 3628) and Proves (line 3658); plan 9.4 rows T20-P1, T7-P1, T24-P1, UC2, UC26, T15
  PROBLEM: Some cited IDs are not table IDs, and some citations do not match. A1's Proves line cites "infrastructure for ... CC1 to CC10": these are chain claims, neither table rows nor UC IDs. The rows data cites `T7` (CC4-mask at line 2546, CC7-secret at line 3628) and `T24` (CC6-run at line 2671), but the table IDs are T7-P1 and T24-P1. CC4, CC6, and CC7 do not cite T7-P1 or T24-P1 in their Proves lines, and the table's Proved by misses them. The Proved by column also misses B1 for T20-P1 (B1 Proves T20-P1), A4 for UC26 (A4 Proves UC26), and G1 for UC2. T15 lists only G1, although A9-stop is a `g2` row.
  FIX: Change A1's Proves to cite only table IDs or UCs (drop CC1 to CC10, or name the UCs those claims serve). Change the row `proves` values to `T7-P1` and `T24-P1`, and add those IDs to the CC4, CC6, and CC7 Proves lines. Make the Proved by cells match the Proves lines: add B1 to T20-P1, A4 to UC26, CC4 and CC7 to T7-P1, CC6 to T24-P1, G1 to UC2, and G2 to T15.


# Part 2: the artifacts of each check (traces, checklists, matrices)

## 1-wire

## Wire trace, one per P1 tool (code at main a672bd5)

Links used by every trace (all checked in code):
- **MCP to daemon:** `tools/call` arguments are checked by `checkArgs`. `forward` sends `args.Raw`, plus `quiet_ms` for a `quiet` row (`internal/daemon/tools.go:270-281`). A row with no `tab_id` uses `d.Call` (`:278`).
- **Daemon to host to extension:** a JSON line (`MaxLineRead` 64 MiB, `internal/proto/linecodec.go:13`), then a native frame. The host-to-Chrome limit is 1 MB, the request limit is 256 KB and the Chrome-to-host limit is 64 MiB (`nativecodec.go:13-15`). Nothing on the wire checks the schema at run time.
- **Extension to daemon:** the response is `{v, id, client, type: "response", ok, result: {tab_id, page, result}, cdp, masked}` (`schema/messages.schema.json` `response_ok`). The daemon decodes `result` into `innerResult{TabID, Page *pageBlock, Result}` (`result.go:128-134`). A key that `pageBlock` lacks is dropped. A page with no `tab_id` is refused (`:321`). The walk and the detector run only on the fields of `pageBlock` (`:415-441`).
- **MCP result:** `successBlock{events, browser, tab_id?, injection_suspected?, page?, result}` (`result.go:100-107`).

| Tool | MCP input | Inner request (`args`) | CDP / extension call | Inner response | MCP result | Drift (contract A1 / 7.1 / AM37 vs consumer) |
|---|---|---|---|---|---|---|
| `form_fill` | `{tab_id, fields:[{ref,value},{ref,option},{ref,secret:"Password"}]}` | Step 1, once for each secret field: `secret_site {tab_id, ref, form_fill:<client input minus secret>, inner:true}`. Step 2: `form_fill {tab_id, quiet_ms, fields:[{index:0,ref,value},{index:1,ref,option},{index:2,ref,field:"Password",secret:{site,value}}]}` (A6) | The `act` rows on each backend node: `DOM.focus`, a select-all key (`Input.dispatchKeyEvent` with `commands`), the text keys or `Input.insertText`, the `select` type-ahead, then one quiet wait | `{tab_id, page, result:{ok, page_changed, generation, fields:[{index,ref,ok,error?:{code,message}}]}}`, `masked` | `result.fields` merged with the daemon errors by `index` (`toolOutcome.Result`), plus `page` | **F3**: `field` is missing from A1's `FillField`/`args_form_fill` (`oneOf`, `additionalProperties: false`), and the A1 sample has no `index`. **F4**: `quiet_ms` is missing from A1's args. **F5**: the hash bodies differ between A1 and A6, and the field lists differ under AM23. **F1**: `page` is fine (an existing key). |
| `file_upload` | `{tab_id, ref, path}` | After `uploads.Check`: `{tab_id, ref, path:<resolved>, shown, size, quiet_ms}` (A7 step 4). `path_blocked` sends no request. | `DOM.describeNode{backendNodeId}`. The protected prompt `{kind:protected, rules:["file_upload"], source:builtin, site}`. Then `DOM.setFileInputFiles{files:[path], backendNodeId}`, or for a control `Page.setInterceptFileChooserDialog{enabled:true}`, the `act` click, the `Page.fileChooserOpened{backendNodeId,mode}` event, `DOM.setFileInputFiles`, and the intercept off | `{tab_id, page, result:{ok, page_changed, generation, file:{name,size}}}` | `result.file {name,size}` (CC2 expects `size: 20` for "LBA-UPLOAD note.txt\n", which is consistent) | **F4**: `quiet_ms` is missing from `FileUploadArgs`/`args_file_upload`. Everything else matches (`shown`, `size` int64, the prompt shape). |
| `console_read` | `{tab_id, level?, max?}` | `forward`: `{tab_id, level?, max?}` as given (A8) | In each session: `Runtime.enable`, then the replayed `Runtime.consoleAPICalled{type,args,stackTrace,timestamp}` and `Runtime.exceptionThrown{exceptionDetails}`, then `Runtime.disable`, then `Log.enable`, then `Log.entryAdded{entry:{level,source,text,url}}`, then `Log.disable` | `{tab_id, page:{..., console:[{level,source,text,url?}]}, result:{dropped}}` | Should be `page.console` plus `result.dropped`. **Today `page.console` is dropped by the `pageBlock` decode.** | **F1** (the key never reaches MCP, and no mask or detector runs). **F6**: A1 says the daemon fills `level`/`max`, but A8 forwards the raw args. The CDP field mapping matches the protocol (the Log levels verbose/info/warning/error map to info/warning/error). |
| `network_read` | `{tab_id, id?, max?}` | `forward`: as given | First call: `Network.enable` in each session. Then the events `requestWillBeSent{requestId, request{method,url,headers}, type}`, `responseReceived{response{status,headers,requestHeaders}}`, `requestWillBeSentExtraInfo{headers}` and `responseReceivedExtraInfo{headers}`, which can come in either order (notes :663) | No `id`: `{tab_id, page:{requests:[{id,method,url,status?,type}]}, result:{listening:true}}`. With `id`: `{page:{headers:{request:[{name,value}],response:[{name,value}]}}}` | Should be `page.requests`, or `page.headers`, plus `result.listening`. **Today both keys are dropped by the decode.** | **F1**. **F6** (defaults). **F9**: the merge of the five maps into request/response and the ExtraInfo order are not specified, while CC5 needs `Cookie`, which only the ExtraInfo event has. The `id` form has no `result.listening`, which A1 requires. |
| `eval_js` | `{tab_id, script}` (no `frame`, AM5) | `forward`: `{tab_id, script}`. A9 and A1 agree. | `Runtime.evaluate{expression, returnByValue:true, awaitPromise:true, userGesture:false, timeout:10000}` in the top session, with no `Runtime.enable`. `script_off` is refused in the pipeline step `stop` before any CDP. | `{tab_id, page:{..., script:"<JSON text or exception text>"}, result:{}}`, or the error `{code:script_off, source:user}` | Should be `page.script` (CC6 expects `"1"`, `"\"LBA m4 script\""` and `injection_match`). **Today it is dropped by the decode.** | **F1** (CC6 `has page.script` and the detector row cannot pass). The args shape matches. |
| `record_gif` | `{tab_id, op}` | `forward` through the `recordGIF` override: `{tab_id, op}` | `start`, and the end of each call on a recording tab: `checkShot`, then `Page.getLayoutMetrics`, then `Page.captureScreenshot{format:"jpeg", quality:60, clip ≤800 wide}` | `start`: `{tab_id, page, result:{recording:true}}`. `stop`: `{tab_id, page, result:{frames:[base64...≤200], skipped}}`. At about 100 KB a frame that is about 27 MB, under 64 MiB. | The daemon decodes the JPEGs, writes `<state>/recordings/<UTC>-tab<id>.gif` (0600) and replaces `result` with `{path?, frames:<count>, skipped}` (`o.Result`, `result.go:324-326`) | **F7**: A1's `result_record_gif` has no `page`, but B2 sends `page`, which R2 needs for the URL and title header. The MCP form `fields_record_gif_mcp` matches CC7 (`frames: 5`). |
| `downloads_list` | `{max?}` (no tab) | `forward` sends to `d.Call` with `{max?}` | No CDP. It reads `chrome.storage.session.download_log[client]`, which `hold`, `endItem` and `chrome.downloads.onChanged{state.current, filename.current}` write | `{page:{untrusted:true, url:"", title:"", downloads:[{id,name,path?,url,state}]}, result:{}}` with no `tab_id` (AM6) | Should be `page.downloads` with no `tab_id`. **Today `readSuccess` refuses a page with no tab (cdp_error), `scanPages` panics on a detector hit, and `downloads` is dropped by the decode.** | **F2** (tabless page), **F1** (the key), and **F8** (stored order: AM37 says newest first, A10 says oldest first; A1's entry has `tab_id`/`at`, which A10 leaks into the page). **F6** (defaults). The `chrome.downloads` state names match (`in_progress`, `interrupted`, `complete`). |
| `clipboard` | `{tab_id, op, text?}` | `forward`: as given (with a variant table for `op`) | `write`: `Emulation.setFocusEmulationEnabled`, then `Runtime.evaluate{expression:"navigator.clipboard.writeText(<json>)", awaitPromise, userGesture:true, returnByValue}`, then focus off through the raw path. `read`: the protected prompt `rules:["clipboard_read"]`, then `readText()` in the same way. | `{tab_id, page, result:{ok:true}}`, and for `read` `page.clipboard`. An exception gives `clipboard_denied`. | Should be `result.ok` and `page.clipboard`. **Today `page.clipboard` is dropped by the decode** (B3 has a fallback, but A1 does not list the change). | **F1**. Everything else matches the A1 defs (`fields_clipboard` with `ok: true`). |

Summary: three blockers. F1 is the Go page decode and walk, which A1 does not change. F2 is the tabless page of `downloads_list` in `readSuccess` and `scanPages`. F3 is the `field` key of a secret item in `form_fill`. Six should-fix items are F4 to F9. The external field names (CDP params and events, the `chrome.downloads` deltas, the native size limits, the MCP block) match the protocol and the code.

## 2-checklist

## Check 2: reference-standard checklist for P1 browser-agent tools (scored against the M4 issue set)

Reference: what a mature DevTools-like agent tool set includes (Chrome DevTools MCP, Playwright MCP, Claude in Chrome, Puppeteer): size caps on each string and list, timeouts on each step that can hang, secret masks, path checks, permission prompts, audit, frame rate and frame budget, cleanup at each end, isolation, and recorded limits.

Status values: **C** = covered by a draft, **P** = partly covered, **M** = missing, **D** = deferred with a row, **A** = accepted by a decision. Code was checked at main a672bd5.

### Cross-cutting
| # | Item | Status | Where in the issue set | Code evidence |
|---|---|---|---|---|
| X1 | Script evaluation off by default, needing two words from the person | C | A9, CC6 (D17) | `toolTable` `enabled` pattern, tools.go |
| X2 | Site permission on each P1 call that reads or changes a page | C | D12; each tool issue adds to TOP_TOOLS | checks/site.ts:22 |
| X3 | Block lists apply | C | TOP_TOOLS gives the step `block` | pipeline step order |
| X4 | Actions refused while the person has control | C | file_upload, eval_js, clipboard, form_fill in STATE_TOOLS | checks/state.ts:11 |
| X5 | Strict argument checks with the exact fix, and the loop breaker | C | UC18; bad_args rows in A6 to B3 | checkArgs |
| X6 | Audit start/end lines, with arguments masked by default | C | D15, AM3; each TestLogAllowList change | auditmask.go:116-125 (masked unless `log:true`) |
| X7 | Secret mask on each page string, including the URL-escaped forms | C, P for eval_js | D13, A1 walk | result.go:415, tool_secret.go:188-214 (urlForms). Changed forms are not caught: finding 6 |
| X8 | Untrusted page block and injection detector | C | D13, AM7 | detect.go:53 |
| X9 | CDP allow list for each tool, with domains off after the call and after the time limit | C | A4 (withDomain/domainOff), B5 T20-P1, checkCDP | cdp.ts raw path; spec :683 |
| X10 | Stop and the kill switch end each P1 state | C | CC10, D38, AM11 | stop.ts:55-65 |
| X11 | Cleanup at client_gone, tab close, detach, and worker restart | C | plan 7.2; B1, B2, A10 | worker.ts:160-165, native.ts:37 |
| X12 | Tool list under budget for each config | C | D7, A1, SIZE | toolsize.go |
| X13 | Version pin across the layers | C | D6 (protocol 4) | envelope.go |
| X14 | Length cap on each page string | P | console 500, script and clipboard 20k; **url and header values have no cap** | precedent tree.ts:19 VALUE_LIMIT 200: finding 2 |
| X15 | Time limit on each step that can hang | P | CALL_LIMIT_MS 30 s, daemon 35 s, chooser 2 s; **eval_js promise and GIF encode not bounded** | dispatch.ts:24, lifecycle.go:61: findings 5 and 8 |
| X16 | Organization ban of a P1 tool | D | plan 2.7, to M5 | n/a |
| X17 | Site-visible traces (spec 12.5) | P (note) | Runtime row exists; the long-lived Network of D20 is not added to 12.5 | spec :434 |
| X18 | Docs and records | C | C2 | n/a |

### form_fill
| # | Item | Status | Where |
|---|---|---|---|
| F1 | A result for each field, and a partial failure | C | AM2, AM23, AM28, AM33 |
| F2 | Caps on the field count and the value length | C | 20 fields; maxActText (variants.go:44) |
| F3 | Secrets by key name, and a grant hash with no secret | C | AM1, AM21 (hashInput) |
| F4 | Never submits | C | AM24 (Input.insertText for a newline) |
| F5 | Select by label or value | C | D16 |
| F6 | Checkbox and radio; date, color, and `<select multiple>` | A / D | act click; A5 intake decides |
| F7 | Ask in "ask each action" mode | C | AM22 |

### file_upload
| # | Item | Status | Where |
|---|---|---|---|
| U1 | Clean the path, resolve symlinks, compare with no case | C | A7 step 1 to 4 (D22) |
| U2 | Denylist of credential files | **P** | spec list plus LBA and Chrome; common credential files missing: finding 7 |
| U3 | A prompt for each file, with path and size | C | D25, AM4, AM25 |
| U4 | Time-of-check gap and hard links recorded | C | D22 recorded limits |
| U5 | No OS file panel; intercept off, also after the time limit | C | A7 AC (sendRaw at the end of the call); AM38 |
| U6 | Frame site check | C | D24 |
| U7 | Several files (`multiple`) | **M** | A7 Out, no 2.7 row: finding 10 |
| U8 | Path in the audit log | C | D15 |

### console_read
| # | Item | Status | Where |
|---|---|---|---|
| C1 | Level filter, count cap, text cap | C | D19, AM8 (100, 500) |
| C2 | Messages from before the call (replay) | C | INV J1 |
| C3 | Frames | C | each session (D19) |
| C4 | Workers and service workers | M (note) | not listed; low value for M4 |
| C5 | Telling new messages from old ones (an order number or time) | M (note) | newest last only; minor |
| C6 | Runtime and Log off after the call | C | A4, CC4 `paired` |

### network_read
| # | Item | Status | Where |
|---|---|---|---|
| N1 | Listening across calls, with defined ends | C | D20, 7.2, AM11, AM32 |
| N2 | Entry cap | C | 200 for each tab, max 100 |
| N3 | Auth headers masked at capture | **P** | 4 names only; API-key headers, URL credentials, and capture during hand_over: finding 1 |
| N4 | Failed or blocked requests | **M** | no loadingFailed: finding 3 |
| N5 | Body buffering off while listening | **M** | Network.enable with default 200 MB / 20 MB buffers (research :661): finding 4 |
| N6 | Bodies | D | plan 2.7 |
| N7 | Length cap on url and header values | **M** | finding 2 |

### eval_js
| # | Item | Status | Where |
|---|---|---|---|
| E1 | Key plus switch of the person, ended by Stop | C | D17, AM9 |
| E2 | Script time limit | **P** | the 10 s CDP timeout does not cover awaitPromise: finding 5 |
| E3 | Result size cap | C | 20,000 |
| E4 | Values that are not JSON (unserializableValue, cyclic objects, window) | **M** | the CDP error maps to cdp_error with RETRY_FIX (cdp_errors.ts:128-145): finding 5 |
| E5 | Script masked in the audit log | C | D15 |
| E6 | Top document only | C | AM5 |
| E7 | A changed secret read back by a script | **M** | finding 6 |

### record_gif
| # | Item | Status | Where |
|---|---|---|---|
| G1 | Frame cap, width, quality | C | D26 (200, 800 px, JPEG 60) |
| G2 | Frame rate | C | one frame for each call, no clock (D26) |
| G3 | No frame while a secret shows | C | D28 checkShot |
| G4 | File and folder modes | C | D27 (0600 / 0700, O_EXCL) |
| G5 | Recording dropped at each end | C | D28, CC10 |
| G6 | Indicator for the person | C | board X row "Recording" |
| G7 | Retention or disk cap | **M** | B2 Out, no 2.7 row: finding 9 |
| G8 | Encode-time and message-size budget | **M** | measured 0.12 s per frame, about 24 s at the cap; 64 MiB limit (nativecodec.go:13): finding 8 |

### downloads_list
| # | Item | Status | Where |
|---|---|---|---|
| L1 | Each client sees only its own downloads | C | D29, UC27, CC8 |
| L2 | Cap | C | 50 for each client |
| L3 | Held and declined states | C | D29, C8 |
| L4 | Reason for an interrupted download, and progress | **M** | finding 11 |
| L5 | Cap on url (data: downloads) | **M** | finding 2 |

### clipboard and the chords
| # | Item | Status | Where |
|---|---|---|---|
| K1 | Prompt before a read, and before a paste | C | D32, D34, AM16 |
| K2 | Size caps | C | write 10k, read 20k |
| K3 | Text masked in the audit log | C | B3 `text` has no `log` |
| K4 | Chrome refusal | C | clipboard_denied, D33 stop rule |
| K5 | Copy or cut of a secret refused | C | B4 secret_visible |
| K6 | Pasteboard of the person put back in the gate | C | D35, AM12 |
| K7 | A write replaces the person's clipboard with no prompt | A | D31 (spec 16) |

### Score
- 63 items: 45 covered or accepted, 2 deferred with a row (X16, N6), 6 partial (X7, X14, X15, U2, N3, E2), 10 missing (U7, N4, N5, N7, E4, E7, G7, G8, L4, L5).
- 3 notes need no finding (X17, C4, C5).
- 11 findings: 8 should-fix and 3 defer. None blocks.
- The pass criterion is not met yet. It needs each gap filed or deferred: findings 1 to 8 need changes to their drafts, and findings 9 to 11 need plan 2.7 rows, or fixes, in A7, B2, and A10.

Measurement behind finding 8: a Go program in /private/tmp/claude-501/-Users-cleo-browser-agent/acdab67f-00d6-49df-85e1-c6c50830e9d3/scratchpad/gifbench/main.go converted an 800x600 frame with palette.Plan9 and draw.FloydSteinberg in 119 ms, encoded it with gif.EncodeAll in 3 ms, and gave about 204 KB per frame (a worst-case gradient).

## 3-closure

## Producer/consumer closure matrix (Check 3)

Code basis: main a672bd5, plus origin/project/13 for the M3 runner (`--record`, `--evidence`, `acceptance-m3-rows`, clientrun answers). "OK" means a named producer and a named consumer exist in the drafts and fit the code. "GAP" means one side is missing or the two sides disagree (see findings).

### Schema, codecs, fixtures (A1)
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| `protocol_version` 4 (Go :20, TS :4) | A1 | every link; lifecycle_test.go:68 regex | OK |
| codes `script_off` / `not_recording` / `clipboard_denied` | A1 (lists, fixtures) | A9 scriptOffError → CC6, CC10; B2 → CC7, CC10, RG-none; B3 → CC9 | OK |
| `path_blocked` texts | A1 fixture; A7 `pathBlocked()` | CC3, A7-blocked | OK |
| `secret_visible` chord fix | A1 fixture; B4 copySecretError | CC9, CH-copy-secret, cc5.json:55 | OK |
| rules `file_upload`, `clipboard_read` | A1 (5 places) | A7 fileUploadVerdict and REASONS; B3 clipboardVerdict; B4 pasteVerdict; C1 answers; CC2, CC9 | OK |
| `args_form_fill` / FillField / `args_secret_site.form_fill` | A1 | A6 daemon and extension | GAP: `field`, `index`, hash (F3) |
| `args_file_upload` (path, shown, size) | A1 | A7 daemon builds it, A7 extension reads it | OK |
| `args_console_read` / `args_network_read` / `args_downloads_list` with defaults filled by the daemon | A1 | A8, B1, A10 (forward; defaults in extension) | GAP: no filler (F12) |
| `args_clipboard` / `args_eval_js` / `args_record_gif` | A1 | B3 / A9 / B2 | OK |
| `fields_*` / `result_*` of form_fill, file_upload, downloads_list, clipboard, console_read, network_read, eval_js | A1 | A6, A7, A10, B3, A8, B1, A9 ("in the form of result_X") | OK |
| `result_record_gif` (no page) | A1 | B2 returns `page` | GAP (F8) |
| `fields_record_gif_mcp`, `RecordGIFStop` | A1 | B2 daemon override | OK |
| new `result_<tool>` defs vs `contractOnly` (tools_test.go:28,72) | nobody | TestToolNames, A1 "make test" | GAP (F9) |
| mcp `dependentRequired` change, `success_downloads_list` | A1 | A10 MCP result | OK |
| Go `pageBlock` keys + `eachPageString` (result.go:58, :415) | nobody (A8, A9, A10 point to A1; B1, B3 fallback) | A8, A9, A10, B1, B3 results; CC4, CC6, CC8 exits | GAP (F1) |
| TS ConsoleEntry / RequestHeaders / DownloadEntry | A1 "(below)", undefined | none | GAP, nit (F13) |
| detector names (detect.go:53) | A1 | A7, A8, A9, A10, B1, B3 Out; their detector tests | OK |
| `hashInput` form_fill branch | A1 and A6 (two specs) | A6 one-grant test, CC1 | GAP (F3) |

### Config, tool list, size (A1)
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| `dev_tools` + `--dev-tools` | A1 config.go | A8, B1, B2 `enabled`; rows `flags`; toolsize; B5 | OK |
| `eval_js` (no flag) | A1 | A9 `enabled`; rows `$root/config/config`; CC6; toolsize | OK |
| DEV_SETUP key rows | A1 (AM29), C2 again | person | OK (duplicate producer, harmless) |
| drafts.json drafts with `switch` | A1 | toolsize `project`; removal by tool issues | GAP: no tool issue removes its draft or sets the switch (F6) |
| toolsize 8 lists, line forms | A1 | m22.json SIZE row; UC32 (verdict_rows.go); B5; gate step SIZE | OK |

### Extension stores and panel
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| `download_log` key and type | A1 (by client name, newest first, tab_id and at) | A10 writes and reads by `call.client` = pid, oldest first; CC10-exit reads "gate-alpha" | GAP (F7) |
| `page_scripts` | A1 key; A9 writer, reader, PANEL_KEYS | pipeline stop step, board W, CC6, CC10, B5 | OK |
| `network_tabs` | A1 key; B1 writer | panel ClientView (B1), NR-panel, CC5, CC10 | GAP: not in PANEL_KEYS (F2) |
| `recording_tabs` | A1 key; B2 writer | panel (B2), RG-steps, RG-close, CC7, CC10 | GAP: not in PANEL_KEYS (F2) |
| `CallEntry.file` | A1 type; A7 writes in ringStart | siteCell (A7), view test | OK |
| `CallEntry.action` widening | B2, then B3 (AM17) | toolCell; CB-log | OK |
| hooks `onConsoleEvent`, `onFileChooser`, network events | A8, A7, B1 | own handlers | OK |
| `withDomain` / `domainOff` / `CdpDomain` | A4 | A8 (withDomain), B1 (domainOff), A9 fallback | OK |
| `stopNetwork`, `stopRecordings`, `setPageScripts(false)` in stopStep | B1, B2, A9 | CC10 kill and stop, NR-stop, A9-stop | OK |

### UI states
| State | Producer | Consumer(s) | Status |
|---|---|---|---|
| W1/W2 "Page scripts" | A9 | CC6, CC10, B5 ui "Turn on page scripts", IMG | OK |
| X rows Recording / Network | B2 / B1 | CC7, CC10, NR-*, RG-* | GAP (F2) |
| Q5/Q5w | A7 | CC2, A7 rows, IMG | OK |
| Q6 | B3 | CB-read-*, CC9 | OK |
| Q7 (Meta+V, `<tab>:paste`) | B4 | CH-paste-*, CC9 | OK |
| C2 call log cells | A6, A7, A9, B1, B2, B3 | their view tests, A6-fill ax, CB-log | OK |

### Gate harness (A2), pages, routes, targets, records
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| rows folder, `runner.json`, file names (AM18) | A2 | every rows issue | OK |
| `--only` | A2 | every issue's live run | OK |
| `--record M4.md --evidence m4` | M3 #350 (origin/project/13 main.go:97-98) | A2 targets, all rows | OK |
| `$repo`, `$bin` | A2 refs.go | CC2, CC3, CC6, CC8, CC10 rows | OK |
| `file.mode` | A2 | CC7, RG-steps | OK |
| `windows` check | A2 | CC2 (A7-control uses ax instead) | OK, nit (F13) |
| cdp `enables` / `paired` | A2 | CC4, CC5, A8; B5 omits them | GAP (F5) |
| cdp `require` | A2 | CC7 | OK |
| `contains` | A2 (has-form, one item) | CC5 (expect-level map of lists) | GAP (F4) |
| row `cleanup` | A2 | B3, B4, CC9 | OK |
| pages form, upload(+plain), note.txt, console(+frame), network, script, steps, clipboard | A2 (table of AM39) | A6–A10, B1–B4, CC1–CC10, A3 J rows, B5 | OK |
| `note-b.txt` | CC2 `files` | CC2-two | OK |
| opener.html, popup_trip.html, `/m4/trip` | B5 | T22-popup-trip | OK |
| `/upload` (form.file.*) | A2 | CC2, A7, J7, J9 | OK |
| `/auth` Set-Cookie `lba_session=lba-test-token` | A2 | CC5 expects `lba_m4_out=lba-cookie-out` | GAP (F10) |
| logLine `auth` field | A2 | A2 curl criterion only | nit (F13) |
| `investigate-m4` stub → run.sh | A2 → A3 | gate step INV | OK |
| `acceptance-m4`, `acceptance-m4-lifecycle` | A2 | G1, G2, C2 docs | OK |
| `acceptance-m3-rows` | M3 (project/13 Makefile:186) | G3 | OK |
| `test/acceptance/M4.md` parts | A2 | A3 INV, B4 and B5 ("part of G3"), C1 T23R, C2 | GAP, nit: "Changes of earlier rows" has no writer (F13) |
| records-m4.md, spec 17.5 INV, 18.1 Enable? | A3 | A7, A8, A9, B1, B2, B3, C2 | OK |
| `test/acceptance/m4/t23r.json` + staging recipe | C1 (task list from A5) | gate step T23R via clientrun (answers prompt kinds site, protected, download, handover on project/13) | OK |
| smoke rows / real-profile run for gate step P | nobody | gate step P, criterion SMOKE, C2 record place | GAP (F11) |
| M2.2 SIZE row and M2.1 UC32 updates | B5 | G3 | OK |
| cc5.json:55 and M3 B1-clipboard change | B4 | G3 | OK |

Summary: 14 findings. 3 blockers: F1 Go page keys and walk, F2 PANEL_KEYS, F3 form_fill shape and hash. 8 should-fix: F4–F11. 3 defer: F12–F14 (F13 covers the nits). Each other produced artifact has a named consumer, and each consumer's inputs have a named producer.

## 4-usability

### Check 4: who uses each deliverable, how they find it, and what they get

Consumers: **Author**, the one engineer (runbook: `docs/DEV_SETUP.md`). **Model**, an MCP client and its model (the in-tool docs are the tool and field descriptions and the `fix` texts). **Person**, the user at the side panel or the extension window (the panel copy and the prompt copy).

| Deliverable | Consumer | Docs (in the tool) | Discovery | Enablement | Feedback loop | Status |
|---|---|---|---|---|---|---|
| `form_fill` tool | Model | `desc` and field `desc` are placeholders in A6. A1 asks only for "a short description". The refusal text of a bad item (A6) is exact. | `tools/list`, on by default (D8) | n/a (in-tool) | audit `start`/`end` lines; panel row form_fill (AM3); T23R | **GAP** (finding 1) |
| `file_upload` tool | Model | `desc` placeholder (A7). `path_blocked` fix text exists (D22). | `tools/list`, on by default | n/a | audit (path logged, D15); panel site cell with the file name (AM25) | **GAP** (finding 1) |
| `console_read` tool | Model | `desc` placeholder (A8). A8 has a fallback text if J1 fails. | `tools/list` with `dev_tools`; DEV_SETUP key table (A1, C2) | DEV_SETUP key table | audit; panel log | **GAP** (finding 1) |
| `network_read` tool | Model | `desc` written (B1, D20: "The first call starts the list...") | `tools/list` with `dev_tools` | DEV_SETUP key table | audit; panel row "Network" | OK |
| `record_gif` tool | Model | `desc` written (B2); `not_recording` fix | `tools/list` with `dev_tools` | DEV_SETUP key table | panel row "Recording"; result `path` | OK |
| GIF files on disk | Author | none in DEV_SETUP. The folder `~/Library/Application Support/lba/recordings` (paths.go:57-62) and "no removal" (D27) are not documented. | only the `path` in the model result | none | none | **GAP** (finding 3, item 6) |
| `eval_js` tool | Model | `desc` placeholder (A9). `script_off` fix "The person can turn on Page scripts in the LBA side panel." | `tools/list` only with the key `eval_js` (no flag) | DEV_SETUP key table plus the part "Page scripts" (C2) | audit (`script` masked); panel log | **GAP** (finding 1) |
| `downloads_list` tool | Model | `desc` placeholder (A10) | `tools/list`, on by default | n/a | audit | **GAP** (finding 1) |
| `clipboard` tool | Model | `desc` written (B3); `clipboard_denied` fix names hand_over | `tools/list`, on by default | n/a | panel row "clipboard read/write" | OK |
| Chords Meta+C/X/V | Model | `secret_visible` fix (B4); DEV_SETUP:466 changed by B4 | `act` `key` (existing) | DEV_SETUP faults | prompt Q7; audit | OK |
| Config keys `dev_tools`, `eval_js` | Author | DEV_SETUP key table rows (A1 AM29, C2); spec 17.5 | DEV_SETUP "Config file" | key table plus a one-client flag pattern (:183) | `tools/list` count; `make toolsize` | OK |
| Side panel block "Page scripts" (W1/W2) | Person | copy in plan 8.2 / A9 (title, line, button, aria-label, help) | always in the panel after "Categories"; the `script_off` fix points the model to tell the person | DEV_SETUP part "Page scripts" (C2) | the line's state; IMG on W1/W2 | OK |
| Panel rows Recording / Network (X1-X3) | Person | copy in plan 8.2 / B1, B2 | client block of the panel | not in DEV_SETUP (minor) | IMG board X | OK |
| Prompt Q5 file_upload | Person | copy in plan 8.2 / A7 with a view test | panel or extension window | **not in DEV_SETUP "Other prompts" :225-229** | audit `answer`; IMG | **GAP** (finding 3, item 4) |
| Prompts Q6 clipboard read / Q7 paste | Person | copy in plan 8.2 / B3, B4 with view tests | panel or window | **not in DEV_SETUP "Other prompts"** | audit; IMG | **GAP** (finding 3, item 4) |
| form_fill ask_each prompt (AM22) | Person | **no copy**: renders "<client> wants to form_fill on <site>." (`actionText`, prompt_kinds_view.ts:125-135) | panel or window | not in DEV_SETUP | IMG has no expected text | **GAP** (finding 2) |
| Call log rows C2 | Person | plan 8.2 C2, AM3, AM25 | side panel ring | n/a | it is itself the feedback | OK |
| Stop/kill switch ending P1 state (D38) | Person, Author | spec 17.5 (A1) | Stop button, menu, shortcut | **DEV_SETUP "Stop and Resume" :427-429 not updated** | CC10 rows | **GAP** (finding 3, item 5) |
| protocol_version 4 | Author | spec 17.5, CLAUDE.md (C2) | `protocol_mismatch` message | **DEV_SETUP :129 and :479 still say 3** | `browser_status` | **GAP** (finding 3, item 2) |
| Error codes path_blocked, script_off, not_recording, clipboard_denied | Model, Author | message and fix in 7.1 / A1; DEV_SETUP faults (C2) | the error in the result | DEV_SETUP faults | loop breaker; audit | OK |
| Gate records, M4.md, test READMEs | Author | C2, A2 | CLAUDE.md commands (C2) | test/README (C2) | the gate steps | OK (engineering-only; discovery through CLAUDE.md and README) |
| `browser_status` `permissions` label | Model, Author | "site permissions (M2.2)" (tool_status.go:17), changed by no draft | `browser_status` | n/a | n/a | defer (finding 4) |

**Enablement and feedback overall.** The single consumer group that is not an engineer is the person at the side panel. Their enablement is DEV_SETUP plus the self-describing copy of each prompt, and their feedback loop is the call log, the audit log, IMG, and the smoke step P on the real profile (D41). For the model consumers the feedback loop is T23R (D40). Every gap above is documentation or discovery. None is a missing feedback loop.

**Verdict:** FAIL. Three should-fix gaps (the tool descriptions, the form_fill ask_each copy, the DEV_SETUP sections outside C2's list) and one deferrable gap (the `browser_status` label).

## 5-second-order

## Check 5: implications of each scope decision

Code base: `main` at a672bd5, with M3 read on `origin/project/13` (5307312) and `origin/m3` (b55a7fe). "Handled" names the place that handles the implication. "FINDING" points to the findings list.

| Decision | Implication | Status (tested against) |
|---|---|---|
| **D3** M3 first | 1. Each file:line of the drafts was written at a672bd5, and M3 moves shared files (act.ts, gaterun, Makefile, toolsize, the spec). | Handled: A0, with the anchor table and the halt rule for a false fact. |
| | 2. M-C needs the M3 runner (`clientrun`), its flags, and the M3 findings (#370). | Handled: A5 (TBD-1), AM20, AM26 (A0 checks `--record` and `--evidence` on the merged code; `origin/project/13:test/gate/gaterun/main.go`). |
| | 3. No M4 work starts until `m3` merges, so findings that M3 files late come in after M4 is planned. | Handled: A5 files new issues through Phase 5.5 and a new sign-off ("Corrections re-enter the checks"). |
| **D7** budget for each list | 1. 8 lists to measure (screenshots × dev_tools × eval_js; `launch` off only makes a list smaller). | Handled: A1 extends `toolsize` to 8 combinations, with eval_js through the config file. |
| | 2. The projection of 3,046 tokens is over the budget, so descriptions must get shorter. If the P0 texts changed, the M3 measures would no longer apply. | Handled: A1 shortens only the P1 drafts, keeps the M2.2 line forms byte for byte, and AM27/B5 move the SIZE and UC32 rows. |
| | 3. The model sees prefixed names (`mcp__lba__*`), which cost more than `make toolsize` counts. | Handled as known: TBD-2 and #353 (`clientsize` on project/13). |
| **D8** default tools | 1. A call to a tool that is off gets `unknown tool`, and the fix does not name the key. | Handled: B1, B2, and A9 acceptance criteria; `loop.go:300-304`. |
| | 2. Earlier gate rows pin the tool counts (m22 `SIZE`, M2.1 UC32). | Handled: AM27, B5. |
| | 3. Four more default tools reach small models, and no M4 step measures M3 conformance again. | **FINDING (defer)** |
| | 4. `clipboard write` is on by default with no prompt, so a model can overwrite the pasteboard of the person. | Accepted by spec 16. The C2 panel log shows "clipboard write". No finding. |
| **D17** two switches | 1. The switch is global: every client whose config has `eval_js` can run scripts once it is on. | Handled: the W help copy says "a client with eval_js". |
| | 2. Stop is global (`stopStep`, `extension/src/stop.ts:55-65`) and turns the switch off for everyone. `chrome.storage.session` keeps the switch across a worker restart but not after Chrome quits. | Handled: A9, 7.2, CC10. |
| | 3. A script reads a masked value in a changed form, so the literal mask of R7 rule 2 (`minSentRunes`, `tool_secret.go:162`) misses it. | **FINDING (should-fix)** |
| **D20** network list persists | 1. `Network` stays on after the call, which is an exception to the T20 rule. | Handled: B5 (T20-P1 "except Page and the Network of D20"), the 18.1 row, and the allow list of D14. |
| | 2. After a worker restart the list is lost, but the debugger could stay attached with `Network` on. | Handled: `detachAll("worker_start")` reads `chrome.debugger.getTargets()` and detaches each tab (`cdp.ts:514-532`). |
| | 3. OOPIF sessions that attach after the first call. | Handled: B1 sends `Network.enable` on each new `Target.attachedToTarget` (J5 fallback). |
| | 4. Only 4 header names are masked. Other credential headers and URL tokens of the signed-in profile reach the model. | **FINDING (should-fix)** |
| **D25** prompt for each upload | 1. Each upload needs the person, so unattended runs need answers. | Handled: C1 (`answers` for t23-file), CC2 (uidrive), step P leaves out UC5. |
| | 2. The D22 folder list is partial (`~/.netrc`, `~/.kube`, and others are not in it). | Handled by D25: the prompt shows the full path and the size (AM4, Q5). |
| | 3. A decline keeps no declined target, but the 120 s kept decline (R14) still applies. | Handled: A7 (`show` has no `target_key`; part `<tab>:file_upload:<path>`, AM25). |
| **D26** a frame at the end of each call | 1. Every call on a recording tab gets capture commands on its `cdp` list. | Handled: AM15 (T20-P1 with no recording), AM39 (`require` for CC7). |
| | 2. 200 base64 JPEGs in one response. | Handled: `MaxNativeRead` and `MaxLineRead` are 64 MiB (`internal/proto/nativecodec.go:13`, `linecodec.go:13`). The clip math already allows for DPR (`screenshot.ts:43-80`). The daemon strips `frames` before `respond` and its page walk. |
| | 3. A capture at the end of a call that left a JS dialog open, or a closed or detached tab, stalls or throws inside the call. | **FINDING (should-fix)** |
| | 4. The GIFs keep page images at rest, and no file is ever removed. | Recorded (D27). C2 adds "Limits of M4" to DEV_SETUP. No finding. |
| **D29** download_log | 1. Which identity keys the store. AM37 and A1 say "client name", A10 says the client id (the pid, `internal/host/watch.go:90`). | **FINDING (should-fix)** |
| | 2. The fallback signal can tie a download of the person, which the model can then read by name and URL. | **FINDING (defer)** |
| | 3. The lifetime of `chrome.storage.session`, `client_gone`, and the cap of 50. | Handled: 7.2, A10, CC10. |
| **D34** chords | 1. Rows that pin the old refusal: `cc5.json:55` and M3 `B1-clipboard` (`origin/project/13:test/acceptance/m3/rows/b1.json:42`). | Handled: B4, AM13, with record lines in M4.md. `base.md:144` is an M3 record. |
| | 2. A paste reads the system clipboard with no prompt from Chrome. | Handled: B4 asks with `clipboard_read`, part `<tab>:paste` (AM16). |
| | 3. A node-based check misses a document selection that holds a masked contenteditable (`checkField` accepts contenteditable, `act.ts:373`). | **FINDING (should-fix)** |
| **AM1** form_fill as one request | 1. The new inner tool must join each role list and the hash. | Handled: A6 (TOP_TOOLS, STATE_TOOLS, STEP_TOOLS.protected, `hashInput` branch, AM21). |
| | 2. Several secret values travel in one envelope, and its size can grow. | Handled: the daemon's 256 KB guard (`internal/daemon/call.go:71`, `choice.go:269`). A6 keeps `keepSent`, `markSecretTyped`, and mask records. |
| | 3. The DOM changes during the fill, and checks that run after `act` must still run. | Handled: per-field errors (UC2, AM2, AM33). `actResult` runs the CAPTCHA check (`act.ts:235`). One quiet wait at the end. |
| **AM14** T23R subset | 1. Tasks with a setting cause (t23-canvas) stay unmeasured. | Recorded in AM14 and C1 Out. |
| | 2. The copied tasks can drift from `t23.json`. | Handled: the C1 jq-equality criterion. |
| | 3. Staging must not change the M3 files, and the runner has no task-file flag. | Handled: the C1 staging recipe, the `git diff --stat main -- test/acceptance/m3 test/gate/clientrun` criterion, and A0/AM26. |
| **AM22** form_fill asks ask_each | 1. One ask before the first field. | Handled: A6, A6-ask-each, CC1-ask. |
| | 2. `secret_site` steps in ask-each mode must not ask again. | Handled: AM21 gives one hash, and `READS_ONLY` (`pipeline.ts:71`) keeps the grant. `actionOf` gives "form_fill". |
| | 3. The prompt copy for the form_fill ask. | Handled by the generic M2.2 rule ("<client> wants to <action> on <site>.", `docs/M2.2_PROJECT_PLAN.md:618`; `actionText`, `prompt_kinds_view.ts:125-135`), as for `type_secret`. Note: the IMG image of A6-ask-each has no M4 mockup. Its copy is "<client> wants to form_fill on <site>." |

Result: 12 decisions, each with 3 or 4 implications. 7 implications are not handled. They are the 7 findings, and the other implications are handled or recorded where the table says.

## 6-state

### 1. State x transition matrix (checked against code at a672bd5)

Legend: OK = handled and checked; GAP = not handled, or handled but nothing in the plan maps it; n/a = the state is not tied to a tab or a client. The CC10 column names the row that checks the cell.

| Transition | Network list (B1) | Recording (B2) | Page scripts (A9) | download_log entry (A10) | file_upload / clipboard_read grant (A7, B3) | Console replay (A8) |
|---|---|---|---|---|---|---|
| Stop (panel) | ends: stopNetwork + detachAll. OK, CC10-stop. Race: late write (F4) | ends: stopRecordings. OK, CC10-stop. Race: late write (F4) | off: setPageScripts(false) in stopStep. OK, CC10-stop | keeps; a held one becomes declined through endItem. OK (A10 unit) | dropped: stopPrompts, grants.ts:6. OK (M2.2 rows) | inside the call; detachAll ends Runtime and Log. OK |
| Kill switch (menu, shortcut) | as Stop. OK, CC10-kill | as Stop. OK, CC10-kill | as Stop. OK, CC10-kill | keeps. OK | as Stop. OK | as Stop. OK |
| Resume | no list; the first call sends Network.enable. OK, CC10-kill/stop | not_recording. OK | stays off. OK | keeps | none | n/a |
| Tab close (onRemoved) | ends (B1 a). OK, CC10-tab-close | ends (onRemoved). OK, CC10-tab-close (the file check is vacuous, F9) | n/a | keeps; a signal goes through moveDownloads. OK | waiters: dropTabWaiters; grant until 120 s. OK | ends with the tab |
| Detach (Cancel on the bar) | ends (B1 a, handleDetach). OK, CC10-detach | keeps (plan names none; CC10 Out). OK, explicitly deferred | n/a | keeps | n/a | ends |
| client_gone | ends: dropClient detachTab (group.ts:375-383) + B1 c domainOff. OK, CC10-exit | ends (onClientGone). OK, CC10-exit | keeps: the switch carries to the next client. GAP, unstated (F7) | removed: dropClientLog. Gate check vacuous, keyed by pid but the row checks client_name (F5) | dropClientGrants (prompt_router.ts:345). OK | n/a |
| Worker restart | ends: memory gone, detachAll(worker_start), teardown empties the key. OK, CC10-worker | ends: teardown. OK, CC10-worker | keeps (session storage). OK, CC10-worker | keeps. OK, CC10-worker | dropAllGrants (prompt_router.ts:518). OK | n/a |
| Port loss (host gone, worker alive) | GAP: detachAll(port_lost) unlinks, the list stays in memory, only the key is emptied (F1). No row | ends if 'each end deletes' holds; the AC tests only worker_start. Partial | keeps | keeps; a daemon that exits during the loss gets no client_gone, so its list is orphaned (F8, defer) | dropAllGrants. OK | n/a |
| Extension reload | ends (memory, Chrome detaches). Implicit, no row (F7) | ends. Implicit | off (session storage cleared). Implicit, no row (F7) | gone. Implicit | gone | n/a |
| Chrome quit | ends. Implicit | ends. Implicit | off. OK, CC10-quit | gone. OK, CC10-quit | gone | n/a |
| Person turns the switch off | n/a | n/a | off. OK, CC10-quit | n/a | n/a | n/a |
| Navigation (top commit) | keeps with no site per entry; leaks the requests of a site that is not allowed (F6). GAP | keeps; the end frame of an act that navigates is an image of a site with no answer (F6). GAP | n/a | n/a | n/a | ends (V8). OK (plan 7.2) |
| tab_add (a tab enters a set) | can reach a stale list after a port loss; no client check (F1, F2). GAP | can reach the stale recording of a tab that left; another client gets its frames (F2). GAP | n/a | n/a | the prompt key holds the tab; asks again. OK | n/a |
| Tab leaves the set (ungroup, drag), stays open | ends (B1 d, onTabDropped + leave detachTab). Handled, no CC10 row (F7) | GAP: no onTabDropped hook (F2) | n/a | n/a | dropTabWaiters. OK | n/a |
| Replaced tab (onReplaced) | GAP: no hook; network_tabs keeps the old id (F3) | GAP: no move; stop on the new id gives not_recording, the frames are orphaned (F3) | n/a | moveDownloads. OK | moveWaiters; a grant keyed by the old tab asks again (safe). OK | n/a |
| hand_over (state user) | keeps; records the person's requests (reads are allowed in state user, D12). Unstated (F7) | keeps; frames of read calls, as screenshot. Unstated (F7) | eval_js refused (STATE_TOOLS, D12). OK | n/a | clipboard and file_upload refused in state user (D12). OK | read allowed, inside the call. OK |
| Limits (50 entries, 200 frames, 120 s, 1,000 messages) | ring of 200 (B1 unit) | cap 199 + newest (B2 unit) | n/a | 50 for each client (A10 unit; CC10 Out) | 120 s (M2.2) | V8 |

### 2. Seam grep over extension/src (the existing code paths that end or move tab state)

| Existing path | File:line | What it does | Network list (B1) | Recording (B2) |
|---|---|---|---|---|
| stopStep | stop.ts:55-65 | setStopped, abort, stopPrompts, stopDownloads, stopHandovers, detachAll("stop") | stopNetwork (b). Late-write race (F4) | stopRecordings. Late-write race (F4) |
| detachAll(stop / worker_start / port_lost) | cdp.ts:514-532 | unlink of each link (resetTab), then quietDetach; no handleDetach | stop: (b). worker_start: (e). port_lost: MISSED (F1) | teardown hook (port_lost not tested) |
| handleDetach | cdp.ts:490-505 | unlink, cut, endForTab, debugger_detached event | (a) | none (by design) |
| detachTab | cdp.ts:458-462, called by dropClient group.ts:380 and leave group.ts:293 | unlink + detach | (c), (d) | client_gone: yes. leave: MISSED (F2) |
| send retry unlink | cdp.ts:393 | unlink on 'not attached', then attach again | MISSED (F1) | n/a |
| resetTab / onResetTab hooks | cdp.ts:160-183 | the one funnel of every unlink (dropInput, dropKeys) | not used; recommended (F1) | n/a |
| chrome.tabs.onRemoved | worker.ts:199-205 | endForTab, forgetTab, dropSafety, dropTab | (a) | yes |
| onTabDropped / dropTab | group_lost.ts:76-82; worker.ts:168-169 | dropTabWaiters, dropTabHandover | (d) | MISSED (F2) |
| chrome.tabs.onReplaced / handleReplaced / onTabReplaced | worker.ts:210-213; replace.ts:29-37; worker.ts:170-172 (moveWaiters, moveHandoverTab, moveDownloads) | moves the sets and the stores to the new id; forgetTab(removed) | MISSED (F3) | MISSED (F3) |
| onTeardown hooks / runTeardown | native.ts:37-63; worker.ts:137-154 | detachAll, markCallsLost, orphanGroups, teardownSafety, teardownPrompts, teardownModes, forgetDownloads; markAllGone, clearTabSets | (e) empties the key only (F1) | yes |
| onClientGone hooks | worker.ts:160-165 | dropClient, withdrawClient, endClientHandovers, dropClientLists, downloadsGone | (c) | yes |
| moveDownloads / forgetDownloads | downloads.ts:786, 817 | moves the download signals at a replace; clears them at a teardown | n/a | n/a (A10 adds onClientGone(dropClientLog); no handling of the port-loss orphan, F8) |
| abort (handler runs on) | dispatch.ts:505-509 | finishes each flight; the handler goes on | late write (F4) | late write (F4) |
| webNavigation.onCommitted / handleCommitted | worker.ts:220 | ends the per-document safety state | not used (F6) | not used (F6) |

### 3. Pass criterion checklist

| Criterion | Status |
|---|---|
| The state x transition matrix is in the tracking issue, and every cell maps to an issue or is explicitly deferred | FAIL: the port loss, onReplaced, leave, navigation, hand_over, tab_add, client_gone x Page scripts, and extension reload cells are unmapped (F1, F2, F3, F6, F7) |
| Every terminal state has a named recovery or teardown path | PARTIAL: the GIF files have no removal (D27 decides this, so it counts as an explicit deferral); a download_log list orphaned by a port loss has none (F8); a recording of a tab that left the set has none (F2) |
| The seam grep has been run and its findings filed | Run (table 2); the misses are F1 to F4 and F6 |
| One lifecycle and teardown integration-test issue that walks the loop on the real dependency | PRESENT: CC10 (g2 rows on a scratch Chrome). Gaps: no port-loss or leave row, and the download_log check at client_gone is vacuous (F5, F9) |
| Client flow-test plan | PRESENT: gaterun ui steps (menu, panel, chrome_quit, worker_stop) plus the IMG image cc10-kill |

## 7-uc

### Trace 1: UC to issues (registry plan 2, drafts' Use cases served and criteria, chain issues of plan 7.3 and 9.1)

| UC | Hops | Covering issues (cited) | Issues that also prove it but do not cite it | Chain or lifecycle issue | Verdict |
|---|---|---|---|---|---|
| UC1 form_fill with a secret | multi | A6, CC1 | — | CC1 | covered |
| UC2 per-field errors | multi | A6, CC1 | — | CC1 (CC1-partial; stale ref and covered field in A6 unit test) | covered |
| UC3 console_read | multi | A8, CC4 | — | CC4 | covered |
| UC4 network_read and masks | multi | B1, CC5 | — | CC5 | covered |
| UC5 file_upload | multi | A7, CC2 | — | CC2 | covered |
| UC6 path_blocked | daemon only | A7, CC3 | — | CC3 | covered |
| UC7 eval_js two switches | multi | A9, CC6 | — | CC6 | covered |
| UC8 record_gif | multi | B2, CC7 | — | CC7 | covered |
| UC9 downloads_list | multi | A10, CC8 | — | CC8 | covered |
| UC10 clipboard | multi | B3, CC9 | — | CC9 | covered |
| UC11 chords | multi | B4, CC9 | — | CC9 | covered |
| UC12 site and block lists for each P1 tool | extension pipeline, for each tool | A1, A7, B3 | A6, A8, B1, B2 (TOP_TOOLS) | none (rule for each tool) | **partial**: no eval_js site criterion (A9); no site_blocked criterion for any tool |
| UC13 T7 for each reader | multi, for each tool | A1, A8, A9, B1, B2, B4, CC4 (CC4-mask) | — | none needed: each tool issue has its own row (A8-secret, the NR rows, CC7 skipped) | covered |
| UC14 page block and detector | multi | A1, A8, A9, B1, CC6 | A10, B3 (Proves T24-P1) | CC6 (script) | covered, citation gap |
| UC15 CDP rows, off after the call | multi | A1, A4, A8, B1, B5, CC4 | — | B5 (T20-P1), CC4 | covered |
| UC16 T10 audit | daemon | A1, A6 | A7, A8, A9, A10, B1, B2, B3, B4 (Proves T10-P1) | — | covered, citation gap |
| UC17 R5 size | daemon and toolsize | A0, A1, SIZE step | A5 (TBD-2), B5 (AM27) | — | covered; TBD-2 open (#353 open) |
| UC18 bad_args and loop breaker | daemon (generic: args.go, loop.go:222) | A1, A6 | A7, A8, A9, B1, B3 | — | covered, citation gap |
| UC19 T22 in full | multi | B5 | CC8, CC9 (Proves T22) | B5 (the T22 line names the CC8 and CC9 rows) | covered, citation gap |
| UC20 earlier gates on M4 code | gate | C2 (record places), G3 step | B4 (cc5.json:55, B1-clipboard), B5 (SIZE, UC32) | G3 | covered by the gate step; registry text omits the M3 rows |
| UC21 T23R | gate | A5, C1, T23R step | — | C1 | covered; TBD-1 open |
| UC22 M3 findings fixed | — | A5 (drafts only) | — | none yet | **TBD-1**: no fix issue exists (no m3-finding issue on GitHub; #370 open) |
| UC23 deferred M2.1 features | — | A5 (drafts only) | — | none yet | **TBD-1** |
| UC24 PSL | single | C2 | — | — | covered |
| UC25 docs | single | C2 | — | — | covered |
| UC26 Stop ends P1 states | multi, lifecycle | A4, CC10 | — | CC10 (lifecycle of Check 6: kill, stop, tab-close, detach, exit, worker, quit, with Resume) | **partial**: the console_read part is not addressed in CC10 |
| UC27 only the client's own downloads | multi | A10, CC8 | — | CC8 (gate-beta, the person's tab) | covered |
| UC28 held and declined states | multi | A10, CC8 | — | CC8 (held while the prompt is open, then declined) | covered |
| UC29 file_upload asks first | multi | A7, CC2 | — | CC2 | covered |

Milestones (plan 3): M-A, M-B, and M-C together list UC1 to UC29 with no UC missing.

### Trace 2: issue to UCs

| Draft | Cites | Verdict |
|---|---|---|
| A0 | infrastructure for UC1 to UC29 (names UC11, UC15, UC17, UC20 to UC23) | ok |
| A1 | infrastructure for UC1 to UC29; UC12 to UC18 | ok |
| A2 | infrastructure for UC1 to UC29 | ok |
| A3 | infrastructure for UC1 to UC11 | ok |
| A4 | UC15, UC26 | ok |
| A5 | UC21, UC22, UC23 | ok (omits UC17, which it owns through TBD-2) |
| A6 | UC1, UC2, UC16, UC18 | ok (omits UC12) |
| A7 | UC5, UC6, UC12, UC29 | ok (omits UC16, UC18) |
| A8 | UC3, UC13, UC14, UC15 | ok (omits UC12, UC16, UC18) |
| A9 | UC7, UC13, UC14 | ok (omits UC12, UC16, UC18) |
| A10 | UC9, UC27, UC28 | ok (omits UC14, UC16) |
| CC1 | UC1, UC2 | ok |
| CC2 | UC5, UC29 | ok |
| CC3 | UC6 | ok |
| CC4 | UC3, UC15, UC13 (CC4-mask) | ok |
| CC6 | UC7, UC14 | ok |
| CC8 | UC9, UC27, UC28 | ok (omits UC19) |
| B1 | UC4, UC13, UC14, UC15 | ok (omits UC12, UC16, UC18) |
| B2 | UC8, UC13 | ok (omits UC12, UC16) |
| B3 | UC10, UC12 | ok (omits UC14, UC16, UC18) |
| CC5 | UC4 | ok |
| CC7 | UC8 | ok |
| B4 | UC11, UC13 | ok (omits UC16, UC20) |
| CC9 | UC10, UC11 | ok (omits UC19) |
| CC10 | UC26 | ok |
| B5 | UC15, UC19 | ok (omits UC17, UC20) |
| C1 | UC21 | ok |
| C2 | UC20, UC24, UC25 | ok |

No draft serves no UC.

### Trace 3: deferred items (plan 2.7) to the tracking issue

| Deferred item | To | Epic Out of scope | Named in a draft's Out |
|---|---|---|---|
| Packaging, Web Store, Homebrew; file access of a packed extension | M5 | **no epic draft** | file access only: A7, C2; packaging: none |
| Relay, account link, secure secret store | M6 | **no epic draft** | none |
| Clipboard data that is not text | Later | **no epic draft** | B3, CC9 |
| Response and request bodies in network_read | Later | **no epic draft** | B1, CC5 |
| Organization ban of a P1 tool | M5 | **no epic draft** | A9, B1 |
| UC30 (page-load requests) | Closed (cites D19; should be D20) | **no epic draft** | none |

Board P14: 0 items. No issue has P14-lba-m4 in its title.

### Pass criterion

- No uncovered in-scope UC: **not met**. UC12 is partial, UC26 is partial, and UC22 and UC23 are open TBD-1.
- No issue without a UC: **met**.
- All deferred UCs listed in the tracking issue: **not met** (no epic draft).

## 8-conduction

## Check 8: hop tables (one traced value per claim)

Layers: D = daemon (Go), H = host relay, E = extension (TS), P = page or test server, R = gate rows. The single repository is `cleotev/browser_agent`. "Read" cites the planned code (draft Concrete changes) or real code at a672bd5. The status is OK (a reading line exists), BROKEN (no reading line, or the value dies), or PARTIAL (it reads only on some paths, or the owner is ambiguous).

### CC1: value = the secret `CC1M4-K7P2W9Q4` (key `Password`), and the grant hash (AM21)
| Hop | Layer | Line that reads the value | Line that hands it on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `kindFormFields` check reads each item's `secret` key name (A6 fields.go) | `tool_form.go` step 1 decodes `fields` | A6 | OK |
| 2 | D | step 2: `secret_site` `{tab_id, ref, form_fill}` via `callTabInner` (call.go:94-96) inside `sendStep` | envelope `inner: true` | A6 | OK |
| 3 | H | relay.go:112-132 `route` (pass-through, reads only client and type) | socket queue | none (R4) | OK (no read is needed) |
| 4 | E | `secretSite` handler: `refTarget`, `sitesOf` (secretSite.ts) | `top_site`, `frame_site` | existing | OK |
| 5 | E | `hashInput` `secret_site`+`form_fill` branch: the grant key | grant (READS_ONLY pipeline.ts:71) | A1 vs A6 (conflict) | BROKEN: A1 keeps index, field, quiet_ms; A6 drops them; failed fields are left out of the request (finding 3) |
| 6 | D | `readSites` (tool_secret.go:119-135), then `secrets.Lookup`, `keepSent` | `form_fill` request field `secret: {site, value}` | A6 | OK |
| 7 | E | `formFill` step 2/3: secret of the field, `checkSites`, `typeText(secret.value)` | `Input.dispatchKeyEvent` on the backend node | A6 | OK (takeSecret needs a field variant, finding 10) |
| 8 | E | `endForDialog` (dispatch.ts:515) ends a non-act call on a dialog | failure answer | none | PARTIAL: AM33 fields are lost on the dialog path (finding 6) |
| 9 | D | `readSuccess`, `cleanResult` keep `result.fields`; the audit `field.audit` masks value and option | MCP result, audit | A6 | OK |
| 10 | P | /204 form post log `form.password` | server log, read by the CC1 `report` check | A2 (no Chain block) | OK (owner has no Chain block, finding 8) |

### CC2: value = the path of `test/pages/m4/files/note.txt`, as bytes and SHA-256
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `uploads.Check(arg, SecretsFile)` (A7 path.go) | `Checked{Path, Shown, Size}` | A7 | OK |
| 2 | D | `tool_upload.go` step 4 `withArg` path, shown, size; `sendWithPrompt`+`callTab` | request `file_upload` | A7 | OK |
| 3 | H | route (pass-through) | — | — | OK |
| 4 | E | `fileUpload` step 3: `fileUploadVerdict` reads path/shown/size into the Q5 ask; `need` (pipeline.ts:172) | protected prompt; grant = hash of the call args | A7 | OK |
| 5 | E | step 5: `Page.fileChooserOpened` hook reads `backendNodeId` (new `onFileChooser`, cdp.ts handleEvent) | `DOM.setFileInputFiles {files:[path]}` | A7 | OK (INV J9) |
| 6 | P | /upload logs `form.file.name/size/sha256` | server log | A2 (no Chain block) | OK |

### CC3: value = `~/.ssh/lba-gate-absent`
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `Check` step 1 expands `~/` via `paths.Home`, step 4 text match runs before EvalSymlinks | `ErrBlocked` | A7 | OK |
| 2 | D | `fileUpload` step 2 `failed(pathBlocked())` (tools.go:265); audit `cdp: null` (audit.go:57) | MCP failure, no envelope | A7 | OK |

### CC4: value = text `lba-console-load-error` (and the error of the frame from another site)
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `forward` (tools.go:270-282) | request | A8 | OK (pass-through) |
| 2 | E | `withDomain` sends `Runtime.enable` (A4); `handleEvent` session check (cdp.ts:663) | `onConsoleEvent` hook | A4 (no Chain), A8 | OK |
| 3 | E | `consoleRead` step 4 maps `args[].value`/`description` → `text`, step 6 filters and cuts | `page.console` | A8 | OK |
| 4 | D | `readSuccess` json.Unmarshal into `pageBlock` (result.go:58-68, :315) | — | "A1" (not in A1) | BROKEN: no `Console` field, so the key drops out (finding 1) |
| 5 | D | `eachPageString` (result.go:415) | MCP | "A1" | BROKEN (finding 1) |

### CC5: value = `Authorization: Bearer lba-test-token`, which must reach the client as `***`
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | E | `networkRead` step 1 `Network.enable` in each session; list map write | `listening: true` | B1 | OK |
| 2 | E | `handleEvent` cases `requestWillBeSent`/`responseReceived`/ExtraInfo; `maskHeaders` reads each header name | entry with `***` | B1 | OK |
| 3 | E | step 3 reads entry by `id` | `page.headers` | B1 | OK (no `listening` on the id form, finding 10) |
| 4 | D | `pageBlock` `Requests`/`Headers`, walk | MCP | A1, or B1 "if not" | PARTIAL: ownership by condition (finding 1) |
| 5 | R | CC5 `expect.contains` reads the header pairs | verdict | CC5 / A2 | BROKEN: the form is not the one A2 defines (finding 7) |
| 6 | E | Stop: `stopNetwork` deletes the lists before `detachAll` (stop.ts:55-65); next call `listening: true` | — | B1 | OK (AM11) |

### CC6: values = `page_scripts` flag; the `data-note` instruction text in `page.script`
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `enabled: s.EvalJS` row (A9), config key `eval_js` (A1 config.go setKey) | tools/list | A1, A9 | OK |
| 2 | E | step `stop`: `pageScriptsOn()` reads `page_scripts` before `block`/`site` | `script_off` or pass | A9 | OK |
| 3 | E | panel `sendPageScripts` → worker `handlePageScriptsMessage` → `setPageScripts` | `page_scripts` | A9 | OK |
| 4 | E | `evalJs` step 3 `JSON.stringify(result.value)` | `page.script` | A9 | OK |
| 5 | D | `pageBlock.Script`, `detectStep` | `injection_suspected` | "A1" | BROKEN (finding 1) |

### CC7: value = one JPEG frame for each call, then the GIF file
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `recordGIF` override, `callTab` only | request | B2 | PARTIAL: no `sendWithPrompt`, so a site prompt on start gives cdp_error (finding 9) |
| 2 | E | `runTool` after `await handler` → `takeFrame` → `checkShot` (secrets.ts:142) | frame in memory; capture commands on `call.cdp` | B2 | PARTIAL: the frame is kept, but the commands miss the response cdp because withCall copies the list (cdp.ts:435, dispatch.ts:323) (finding 4) |
| 3 | E | `recordGif` stop reads the recording | `result.frames` base64 | B2 | OK |
| 4 | D | override decodes `result.frames` (image/jpeg), `gif.EncodeAll`, `os.OpenFile 0600` | file, then `{path, frames, skipped}` | B2 | OK |

### CC8: value = `state` of report-a.txt (`complete`) and of the declined download
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | E | `hold` (downloads.ts:522-554) reads `source.client`; `logEntry` | `download_log[client]` held | A10 | OK |
| 2 | E | `endItem` (downloads.ts:337) / `handleDownloadChanged` (:453) `delta.state.current` | `logChange` | A10 | PARTIAL: a complete before logEntry is lost, and it stays in_progress (finding 5) |
| 3 | E | `downloadsList` reads `download_log[call.client]` | `page` with no tab_id | A10 | OK |
| 4 | D | `readSuccess`: a page with no TabID returns false (result.go:320-322); scanPages `*tab.TabID` (:395) | badResponse | none | BROKEN (finding 2), and no Downloads field (finding 1) |

### CC9: value = text `lba-clip-test`
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `clipboardVariants` + `forward`; `text` not logged | request | B3 | OK |
| 2 | E | `clipboard` write: `JSON.stringify(text)` in `Runtime.evaluate` inside `withFocus` | system pasteboard | B3 | OK (INV J2, D33) |
| 3 | E | `keyAction`: `keyOf('v')`→`KeyV`, `commandsOf` (keys.ts:225) with the new `Meta+KeyV` row; `pasteVerdict` → `need` | `Input.dispatchKeyEvent commands:["paste"]` | B4 | OK |
| 4 | E | copy: `refuseSecretCopy` reads `maskedRecord`/`readMask` (secrets.ts:130-138) | `secret_visible` | B4 | OK |
| 5 | D | read: `pageBlock.Clipboard` | MCP | A1, or B3 "if not" | PARTIAL (finding 1) |

### CC10: value = the network list of the tab, the recording, `page_scripts`, and the `download_log` list
| Hop | Layer | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | E | `stopStep` (stop.ts:55-65) → `stopNetwork()` | lists deleted, `network_tabs` emptied | B1 | OK |
| 2 | E | `stopStep` → `stopRecordings()` | recording gone, so `not_recording` | B2 | OK |
| 3 | E | `stopStep` → `setPageScripts(false)` | `script_off` | A9 | OK (A9 Chain does not serve CC10, finding 8) |
| 4 | E | `onClientGone(dropClientLog)` (worker.ts:160-165); B1 `domainOff` | no list for the client | A10, B1, A4 | OK (A10 and A4 Chain gaps, finding 8) |

## Chain block ownership matrix
| Claim | Chain issue (exactly one) | Link issues with ## Chain that serve it | Hop owners with no matching Chain block |
|---|---|---|---|
| CC1 | CC1 | A6 | A1 (hashInput), A2 (form post log) |
| CC2 | CC2 | A7 | A2 (/upload, windows) |
| CC3 | CC3 | A7 | — |
| CC4 | CC4 | A8 | A1 (page key, walk), A4 (withDomain) |
| CC5 | CC5 | B1 | A1, A2 (/auth, contains), A4 (domainOff) |
| CC6 | CC6 | A9 | A1 (page key, config) |
| CC7 | CC7 | B2 | — |
| CC8 | CC8 | A10 | A1 (page key, no-tab rule) |
| CC9 | CC9 | B3, B4 | A1 (page key) |
| CC10 | CC10 | B1, B2 | A9, A10, A4 |

## Receives and Hands on mismatches between neighbours
- A1 `args_secret_site.form_fill` (index required, oneOf) vs A6 Hands on `{tab_id, ref, form_fill}` (client input, `{ref}` for a secret field, no index). Hash form differs (A1 dropSecrets vs A6 formFillHash).
- A6 Hands on `fields: [{ref, ok, error?}]` vs AM23, AM37 and the CC1 rows `{index, ref, ok, error?}`.
- B1 Hands on `{page: {headers}}` vs A1 `fields_network_read` (requires `listening`).
- B2 handler returns `page` vs A1 `result_record_gif` (no page).
- B3 Hands on "to the system pasteboard" vs B4 Receives (does not name the pasteboard text).
- A2 `/auth` `Set-Cookie: lba_session=lba-test-token` vs CC5 `lba_m4_out=lba-cookie-out`; A2 `has`-value `contains` vs CC5 top-level `contains`.

## Pass criterion
FAIL. Unconducted hops: CC4 hop 4-5, CC6 hop 5, CC8 hop 4 (findings 1, 2), and CC1 hop 5 (finding 3). Partial hops: CC7 (findings 4, 9), CC8 hop 2 (finding 5), CC1 dialog path (finding 6), and the CC5 harness read (finding 7). Missing or partial Chain blocks: A1, A2, A4, A9, A10 (finding 8). Each claim has one chain issue.

## 9-library

## Does Check 9 apply? (stage-5.5-review.md, Check 9: "Applies only when one repo in the project declares a dependency on another repo in the project's package name")

| Question | Evidence (tested against code, not drafts) | Result |
|---|---|---|
| How many repositories does the project have? | `git remote -v`: only `origin https://github.com/cleotev/browser_agent.git`. Plan `docs/M4_PROJECT_PLAN.md:456`: "One repository, `cleotev/browser_agent`." | 1 repo |
| Package manifests in the repo (main a672bd5) | `git ls-files` shows only `go.mod` (module `github.com/cleotev/browser_agent`) and `extension/package.json` (`lba-extension`, private). No `go.work`, no pnpm/npm workspace file. | 2 manifests, both in the same repo |
| Does `go.mod` name a project package? | Requires only `github.com/google/jsonschema-go v0.4.3`, `github.com/modelcontextprotocol/go-sdk v1.8.0`, `golang.org/x/sys v0.41.0` plus indirect third-party modules. No `replace` directive, no other `cleotev/*` module. | No |
| Does `extension/package.json` name a project package? | devDependencies only: `@types/chrome 0.3.7`, `ajv 8.20.0`, `typescript 7.0.2`. No `file:`, `link:`, or `workspace:` specifiers, no runtime dependencies. | No |
| Is the shared schema a package edge? | `schema/messages.schema.json` is read as a file path in the same tree (`internal/proto/schema_test.go:22`, `internal/daemon/tools_test.go:55`, `extension/test/support.ts:15`). It is not a published package and has no version pin. | No: a file in the same repo, no pin |
| Same on the M3 refs? | `origin/m3` and `origin/project/13`: same module line, same `extension/package.json`, no other manifest. | No |
| Do the M4 drafts add a repo or a package dependency? | `docs/M4_ISSUE_DRAFTS.md` (28 drafts): no draft adds a repository or a `go.mod`/`package.json` entry. The docs issue (line 4625) checks "that `go.mod` has no new module and that `extension/package.json` has no runtime package". D27 encodes the GIF with Go's standard-library `image/gif` (plan line 195). | No |

## Sub-checks

| Sub-check | Status |
|---|---|
| Bundling (unblock test, library-bundling.md) | Not applicable: there is no library repo. |
| Blocked-by completeness, consumer to library issues | Not applicable: there is no consumer repo. Edges inside the repo, between layers, are Blocked-by questions for other checks, not for Check 9. |
| Re-pin ownership (one filed re-pin issue per consumer repo) | Not applicable: there is no version pin between project repos. |

**Pass criterion:** the check passes vacuously, because its precondition is absent. There are no findings.

## 10-overlap

## 1. Which boards are live (owner cleotev, `gh project list`, 2026-11-29)

| Board | Repo(s) | Epic | Orchestrator state | Live? |
|---|---|---|---|---|
| P14 LBA M4 | browser_agent | (draft) | this board | n/a |
| **P13 LBA M3** | browser_agent | #371 (open, `<!-- project-epic -->`) | stage build. Heartbeat 2026-11-26T17:27:33Z (stale, but the rule's second condition holds). **Active wave [357, 359]**. PR #395 (issue/357 → project/13) open. Completed (on project/13, not in main): 347-356, 358, 389 | **LIVE** (Active wave not empty) |
| P12 LBA M2.2 | browser_agent | #276 CLOSED | cleanup done, wave [] | no |
| P11 LBA M2.1 | browser_agent | #148 open (kept as tracker) | cleanup done 2026-11-22, wave [] | no (dormant) |
| P9 LBA M1 | browser_agent | #25 CLOSED | all 111 items Done | no |
| P10 L3 | baske, hellollm | baske#546 | build, wave [] "paused by the person" (2026-11-22) | no, and different repos |
| P8, P7, P6, P2 | baske, hellollm | tracking issues Done | — | no paths shared: different repos |

## 2. Paths edited by both P14 and P13 (only P13 is live)

I took the P13 side from the Concrete changes of its open issues. I checked it against `git diff --stat a672bd5 origin/project/13` (67 files) and the file list of PR #395. I took the P14 side from each draft's Concrete changes, with paths it only reads or cites left out (A0 edits only docs/M4_*). In the table, "conditional" means #365 changes the file only if it changes that value.

| P14 draft | P13 issue (state) | Path | Resolution |
|---|---|---|---|
| A1, A3, A4, B1, B2, B3, C2 | #365 (Todo: dated lines for the four values at :118, :1072, :1158, :1717), #369 (Todo: section 10 pass bars, 13 item 3, :116, :314, :707, :1338); project/13 already +2/-2 | `BROWSER_AGENT_SPEC.md` | serialize (D3) |
| C2 | #357 (PR #395 open), #369 (Todo) | `CLAUDE.md` | serialize (D3) |
| A1, C2 | #369 (Todo) | `docs/DEV_SETUP.md` | serialize (D3) |
| A2 | #357 (PR #395), #364, #368 (Todo); project/13 +17 (#347, #350, #352) | `Makefile` | serialize (D3) |
| A2, A3, C1, C2 | #357 (PR #395), #359 (in wave), #360, #361, #367, #369, #396 (Todo); project/13 +500 | `test/README.md` | serialize (D3) |
| A2, A3, C2 | #357 (PR #395), #360, #367, #369 | `test/gate/README.md` | serialize (D3) |
| A2 (`--only`, `cleanup`, `windows`, `mode`, `contains`, cdp `enables`/`paired`) | project/13: main.go, row.go, validate.go, engine.go, evidence.go, homes.go (#350, #352: issues open, PRs merged into project/13); #360 (Todo) moves `parseDump`/`scopes`/`inScope`/`named`/`find` out of `gaterun/ui.go` into `test/gate/internal/axtree` | `test/gate/gaterun/{main,row,validate,table,checks,refs}.go` (+ui.go via the uidrive caller) | serialize (D3) |
| A2 (if a pin reads .PHONY) | project/13 +2 (merged) | `cmd/lba/build_test.go` | serialize (D3) |
| A1, A6, A7, A8, A9, A10, B1, B2, B3 (`realTools`) | #353 (issue open, PR #392 merged into project/13, 3 lines) | `test/investigate/toolsize.go` | serialize (D3) |
| A6, A7, B4 | #365 (Todo, conditional: `ACT_ITEMS` :40) | `extension/src/tools/act.ts` | serialize (D3) |
| A1, A7, A9, A10 | #365 (Todo, conditional: comment :199) | `extension/src/store.ts` | serialize (D3) |
| B4 | #365 (Todo, conditional: the 20-item and pointer tests) | `extension/test/act.test.ts` | serialize (D3) |
| A1 | #365 (Todo, conditional: test title :186) | `extension/test/pipeline.test.ts` | serialize (D3) |
| A1 | #365 (Todo, conditional: "at most 20 items" :126) | `schema/README.md` | serialize (D3) |
| B4 (row `B1-clipboard`, AM13) | #358 (issue open, PR #394 merged into project/13; the file exists only there) | `test/acceptance/m3/rows/b1.json` | serialize (D3) |

These look like overlaps but are not:
- `test/acceptance/m22/rows/cc9.json`: #365 edits it, but P14 CC5 and CC10 only cite it.
- `test/server/main.go`: P14 A2 and B5 edit it, but P13 only cites it (#347, #368).
- `test/acceptance/M3.md`, `m3/tasks/t23.json`, `m3/cells.json` and `clientrun/*`: P14 A0, A5 and C1 only read them or copy them to a temporary folder.

The D3 list (act.ts, grants.ts, input.ts, quiet.ts, waitFor.ts, the gaterun files, the Makefile, build_test.go, the spec) is a superset on the extension side. No P14 draft edits grants.ts, input.ts, quiet.ts or waitFor.ts. The list misses store.ts, act.test.ts, pipeline.test.ts, schema/README.md, toolsize.go, the docs and m3/rows/b1.json. D3 serializes the whole milestone, so it covers all of them.

## 3. Resolution and whether it is enforced

- Resolution for every row: **serialize** (plan D3). `m4` is cut from `main` after `m3` merges, every draft except A0 blocks on #A0, and A0 waits for the m3 merge. No edge on a P13 issue is needed: P14 waits for all of P13, not for one issue.
- Enforcement gap: A0's Blocked by holds no issue reference that project-orc can parse (see the finding). The fix is one `#371` line on A0, which covers every row of section 2. If the person approves the plan without that edge, the risk should be recorded in the P14 epic's "Out of scope".

**Verdict:** the overlaps are fully listed, and each has the D3 resolution. The check passes once A0 carries a parseable external blocker.

## 11-criteria

### 1. Coverage of each criteria row (plan 9.4 against the 28 Proves lines and the 9.3 G steps)

| Row | Kind | Proved by (9.4) | Proves lines that cite it | G step | Covered | Note |
|---|---|---|---|---|---|---|
| T11 | T | A6, CC1, G1 | A6, CC1 | G1 | yes | |
| T12 | T | A8, CC4, G1 | A8, CC4 | G1 | yes | |
| T13 | T | B1, CC5, G1 | B1, CC5 | G1 | yes | |
| T14 | T | A7, CC2, CC3, G1 | A7, CC2, CC3 | G1 | yes | does not cover UC29 (the prompt) |
| T15 | T | A9, CC6, G1 | A9, CC6 | G1 | yes | A9-stop is g2, G2 not listed |
| T16 | T | B2, CC7, G1, IMG | B2, CC7 | G1, IMG | yes | IMG is a model subagent (kind T, so no cost line is required) |
| T22 | T | B5, CC8, CC9, G1 | B5, CC8, CC9 | G1 | yes | |
| T20-P1 | T | A4, B5, G1 | A4, B5, B1; infra A1, A2, A3 | G1 | yes | B1 missing from Proved by |
| T10-P1 | T | A6-A10, B1-B4, G1 | A6, A7, A8, A9, A10, B1, B2, B3, B4; infra A1 | G1 | yes | |
| T7-P1 | T | A8, A9, B1, B2, B4, G1 | A8, A9, B1, B2, B4; infra A1 | G1 | yes | rows CC4-mask and CC7-secret say `T7` |
| T24-P1 | T | A1, A8, A9, B1, B3, A10, G1 | A1, A8, A9, A10, B1, B3 | G1 | yes | row CC6-run says `T24` |
| UC2 | T | A6, CC1 | A6, CC1 | none listed (CC1-partial is g1) | yes | |
| UC11 | T | B4, CC9, G1 | B4, CC9 | G1 | yes | |
| UC17 | T | A1, SIZE | A1 | SIZE (`make toolsize`, exists at Makefile:190 on project/13) | yes | |
| UC20 | T | G3 | infra B5 | G3 (all targets exist, incl. `acceptance-m3-rows` Makefile:186) | yes | remote Mac (AM31) |
| UC21 | E | A5, C1, T23R | C1; infra A5 | T23R | yes, but the G step is incomplete | no cost, no time window, no exact command in 9.3; C1 recipe fails (finding 2) |
| UC22 | UC | A5 | A5 | none | nominal | A5 closes no finding (finding 5) |
| UC23 | UC | A5 | A5 | none | yes | |
| UC26 | T | CC10, G2 | CC10, A4 | G2 | yes | A4 missing from Proved by |
| UC27 | T | A10, CC8, G1 | A10, CC8 | G1 | yes | |
| UC28 | T | A10, CC8, G1 | A10, CC8 | G1 | yes | |
| UC24 | UC | C2 | C2 | none | yes | |
| UC25 | UC | C2 | C2 | none | yes | |
| SMOKE | A | P | none | P (no runnable command, no deliverer) | **no** | finding 1 |
| (UC12, UC18, UC29) | none | none | infra A1 only | none | **no row** | finding 6 |

### 2. Proves line citations (all 28 drafts)

| Draft | Proves | Unknown IDs |
|---|---|---|
| A0 | infra UC1-UC29 | none (UC IDs) |
| A1 | UC17, T24-P1; infra T10-P1, T20-P1, T7-P1, UC12-UC18, CC1-CC10 | **CC1-CC10** (chain claims, not table IDs or UCs) |
| A2 | infra UC1-UC29, T20-P1 | none |
| A3 | infra UC1-UC11, T20-P1 | none |
| A4 | T20-P1, UC26 | none |
| A5 | UC22, UC23; infra UC21 | none |
| A6 | T11, UC2, T10-P1 | none |
| A7 | T14, T10-P1 | none |
| A8 | T12, T7-P1, T24-P1, T10-P1 | none |
| A9 | T15, T7-P1, T24-P1, T10-P1 | none |
| A10 | UC27, UC28, T24-P1, T10-P1 | none |
| CC1 | T11, UC2 | none |
| CC2 / CC3 | T14 | none |
| CC4 | T12 | none (rows cite `T7`) |
| CC6 | T15 | none (rows cite `T24`) |
| CC8 | T22, UC27, UC28 | none |
| B1 | T13, T20-P1, T10-P1, T7-P1, T24-P1 | none |
| B2 | T16, T10-P1, T7-P1 | none |
| B3 | T10-P1, T24-P1 | none |
| CC5 | T13 | none |
| CC7 | T16 | none (rows cite `T7`) |
| B4 | UC11, T10-P1, T7-P1 | none |
| CC9 | T22, UC11 | none |
| CC10 | UC26 | none |
| B5 | T22, T20-P1; infra UC20 (SIZE, UC32 of G3) | none (SIZE and UC32 are earlier gate rows, given in parentheses) |
| C1 | UC21 | none |
| C2 | UC24, UC25 | none |

### 3. Real-run rows (who, cost, time window, command)

| Row / step | Who | Cost | Time window | Exact command | Verdict |
|---|---|---|---|---|---|
| UC21 / T23R | gate subagent, remote Mac. The person's export of the hosted key (M3 D15) is missing | **missing** (hosted Sonnet 5.5 ×2 cells, Claude Code usage, local oMLX) | **missing** (only a 2-4 h duration; no order against G3 on the same Mac) | **not in 9.3**. C1 has it, but its staging fails: `t9_task "t9-variant" is no task of T9` (tables.go:444) and `task "t8-form" is no task id` (chains/cc1.json) | fail |
| SMOKE / P | gate subagent; person for a site prompt | **missing** | **missing**; computer not named | **missing**: gaterun has no real-profile mode (scratch only, lbatest lba, Makefile:110-114); no draft delivers smoke rows | fail |
| G3 (UC20, kind T, no model) | gate subagent, remote Mac (AM31) | none needed | about 90 min | listed targets all exist on project/13 | ok |
| IMG (T16, kind T) | second subagent | not stated (model subagent) | 10 min | "the subagent reads the images" | not required for kind T |

### 4. Issue acceptance criteria that name a real run, a person, a gate step, or a gap row

| Draft | Criterion | Verdict |
|---|---|---|
| A6-A10, B1-B5, CC1-CC10 | live `gaterun run ... --only <ids>` on a scratch Chrome | allowed (D43; a scratch Chrome needs no person and no model) |
| A2 | `make acceptance-m4` / `-lifecycle` pass with the M4-RUNNER rows on a scratch Chrome | allowed (scratch Chrome, D43). "NEEDS PERSON: halt and ask" is a precondition, not a run |
| A3 | `make investigate-m4` exits 0 (INV); J2 `D33_STOP` halt | allowed: 9.3 names the A3 agent as the runner of INV; the D33 stop rule is in the plan |
| A0 | "or the issue has a halt comment for the person" | precondition halt, no gap row: ok |
| A5 | "or a reason from the person in a later answer" | **flag**: depends on the person (finding 5) |
| C1 | criteria stop at the dry run; real run Out of scope | ok, but the **title** names the rerun (finding 4) |
| CC2, CC6, CC7, CC9, CC10 | "has the image check ... for step IMG" | ok: the row carries the check, and IMG runs it |
| C2 | records written as `not run` (AM20) | ok |
| any | "gap row" wording | none found |

Pass criterion result: **not met**. SMOKE has no runnable G step and no deliverer. T23R has no cost, no time window, and no exact command, and its command in C1 fails on the real runner. A1 cites CC1-CC10, which are not table IDs. A5 has a criterion that depends on the person.


# Part 3: the second run (2026-11-29)

Workflow run `wf_c0e53e85-3d4`: Checks 1, 3, 6, 7, 8, and 11 on the fixed drafts. 34 findings, 28 not refuted (6 blockers). Plan section 9.7 (AM61 to AM66) has the answers.

## Findings

## 1-wire: raw 10, confirmed 7
1-wire.1 [should-fix] B3, Concrete changes, Daemon (internal/daemon/variants.go clipboardVariants)
  PROBLEM: The clipboard variant table refuses its own selector, so every clipboard call fails. B3 gives `clipboardVariants` the value `common: ["tab_id"]`. `variantTable.unused` (internal/daemon/variants.go:178-186) refuses each key that is not in `common` or in the row fields. The selector is not added on its own: `actVariants` lists `action` in `common` (:56), and `untilVariants` lists `until` (:119). So `{tab_id, op: "write", text}` and `{tab_id, op: "read"}` both get `bad_args` "write does not use op" (or "read ..."). No inner request leaves, so CB-write, CC9, and T22 cannot pass.
  FIX: Use `common: ["tab_id", "op"]` (and a `label` such as "op " if the fix text needs one). Add an acceptance case: `{tab_id, op: "write", text: "a"}` passes checkArgs and reaches the fake host.

1-wire.2 [should-fix] B3, Concrete changes, extension/src/tools/clipboard.ts (read) and ## Chain (Hands on)
  PROBLEM: The result of a clipboard `read` has no `result.ok`. A1 makes `fields_clipboard` require `ok` (the const true), and plan 7.1 gives the output `ok`, plus `page.clipboard` for a read. B3 gives `{tab_id, page, result: {ok: true}}` only for `write`. Its `read` bullet says only "A string value becomes page.clipboard". Its Chain hands on `{page: {clipboard: <text>}}` for a read, with no `result` and no `tab_id`. A producer built from B3 fails `result_clipboard` and the fixture `results/clipboard_read.json`.
  FIX: State that a read returns `{tab_id, page: {...landedPage, clipboard}, result: {ok: true}}`, in both the read bullet and Hands on. Add an assert on `result.ok` to the read unit test.

1-wire.3 [should-fix] A7, Concrete changes, Daemon (internal/daemon/fields.go kindFilePath)
  PROBLEM: The `path` field of `file_upload` has other bounds than the contract. The drafts.json text (contract appendix section 2) has `path: {maxLength: 1024, minLength: 1}`. A7 defines `kindFilePath` as "a string of 1 to 4,096 bytes with no NUL byte", with the schema `{"type": "string", "minLength": 1}`. So the tools/list schema has no maxLength, the check counts bytes and not characters, and a path of 1,025 to 4,096 bytes passes the daemon while the contract schema refuses it.
  FIX: Make the kind follow the contract: 1 to 1,024 characters (`utf8.RuneCountInString`, as kindText counts), with the schema `{"type":"string","minLength":1,"maxLength":1024}`. Also refuse a NUL byte. Set `wants` to the same bound.

1-wire.4 [should-fix] A6, Concrete changes, Daemon (internal/daemon/fields.go kindFormFields: value and schema)
  PROBLEM: The `fields` items of form_fill do not match the contract text. (1) A6 checks `value` with "kindText with low 1", but the drafts.json item `value` has `maxLength: 10000` and no `minLength`. The schema allows `"value": ""`, and the daemon refuses it. (2) A6's statement of the schema of `kindFormFields` gives only the patterns of `ref` and `secret`. It leaves out the item descriptions of the contract ("The text for a text field.", "select: the label or value.", "Key name of a secret, for example Password.") and the lengths of `value` (maxLength 10000) and `option` (1 to 500). A custom kind schema gets none of these from `field.schema()`, so a coder who follows A6 emits a shorter schema than AM42 requires word for word.
  FIX: Pick one rule for an empty value. Either add `"minLength":1` to the drafts.json `value` in A1 and the appendix (about 4 tokens of the 41-token margin), or check `value` with low 0. Then write in A6 the item schema of drafts.json in full, with its three descriptions and the lengths, as the output of the kind's `schema` case.

1-wire.5 [should-fix] B1, B2, B3, Concrete changes (toolTable row code blocks); A1 / docs/M4_CONTRACT_APPENDIX.md section 2
  PROBLEM: The B drafts give tool and field texts that the contract does not have, and the contract leaves out field descriptions that the code always writes. `inputSchema` (internal/daemon/tools.go:221) always sets `description`, so a field with an empty desc emits `"description":""`. drafts.json has no description for `network_read.id`, `record_gif.op`, or `clipboard.op`. B1, B2, and B3 put their own texts there ("The id of one request, for its headers.", "start or stop.", "read or write."). B1 and B2 also give other tool descriptions, and B1 another `max` text ("Limit on the requests. Default 20." against "Default 20."). Each says both "copy word for word" and "the text above is the default" or "use the text of #A1 if it differs". The measured list then differs from the projection by about 135 bytes (about 35 of the 41-token margin of the full list), or by 54 bytes of empty descriptions even with an exact copy.
  FIX: Replace the code-block texts of B1, B2, and B3 with `<draft>` placeholders, as A6 to A10 do, and drop "the text above is the default". Then either give drafts.json the exact description that each of these three fields will carry, or make `inputSchema` leave out an empty `description` (naming the issue that changes tools.go:221). Re-run the A1 projection.

1-wire.6 [should-fix] A1, Concrete changes, internal/daemon/result.go (pageBlock entry types)
  PROBLEM: Optional keys of the new page entries become empty strings in the MCP result. The daemon decodes each inner page into `pageBlock` and encodes it again (internal/daemon/result.go:315, successBlock). A1 types the entries as `pageConsole{Level, Source, Text, URL}`, `pageRequest{..., Error}`, and `pageDownload{..., Path, ...}` "with the JSON names of the schema", and it does not say `omitempty`. `Status` alone is a pointer. So an entry with no `url?`, `error?`, or `path?` reaches the client as `"url":""`, `"error":""`, or `"path":""`. For example, the `held` download of `results/downloads_list.json` gains `path: ""`. The inner shape and the MCP shape then differ.
  FIX: Give `pageConsole.URL`, `pageRequest.Error`, and `pageDownload.Path` the tag `omitempty` (or make them `*string`). In the A1 Go table test, assert that an absent optional key is still absent in the MCP block (the held download, a console entry with no url, a request with no error).

1-wire.7 [should-fix] A6, Concrete changes, Daemon tool_form.go steps 3 and 5, and Extension formFill.ts steps 1 to 3 and 6
  PROBLEM: The per-field error of form_fill has an unstated shape, and the daemon's entries lack `ref`. A1 defines each result field as `{index, ref, ok, error?}`, with `error` having `code` and `message`. A6 makes the error of a field the `ToolError` of a check, which carries a full `ProtocolError` `{code, message, fix, source}` (for example `wrongNodeError`, extension/src/tools/act.ts:306-313). A6 does not say whether the extension cuts it to `{code, message}`. A6 daemon step 3 writes `{"ok": false, "error": {code, message}}` with no `ref`, and step 5 adds only `index`, so the daemon entries miss the `ref` that the contract requires.
  FIX: State one entry form for both layers: `{index, ref, ok: false, error: {code, message}}`, built from the ProtocolError with `fix` and `source` dropped (or add `fix` to the A1 def, if the model should see it). Put the client `ref` on each daemon entry. Assert the exact keys in the fake-host test and in the extension unit test.

## 3-closure: raw 7, confirmed 5
3-closure.1 [blocker] C1, Concrete changes (test/acceptance/m4/p.json; M4.md part P, items 2 and 3) and Out (no change of clientrun); A0, Concrete changes (the M3 name checklist, rows D40/AM26/AM54); plan 9.3 row P
  PROBLEM: Gate step P cannot run with the p.json that C1 writes, because the M3 real-profile runner that P depends on refuses or misreads it. (1) M3 C1 rule 4 (origin/m3 docs/M3_ISSUE_DRAFTS.md:2715) says each task of `clientrun --real-profile` has a `page` under `test/pages/m3/t8/`, and a task with another page does not start. All five p-* tasks use `m4/*.html` or `m22/download.html`. (2) M3 C1 rule 1 (:2712) says the runner clicks no prompt and does not start uidrive, so the person answers each prompt. The `answers` entry of p-downloads (Decline download) is never clicked, and C1 tells the person only about the config line and a site prompt. (3) Rule 8 (:2720, :2727, with M3 B3 :1912) builds `tools.json` from a tagged lba in a temporary root, with the run flags `mcp --client-name m3c-<cell>`. That root has no `dev_tools`, so `console_read`, `network_read`, and `record_gif` read as missing. A failed p-console, p-network, or p-gif run then gets the wrong cause `missing_action`. (4) AM59 makes A0 check that `clientrun --test T8 --real-profile` reads the `p-*` ids and that both staged folders load, but A0 has no such row. Its clientrun rows (:146, :148, :154, :158) cover only T23R. C1 Out also forbids any change to clientrun, so no issue in the set produces a runner that accepts these tasks.
  FIX: Choose one producer. Option 1: C1 takes a small clientrun change into scope. Real-profile rule 4 accepts the pages of `test/pages/m4/` and `m22/download.html` (or a page-root list). The `tools.json` helper gets the dev_tools setting of the run (a `--dev-tools` passthrough or a config file in its temporary root). The C1 dry-run criterion then asserts no missing need for the five tasks. Option 2: restate P as a manual recipe in M4.md, with the person declining the download by hand. In both cases, add the AM59 check to A0 (stage the P folder, then `clientrun grid --test T8 --real-profile --cell claude-sonnet --task p-form-fill ... --dry-run` loads, and the page rule passes). Name the download Decline among the person's steps in C1 part P, item 4.

3-closure.2 [should-fix] CC5, Concrete changes (the note on the /auth log line, line 3447), row CC5-headers (line 3468), and Acceptance criteria (line 3529)
  PROBLEM: CC5 still reads the `/auth` result as the top key `auth`, but A2 (AM58) now writes it as `form.auth`. `reportMatch` (test/gate/gaterun/logs.go:233-260) reads `host`, `form.<field>`, and otherwise a query key. So the check `{"page": "network", "ev": "data", "auth": "ok"}` looks for a query key `auth`, which the URL `/auth?page=network&ev=data` does not have. CC5-headers can never pass. A2 line 588 says "CC5 checks {\"page\": \"network\", \"form.auth\": \"ok\"}", but CC5 never took that change.
  FIX: In CC5, change the report check to `{"page": "network", "ev": "data", "form.auth": "ok"}`. Write the note and the criterion as `form.auth: ok` (AM58).

3-closure.3 [should-fix] A1, Concrete changes (test/investigate/toolsize.go items and test/investigate/drafts.json item); docs/M4_CONTRACT_APPENDIX.md section 2
  PROBLEM: A1 changes the item form of `test/investigate/drafts.json` to `{"switch": ..., "tool": {...}}`, but no issue changes the reader. `loadDrafts` (test/investigate/toolsize.go:273-300) passes each `tools` item to `parseTool` (:250-258), which needs a top-level `name` and returns "no name". It also sizes the whole raw item. The A1 toolsize.go items (realTools table, measure, project, line forms, test) do not mention `loadDrafts`. The appendix (docs/M4_CONTRACT_APPENDIX.md:107) says `loadDrafts` "sizes only the object tool", which is not true of the code. So the switch value has no named consumer, `make toolsize` fails as soon as A1 writes the file, and `project` has no per-draft switch to read.
  FIX: Add an A1 item: `loadDrafts` decodes each item as `{switch, tool}`, runs `parseTool` and `compactSize` on `tool` only, and keeps `switch` on each draft entry for `project` and `checkLists`. Change the appendix sentence to state this as an A1 change. The new toolsize_test case already covers it.

3-closure.4 [should-fix] A2, Concrete changes (the record form, line 634); B5, Concrete changes (line 4521); C2, Scope In (line 4711) and Acceptance criteria (line 4782)
  PROBLEM: The parts of the record form `test/acceptance/M4.md` do not close. A2 makes the parts "Gate steps" (a list of INV to P), "When a row is proved", "What a gate subagent needs", "Notes for the gate runs", "INV", "Changes of earlier rows", and "Run of record". C1 adds "T23R" and "P". B5 writes its T22 and T20-P1 lines into "the part of G1" (line 4521), which no issue makes. The C2 criterion (line 4782) wants a part for each of INV, G1, G2, IMG, G3, SIZE, T23R, and P. C2's Scope makes it only a check, and its Out gives the form to A2, so nobody produces the G1, G2, IMG, G3, and SIZE parts. Also, A2's "Gate steps" lists step P with the command of plan 9.3 (`make acceptance-m3-c`), while C1 writes a different command (`clientrun grid --test T8 --real-profile ... --cells "$P/cells.json"`). That leaves two producers of the P command that disagree.
  FIX: Have A2 make the parts G1, G2, IMG, G3, and SIZE (empty, status `not run`) beside INV, and have B5 write into the part G1. Or have B5 write into "Run of record" and change the C2 criterion to the A2 part list plus T23R and P. In A2 "Gate steps", name C1's part P for the command of step P, not plan 9.3's `make acceptance-m3-c`.

3-closure.5 [defer] A10, Test strategy (row A10-gone, line 1834); A9, Concrete changes (store.ts, line 1620); A2, Scope Out (line 564), Concrete changes (CkCDP block, line 602; M4-RUNNER-2, line 592), Acceptance criteria (line 657), Test strategy (line 674)
  PROBLEM: Some consumer texts misuse a form or a key that its producer defines. (1) A10-gone uses a `stored` check of `download_log` that "has [\"$client_a\"]". The stored `has` is a JSON subset match of the value (`firstMiss`, checks.go:217-227), and the value is an object keyed by client id, so a one-item list never matches. (2) A9 adds `page_scripts` to PANEL_KEYS "if #A1 did not". A1 states that it does not (line 245, line 323), so this is the conditional-producer wording that 3-closure.9 removed elsewhere. (3) A2 contradicts its own artifact list in four places. Its Out excludes "A new step kind or a new check form", but it adds the check form `windows` and the ui step `host_term`. Its criterion at line 657 says "a `has` with `contains`", but AM51 makes `contains` a key of `expect`. Its Test strategy speaks of "the two new fields, each has omitempty", but `logLine` "gets no new field". Its `CkCDP` code block has no `Require` field. Finally, the M4-RUNNER-2 row text has no `$client_a` cmd step and no `host_term` step, but its criteria need both.
  FIX: A10-gone: save `value.$client_a.0.name` from the stored tap line, as CC10-exit does, then use `lacks: ["$client_a"]`. A9: make the PANEL_KEYS add unconditional. A2: drop "a new check form" from Out; write "an `expect.contains`" in the criterion; drop the omitempty sentence; add `Require map[string][]string` to the CkCDP block; and list the `$client_a` cmd step and the `host_term` step in the M4-RUNNER-2 row text.

## 6-state: raw 7, confirmed 5
6-state.1 [should-fix] B2, Scope In ("The ends with no file"), Concrete changes recording.ts ("The ends with no file"), and Acceptance criteria (the ends test); CC10, Scope second table (no port-loss row for the recording)
  PROBLEM: The recording has no owner for a port loss, and it survives one. At a port loss, runTeardown (native.ts:45-63) does three things: detachAll unlinks each tab (cdp.ts:514-517), clearTabSets (native.ts:56, store.ts:790-799) removes the sets without calling dropTab, and markAllGone marks every client gone without running any client_gone hook. None of the B2 ends runs: stopRecordings, onTabDropped, onClientGone, and an onTeardown hook that B2 defines only for a worker restart (its AC tests only `worker_start`). So the recording, up to 200 frames or 40 MB, stays in worker memory under the client id. The same daemon comes back with the same pid in a new hello (upsertClient, store.ts:547, takes it off `gone`; the host tag is the pid, internal/host/watch.go:86-90). It then picks the tab again with tab_add, which M2.2 supports on purpose (tab_safety.ts:347-350 keeps the masks for this case). B2's rule that a recording of another client is absent does not fire, because the id is the same. So `start` returns `recording: true` with the old frames (AM15), and `stop` writes a GIF with frames from before the loss. If the tab is never added again, a later close calls dropTab, but removeTab returns no owner because the sets were cleared, so no hook runs and the frames stay until the worker stops. If the teardown hook empties `recording_tabs` for every reason, the panel shows no Recording row while a recording exists, which is the mismatch that 6-state.1 found for B1.
  FIX: B2: the onTeardown hook deletes every recording and its `recording_tabs` entry for both reasons, `port_lost` and `worker_start`, because a teardown clears every tab set. Add an extension unit test: a fake `port_lost` teardown while the worker memory stays, then `tab_add` of the tab by the same client id, then `stop` gives `not_recording`. Add the cell "a port loss: ends, no file (B2 unit test)" to plan 7.2, and to the second table of CC10 Scope, or add a `record_gif start` before `host_term` in CC10-port and expect `not_recording` after `tab_add`.

6-state.2 [should-fix] A10, Scope In ("a port loss removes the lists of the client ids that it ends"), Concrete changes ("The port loss (AM49)"), and Acceptance criteria ("A port loss that ends a and b removes both lists"); A1, spec 17.5 "Teardown and failure transitions" (the download_log line); plan AM49
  PROBLEM: At a port loss, A10 removes the download lists of live clients. AM49 and A10 remove "the lists of the client ids that it ends". runTeardown marks every client gone (markAllGone, store.ts:950-952), so the rule removes every list. But a port loss ends no daemon: each running daemon gets a new host and sends a new hello with the same pid, and upsertClient (store.ts:547) takes the id off `gone`. Two results follow. (1) After a host restart, downloads_list of a live client is empty, although its downloads happened (UC9, UC28). (2) M2.2 keeps held downloads and their prompts across a teardown (A22, A31; worker.ts:152-154). When the person answers such a download after the loss, endItem calls logChange, which finds no entry and does nothing. So that download, allowed or declined, never shows (UC28: "A held or declined download shows with its state"). The rule also conflicts with the worker-restart rule, which keeps the lists (CC10-worker, "keeps"), although both teardown reasons mark every client gone the same way.
  FIX: Keep the lists at `port_lost`, as at `worker_start`, because a live daemon comes back under the same id. For a daemon that exits during the loss and so never gets client_gone, choose one of two fixes. Either drop a list when droppedExits (store.ts:912-923) drops the record of its id, or when a hello arrives under that pid with another client_name or client_path (pid reuse). Or record the bound in 17.5: 50 entries for each pid, until Chrome quits. Change the A10 AC to: after a fake `port_lost` teardown and a new hello of the same id, the list stays, and a download held across the loss gets its answered state.

6-state.3 [should-fix] B1, Concrete changes, network.ts ("What each event adds", the `site` of requestWillBeSent) and networkRead.ts step 2; Acceptance criteria (the AM47 navigation test)
  PROBLEM: B1 takes the site key of each entry from the wrong source in two cases. B1 sets `site` from `state.frames.get(state.topFrameId)?.url`. The code sets `topFrameId` only in frameNavigated (cdp.ts:623), and tab_state.ts:105-107 says the value "is absent until a Page.frameNavigated of that frame since the attach". (1) If the top document committed before the current link, the site is undefined. This happens after tab_add, after Stop and Resume, after a Cancel on the debugger bar, and after a worker restart, which are each attach on a loaded page. Every request then has no site key, and step 2 filters by `topSite(tabId)`, which reads the tab URL (checks/site.ts:62-64). So network_read lists none of the requests of that page until a top navigation. No gate row sees this, because NR-list and CC5 open their pages with tab_open and a url, which attaches on about:blank first (cdp.ts:438-441). (2) For a top navigation from A to B, Network.requestWillBeSent of the Document request (and its redirects and response) comes before Page.frameNavigated (CDP order, from general knowledge). So B's document request gets the site key of A, and after a history move back to A it shows on A with its URL, status, and the response headers that are not masked. That is the leak that AM47 (6-state.6) was meant to close.
  FIX: Keep the site of the list: set it at the first call from `topSite(tabId)` (the site check already read it), and update it at each top-session Page.frameNavigated with no parentId. For a top-frame request of type `Document`, use the site key of the request URL, and of each redirect URL. Add two extension unit tests: a list started on a page that committed before the attach (no frameNavigated since the attach) lists a fetch of that page; after a navigation from A to B, the Document request of B shows only on B.

6-state.4 [defer] B1, Concrete changes, networkRead.ts step 1; Acceptance criteria (the AM47 unit test of each unlink)
  PROBLEM: In B1 step 1, the retry unlink of its own first command deletes the list that the handler just wrote. Step 1 writes the list and its `network_tabs` entry, then sends Network.enable. If that send gets "not attached" (the retry), `send` calls unlink (cdp.ts:393). That runs resetTab, and the B1 onResetTab hook deletes the new list. The retry attaches again, and Network.enable succeeds on the new session (`on.add`, cdp.ts:382). The handler then returns `listening: true` with no list. The next call finds no list, but Network.enable is already in `on` (cdp.ts:375), so the call sends nothing and returns `listening: true` and no requests again. The requests between the two calls are lost.
  FIX: After the enables resolve, if the call has not ended and the list of the tab is absent (an unlink ran during the send), write the list and its key again, because the new link has Network on. Add one unit test: the first Network.enable gets "not attached" once, then a fake requestWillBeSent, and the next call lists the request.

6-state.5 [defer] B2, Concrete changes, recording.ts ("The ends with no file", client_gone)
  PROBLEM: The client_gone end of B2 says "for the tabs of that client". dropClient is the first onClientGone hook (worker.ts:160), and in its first turn it puts takeTabSet on the store chain (group.ts:376). A B2 hook that finds the tabs by reading the tab set later on the chain finds an empty set and ends no recording. B1 (c) avoids this, because it filters by the client of the list.
  FIX: State that the hook deletes each map entry whose `client` is the gone client id, and that it reads no tab set.

## 7-uc: raw 4, confirmed 2
7-uc.1 [should-fix] Plan section 2.2 (rows UC13 and UC15) and 2.6 (UC26); the Use cases served sections of A1, A4, A8, A9, B1, B2, B4, B5, CC4, CC6, and CC10
  PROBLEM: Three registry rows promise behaviour that the decisions changed after the freeze, and no issue delivers the text as written. (1) UC13 says 'record_gif returns secret_visible'. D28 and AM48 skip the frame and count it in `skipped` instead. B2 never returns secret_visible: see B2 Scope at line 3072, takeFrame, and row RG-secret, which expects skipped >= 1. Plan 9.4 T7-P1 already uses the new wording ('record_gif skips the frames with a secret'). (2) UC15 says 'Runtime and Network are off after the call'. D20 keeps Network on for the tab across calls, as do B1, CC5 at line 3451 ('no paired ... because Network stays on'), and the T20-P1 row of 9.4 ('except Page and the Network of D20'). (3) UC26 names 'a console_read ... that listens'. D19 makes console_read turn Runtime and Log on and off inside its own call. CC10 Out puts the console replay out of scope as 'a state of V8, not of LBA', and no CC10 row ends a console_read. The drafts copy these stale texts word for word into their 'Use cases served': UC13 in A1, A8, A9, B1, B2, B4, CC4, and CC6; UC15 in A1, A4, A8, B1, B5, and CC4; UC26 in A4 and CC10. The result: a verifier who checks B2 against UC13, or B1 against UC15, finds the issue does not meet the UC that it cites. An implementer who reads UC15 in B1 gets an instruction that D20 contradicts.
  FIX: Check 7 is the gate where the registry may be amended, so amend the three rows with a dated note and the decision that changed each one. UC13: '... and record_gif takes no frame while screenshot would return secret_visible (it counts in skipped)' (D28). UC15: '... and Runtime and Log are off after the call, also after the time limit; Network stays on for a listening tab until its end of D20'. UC26: '... end a record_gif that records and a network_read that listens, and a console_read holds no domain after its call (D19)'. Copy the new texts into each draft that inlines them.

7-uc.2 [defer] B1, Concrete changes (row NR-list, uc column) and Use cases served
  PROBLEM: For network_read, the T7 read-back part of UC13 has no gate row. The B1 row table tags NR-list with 'UC4, UC13', but NR-list checks only the header masks of D20: Authorization, Cookie, and Set-Cookie as *** (line 2966). It sends no type_secret and never checks that a sent secret is masked in a network_read result. The other readers each have a type_secret gate row: CC4-mask for console_read, CC6-run for eval_js, CC7-secret and RG-secret for record_gif, and CH-copy-secret and CC9 for the chords. network_read has only the daemon unit test of B1 (line 3032). So the UC13 tag on NR-list makes network_read look covered at gate level when it is not. B1 Proves also claims T7-P1.
  FIX: Either retag NR-list as UC4 only and state in B1 Test strategy that the daemon unit test is the one proof of the UC13 part for network_read (the mask is the shared walk of #A1), or add a step to a B1 row: a type_secret on $base/m22/login.html whose submit puts the value in a request URL, then network_read with a no_text check of the secret in results and audit.

## 8-conduction: raw 7, confirmed 4
8-conduction.1 [blocker] CC3 ## Concrete changes, rows CC3-blocked (audit end check, draft line 2385) and CC3-min (line 2405)
  PROBLEM: The audit check that should prove the Exit of CC3 reads a key that the daemon never writes for this call. Rows CC3-blocked and CC3-min match the audit `end` line with `{"code": "path_blocked", "source": "builtin", "cdp": null}`. In the real code the end line gets `source` only from a prompt: `e.Source, e.Site = string(last.Source), ...` runs only when `len(r.prompts) > 0` (internal/daemon/loop.go:183-186), and `Source` is `omitempty` (internal/audit/audit.go:62). A `path_blocked` refusal from `failed(pathBlocked())` (A7 tool_upload.go step 2) meets no prompt, so its end line has no `source` key. gaterun `subset` returns false for a missing key (test/gate/gaterun/match.go:24-27), so `checkAudit` fails (checks.go:63-87). Both CC3 rows fail on correct code, and the CC3 Exit has no reading line at the audit hop. The MCP-level `expect: {code, source}` is fine, because the failure block does carry `source`.
  FIX: Remove `"source": "builtin"` from both audit `end` matches, leaving `{"event":"end","tool":"file_upload","client":"gate-alpha","code":"path_blocked","cdp":null}`. The `call` step's `expect` already proves the source on the MCP result. Optionally add an `absent` check for an end line with `rules` to prove that no prompt was met.

8-conduction.2 [blocker] CC6 ## Concrete changes, row CC6-run, the audit end check (draft line 2694)
  PROBLEM: This is the same defect as the CC3 one, on the Exit value of CC6. Row CC6-run checks `{"event":"end","tool":"eval_js","client":"gate-alpha","code":"script_off","source":"user"}`. `script_off` comes in the pipeline step `stop` with no prompt (A9, AM9), so the daemon writes no `source` on the end line (loop.go:183-186). The audit check can never match, and CC6-run fails on correct code.
  FIX: Drop `"source": "user"` from that audit match. The `call` step `off` already expects `{code: script_off, source: user}` on the MCP result.

8-conduction.3 [blocker] CC5 ## Concrete changes (the /auth bullet, line 3447, and row CC5-headers, line 3468) and CC5 ## Acceptance criteria (line 3529)
  PROBLEM: CC5 does not read the server-log value in the form that A2 hands on. A2's ## Chain and its /auth route (draft :589, AM58) log the result as `form.auth` (`ok`, `missing`, or `wrong`), and A2's criterion at :655 says the same. A2's text even names the CC5 match as `{"page": "network", "form.auth": "ok"}`. But row CC5-headers checks `{"page":"network","ev":"data","auth":"ok"}` (line 3468). CC5's Concrete changes (line 3447) and its criterion (line 3529) say `auth: ok` as well. `reportMatch` reads a key with no `form.` prefix as a query key (test/gate/gaterun/logs.go:233-260). `/auth?page=network&ev=data` has no query key `auth`, so the check counts 0 against `count: 1` and the row fails. The planner note 'Open points 4' (line 4829) flags this, but CC5 was not updated after AM58. The proof that the fetch sent the token is therefore unconducted at its last hop.
  FIX: Change the row match to `{"page": "network", "ev": "data", "form.auth": "ok"}`, and change the bullet and the criterion to `form.auth`. Close Open point 4 in the planner notes.

8-conduction.4 [defer] A1 ## Chain (Receives and Hands on); A6 ## Chain (Receives)
  PROBLEM: A1's ## Chain block does not match its neighbours in direction. On the daemon walk hop, A8, A9, A10, B1, and B3 hand their inner results (`page.console`, `script`, `downloads`, `requests`/`headers`, `clipboard`) to the daemon. A1 owns that daemon code, but its Receives names only 'the contract of plan sections 6 to 9', and its Hands on sends the walk 'to #A8, #A9, ...'. So no neighbour's Hands on matches A1's Receives. A1's Hands on (1), the `hashInput` branch to #A6, is also not named in A6's Receives. The values match and the code conducts, but the block-to-block match that this check reads is broken.
  FIX: A1 Receives: 'the inner results of #A8, #A9, #A10, #B1, and #B3 with the page keys console, script, downloads, requests, headers, and clipboard (a downloads page with no tab_id), and the secret_site and form_fill requests of #A6 with the field form_fill'. A1 Hands on: 'to the MCP client, each key with sent secrets as *** and the detector flag; to the grant store, one hash for both requests of a form_fill'. Add to A6 Receives: 'the one form_fill hash of the hashInput branch of #A1'.

## 11-criteria: raw 7, confirmed 5
11-criteria.1 [blocker] C1 ## Concrete changes (p.json table, lines 4609-4617; part P items 1-4, lines 4641-4644) and ## Acceptance criteria (line 4672); A0 ## Concrete changes (D40/AM54 row and the table "M3 names of #C1", lines ~144-155) and ## Acceptance criteria (line 189); plan D41 (line 224), 9.3 step P (line 532), AM59 (line 641)
  PROBLEM: Step P cannot run as designed in the M3 real-profile mode that it depends on. The only spec of `clientrun --real-profile` is M3 draft C1 (origin/project/13 docs/M3_ISSUE_DRAFTS.md:2711-2716). The flag exists on no branch yet. Its rule 4 is "Each task has a `page` under `test/pages/m3/t8/` ... A task with another page does not start". `page` is a required task key (tables.go:237 `taskRequired`). Every task of p.json has its page under `m4/` or `m22/` (C1 table at line 4613-4617), so the real-profile mode refuses all five tasks. Its rule 1 is "it clicks no prompt. `uidrive` is not started. The person answers each prompt by hand." So the `answers` entry of `p-downloads` (`download`/`Decline`) is never clicked. The run waits up to the 300 s `time_limit_s` of `claude-sonnet` unless the person declines by hand. The step's "who" (C1 part P item 4, plan D41) has the person only for the config line and a site prompt. C1 Out forbids any change of `clientrun`, so C1 can only halt in wave 10. AM59 says A0 checks early that `clientrun --test T8 --real-profile` reads the `p-*` ids and that both staged folders load. The A0 draft has no such check: its table "M3 names of #C1" has no `--real-profile` or `acceptance-m3-c` row, and its staged dry run (D40 row) covers only T23R. As planned, the SMOKE row (kind A) has no step that can run.
  FIX: Add to A0 rows for `--real-profile` and `acceptance-m3-c` (rules 1 and 4 as merged), plus a staged dry run of the P folder with one `p-*` stub task under `--real-profile`, so the issue halts in wave 1 if the merged mode refuses a page outside `m3/t8/`. Then do one of two things. (a) Put the five P tasks' pages and checks under `test/pages/m3/t8/`-compatible paths, or into an M4 page set that the merged rule allows. (b) Let C1 make the one change to `clientrun`: allow any page under `test/pages/` with `--real-profile`, and record it as an exception to AM14. In both cases, state in D41, 9.3 P, and C1 part P that the person declines the download prompt of `p-downloads` by hand (rule 1). Also change the C1 dry-run criterion: it must not depend on an ANSWER click in the real-profile mode.

11-criteria.2 [blocker] plan 9.3 step P (line 532); A2 ## Concrete changes, the record form `test/acceptance/M4.md` (line 634); C1 ## Concrete changes part P (lines 4640-4645)
  PROBLEM: The command of gate step P in plan 9.3 is not the command that C1 delivers, and running it spends model usage on the wrong tasks. 9.3 gives `make acceptance-m3-c ... with the task file p.json`. In M3 draft C1 that target is `clientrun grid --test T8 --real-profile --runs 1 $(foreach t,$(M3C_TASKS),--task $(t)) --bin ...`, with no `--cells` and no `--cell`. So it reads the unstaged `test/acceptance/m3/` tables, never sees `p.json`, and runs T8 tasks in every model cell (grid.go:260-300; `hermes-sonnet` in both t8_modes, on the hosted provider key). C1 part P has another command: `clientrun grid --test T8 --real-profile --runs 1 --cells "$P/cells.json" --cell claude-sonnet --task p-... --bin test/gate/bin --out ...`, after a staging recipe. A2 copies "the commands of plan 9.3" into the record form `test/acceptance/M4.md` (line 634), so the wrong command also reaches the record. The 9.3 row also leaves out two steps of the person. One is the config line `dev_tools = true` and its removal (AM59). The other is the release-build steps of M3 G-C: build, `./lba register`, Reload of the extension card, restart of Chrome. Without them the real profile runs the old extension against a protocol_version 4 `lba`, and the time estimate of 30 minutes misses them.
  FIX: Rewrite the 9.3 P row with C1's staging recipe and exact `clientrun grid ... --cells "$P/cells.json" --cell claude-sonnet --task p-form-fill ... --task p-downloads --bin test/gate/bin --out "$LBA_GATE_OUT"` command (after `make build gate-lba`). Add the person's steps to Who and Time: the config line before and after, and the M3 G-C build, register, Reload, and restart steps. Have A2's record form point to C1's part P for the P command instead of copying 9.3.

11-criteria.3 [should-fix] plan 9.4 rows T7-P1 (line 551), UC12, UC18, UC29 (lines 557-559); ## Proves of A6 (1160), A7 (1377), A8 (1501), A9 (1688), A10 (1805), B1 (3009), B2 (3181), B3 (3357), CC2 (2278)
  PROBLEM: The rows that AM55 added are covered only through G1. Their Proved by cells name issues whose Proves lines do not cite them, so the first-pass fix ("add the IDs to those Proves lines") is half done. UC29 names A7 and CC2: A7 Proves is `T14, T10-P1` and CC2 Proves is `T14`, and the CC2 rows with `uc: ["UC29"]` have `proves: ["CC2","T14"]`. UC18 names A6 to A10 and B1 to B3: none of these Proves lines cites UC18, and only A1 has it, as infrastructure. UC12 names the same eight issues: none of them cites UC12. A9 even has the UC12 criterion of AM55 (line 1703), but its Proves line is `T15, T7-P1, T24-P1, T10-P1`. The loop-breaker half of UC18 has no G1 row. Only A6's unit criterion (line 1188) shows it, so the G1 citation proves only the `bad_args` half. T7-P1 omits CC6 from Proved by, although CC6 Proves T7-P1 and its row CC6-run has `T7-P1` in `proves`.
  FIX: Add UC29 to the Proves lines of A7 and CC2, and to the `proves` of CC2-button, CC2-decline, and CC2-two. Add UC12 and UC18 to the Proves line of each tool issue that has the criterion (A6-A10, B1-B3), or shrink the Proved by cells to the issues that cite them. Put the loop-breaker half of UC18 on the A6 unit criterion in Proved by, or drop it from the row text. Add CC6 to T7-P1 Proved by.

11-criteria.4 [should-fix] plan 9.4 row UC20 (line 556); plan 9.3 G3 (line 529)
  PROBLEM: The UC20 criterion promises more than its step runs. The row reads "The M1, M2.1, M2.2, and M3 gates pass on the M4 code", proved by G3. G3 runs only the no-model M3 rows (`make acceptance-m3-rows`, which exists at origin/project/13 Makefile:186). It runs none of the M3 gates G-A, G-B, or G-C, which are real model runs with cost. The registry UC20 (plan line 61) names only the M1, M2.1, and M2.2 gate targets. Read as written, the row either can never be marked proved by G3, or it needs real-run cost and window lines that G3 does not have.
  FIX: Reword the criterion to "The M1, M2.1, and M2.2 gate targets and the M3 rows (`make acceptance-m3-rows`) pass on the M4 code", to match G3 and the registry.

11-criteria.5 [should-fix] plan 9.3 G1 (line 526); C2 ## Concrete changes, record table (line 4731)
  PROBLEM: G1's "What it runs" lists `SIZE` as one of the g1 rows of `test/acceptance/m4/rows/`, but no draft adds a SIZE row to that table. B5's eleven rows are T22-* and T20-P1, and A2's rows are M4-RUNNER-1/2. The only SIZE row is `test/acceptance/m22/rows/m22.json:202-210`, and it runs in G3 through `make acceptance-m22`. C2 repeats the claim in the spec record table ("the row `SIZE` of G1"). A gate subagent that runs G1 will not find the row it is told to report.
  FIX: Remove `SIZE` from the G1 text and from C2 line 4731, because UC17 is proved by step SIZE and the M2.2 SIZE row by G3. Or have B5 add an m4 SIZE row that runs `make toolsize` with the M4 lists.


## Artifacts

## 1-wire

## Check 1, second pass: wire trace per P1 tool (code at a672bd5)

Common links (checked in code): MCP `tools/call` goes to `checkArgs`, where `variantTable.unused` refuses any key not in `common` or the row (variants.go:178-186). `forward` sends `args.Raw`, plus `quiet_ms` for a quiet row (tools.go:270-288), and uses `d.Call` when there is no tab. The daemon refuses any request over `MaxRequest` 256 KiB with `bad_args` (nativecodec.go:15; call_lbatest_test.go:233). The extension answers `{tab_id, page, result}`. The daemon decodes that into `pageBlock` and encodes it again; a missing key drops out, and a plain string field with no `omitempty` comes back as `""` (result.go:58, :315). `toolOutcome.Result` replaces only `result` (result.go:324-326). `cleanResult` takes out `cdp`, `masked`, and `hint`. `inputSchema` always writes `description` (tools.go:221).

| Tool | MCP input (contract drafts.json) | Inner request | CDP / extension | Inner response | MCP result | Drift left |
|---|---|---|---|---|---|---|
| form_fill | `{tab_id, fields[1..20]: {ref, value(≤10000) \| option(1..500) \| secret(key)}}` | `secret_site {tab_id, ref, form_fill}` (inner at the envelope root, call.go:131), then `form_fill {tab_id, quiet_ms, form_fill:[{ref,value?,option?}], fields:[{index,ref,value\|option\|field+secret{site,value}}]}`; hash `{tool:form_fill, args:{tab_id, form_fill}}` | act rows on each backend node; one quiet wait | `{tab_id, page, result:{ok, page_changed, generation, fields:[{index,ref,ok,error?}]}}` | page plus `result.fields`, merged by index | value minLength (A6 low 1 against no minLength); A6 item schema leaves out descriptions and lengths; field error shape and missing `ref` on daemon entries; value sent twice can pass 256 KiB |
| file_upload | `{tab_id, ref, path(1..1024)}` | `{tab_id, ref, path:<resolved>, shown, size, quiet_ms}`; `path_blocked` sends no request | `DOM.describeNode`; prompt `{protected, [file_upload], builtin}`; `DOM.setFileInputFiles{files,backendNodeId}` or intercept, then click, then `fileChooserOpened` | `{tab_id, page, result:{...act, file:{name,size}}}` | `result.file` (CC2 `size: 20`) | A7 path is 1..4096 bytes with no maxLength, against the contract's 1..1024 |
| console_read | `{tab_id, level?, max?(1..100)}` | forwarded as given (defaults in the extension, AM41) | Runtime/Log enable, replay, then disable in each session (`withDomain`) | `{tab_id, page:{console:[{level,source,text,url?}]}, result:{dropped}}` | `page.console`, `result.dropped` | console `url?` becomes `url:""` after the Go re-encode (A1 gives no omitempty) |
| network_read | `{tab_id, id?(1..200), max?(1..100)}` | forwarded | `Network.enable{maxTotalBufferSize:0, maxResourceBufferSize:0, maxPostDataSize:0}`; the 5 events merged (AM46) | `{tab_id, page:{requests:[{id,method,url,status?,type,error?}]} \| {headers:{request[],response[]}}, result:{listening:true}}` | same | entries made with no requestWillBeSent lack method, url, and type; `error?` becomes `""`; B1 texts differ from drafts (`id` has no desc in the contract) |
| eval_js | `{tab_id, script(1..10000)}` | forwarded `{tab_id, script}` | `Runtime.evaluate{expression, returnByValue, awaitPromise, userGesture:false, timeout:10000}`; `script_off` in the step `stop` | `{tab_id, page:{script}, result:{}}` | `page.script` (CC6 `"1"`, `"\"LBA m4 script\""`) | none |
| record_gif | `{tab_id, op}` | override, then `callTab` through `sendWithPrompt` `{tab_id, op}` | `Page.getLayoutMetrics` and `Page.captureScreenshot{jpeg, 60}` at the end of each call | start `{tab_id,page,result:{recording:true}}`; stop `{tab_id,page,result:{frames:[b64≤200],skipped}}` (≤40 MB, under 64 MiB) | `{path?, frames:<n>, skipped}` with the header from page | B2 texts differ from drafts (`op` has no desc in the contract) |
| downloads_list | `{max?(1..50)}` | `d.Call` with `{max?}` | `download_log[client id]`, newest first, mapped to `{id,name,path?,url,state}` | `{page:{untrusted,url:"",title:"",downloads:[...]}, result:{}}`, no tab_id | `page.downloads`, no tab_id | `path?` becomes `""`; the empty list `downloads: []` (CC8 :2802, CC10 :4356) is not covered by the A1 rule or test |
| clipboard | `{tab_id, op, text?(1..10000)}` | forwarded | `Emulation.setFocusEmulationEnabled`, then `Runtime.evaluate{writeText/readText, awaitPromise, userGesture:true, returnByValue}`; read prompt `{protected,[clipboard_read],builtin}` | write `{tab_id,page,result:{ok:true}}`; read should be the same plus `page.clipboard` | `result.ok`, `page.clipboard` | B3 `common` leaves out `op`, so every call is refused; B3 read gives no `result.ok`; B3 `op` desc is not in the contract |

### First-pass items now fixed in the drafts
1-wire.1 (pageBlock keys and walk, A1 result.go item), 1-wire.2 (page with no tab in readSuccess and scanPages), 1-wire.3 (`field` on a secret item, `index` in the sample), 1-wire.4 (`quiet_ms` in the args), 1-wire.5 (one hash branch over `form_fill`), 1-wire.6 (defaults in the extension, optional fields), 1-wire.7 (`page` in result_record_gif), 1-wire.8 (download_log newest first, mapped entry), 1-wire.9 (header merge, any event order, `listening` on the id form).

### Pass criterion
Each primary integration (MCP, inner envelope, CDP, and chrome.downloads) has one input-to-wire-to-stored example above. Ten field and shape drifts remain (see findings). External names are correct against the protocol and the code: the CDP params and events, the chrome.downloads deltas, the native limits, and the error codes of act.

## 3-closure

## Producer/consumer closure matrix, second pass (Check 3)

Code basis: main a672bd5. The M3 runner is origin/project/13 (gaterun `--record` and `--evidence` at main.go:97-98, `acceptance-m3-rows` at Makefile:186, clientrun tables.go and dryrun.go). The M3 drafts are on origin/m3 (C1 `--real-profile` and `acceptance-m3-c`, B3 `tools.json`). origin/m3 is not in main yet, so A0 gates it (AM53).

"OK" means a named producer and a named consumer exist and fit the code. "GAP n" points to finding n. "Fixed" means a first-pass gap that the drafts now close.

### Schema, codecs, Go/TS types (A1)
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| `protocol_version` 4 (envelope.go:20, proto.ts:4) | A1 | every link; lifecycle_test.go:68, m1_lifecycle.sh:2062 regex | OK |
| codes `script_off`, `not_recording`, `clipboard_denied` | A1 | A9 (CC6, CC10), B2 (CC7, CC10), B3 (CC9) | OK |
| `path_blocked` texts | A1 fixture | A7 daemon; CC3 | OK |
| `secret_visible`: chord fix and eval_js fix (AM57) | A1 fixtures | B4 (CH-copy-secret, CC9, cc5.json:55); A9 | OK |
| rules `file_upload`, `clipboard_read` | A1 (Go, TS, schema) | A7 fileUploadVerdict and REASONS; B3; B4 (paste); C1 answers; CC2, CC9 | OK |
| `args_form_fill`/FillField (`index`, `field`, `secret`), `fill_input`, `args_secret_site.form_fill`, `quiet_ms` | A1 + appendix | A6 (steps 2-4, withQuietMS) | OK (fixed 3-closure.3) |
| `hashInput` form_fill branch (one owner) | A1 | A6 (one-grant test), CC1 | OK (fixed) |
| `args_file_upload` (path, shown, size, quiet_ms) | A1 | A7 daemon (withArg, withQuietMS), A7 fileUpload.ts | OK |
| optional `level`/`max` (defaults in the extension) | A1 (AM41) | A8, B1, A10 handlers (defaults 20/20/10) | OK (fixed 3-closure.12) |
| `result_record_gif` with required `page`; `RecordGIFStop`; `fields_record_gif_mcp` | A1 | B2 tool_gif.go (keeps tab_id and page, decodes frames, returns path/frames/skipped) | OK (fixed 3-closure.8) |
| eight `result_<tool>` defs vs `contractOnly` (tools_test.go:27) | A1 puts the 8 names in | each tool issue moves its name to allTools (A6-A10, B1-B3 all say so) | OK (fixed 3-closure.9) |
| Go `pageBlock` six keys, `eachPageString`, no-tab page in `readSuccess`/`scanPages` | A1 (AM40) | A8, A9, A10, B1, B3 (each cites "#A1 adds"); CC4, CC5, CC6, CC8, CC9 exits | OK (fixed 3-closure.1) |
| TS entry types ConsoleEntry/RequestEntry/HeaderPair/RequestHeaders/DownloadEntry | A1 | none named (A8, A10, B1 do not use them) | GAP 6 |
| detector names (detect.go:53) | A1 | tool issues' detector tests | OK |
| `TOP_TOOLS` export and table test | A1 | each tool issue adds its name | OK |
| mcp `dependentRequired` change, `success_downloads_list` | A1 | A10 MCP result | OK |

### Config, tool list, size
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| `dev_tools` and `--dev-tools` | A1 config.go | A8, B1, B2 `enabled`; rows `flags`; toolsize; B5; C1 P (person's config) | OK |
| `eval_js` (no flag) | A1 | A9 `enabled`; rows `$root/config/config`; CC6, CC10, B5 | OK |
| DEV_SETUP key rows | A1 (AM29), C2 | person | OK |
| drafts.json texts (appendix section 2) | A1 | each tool issue copies them ("use the text of #A1 if it differs") | OK |
| drafts.json item form `{switch, tool}` | A1 | `loadDrafts`/`parseTool` (toolsize.go:250-300); not changed by any issue | GAP 4 |
| draft removal and `realTools` switch | each tool issue (A6-A10, B1-B3 all state it) | toolsize `project`/`checkLists` | OK (fixed 3-closure.6) |
| toolsize 8 lists, line forms | A1 | m22.json SIZE, UC32 (verdict_rows.go:1388), B5, gate step SIZE | OK |

### Extension stores and panel
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| `download_log` by client id (pid), newest first, tab_id/at store-only | A1 type; A10 writer/reader, port-loss hook | A10 handler; CC8; CC10-exit (`$client_a`); A10-gone | OK; A10-gone `has` misuse (GAP 7) |
| `page_scripts` + PANEL_KEYS | A1 key; A9 writer, reader, PANEL_KEYS | pipeline stop step, board W, CC6, CC10, B5 | OK (conditional wording, GAP 7) |
| `network_tabs` + PANEL_KEYS | A1 key; B1 writer and PANEL_KEYS (AM43) | panel ClientView `listening` (keyed by client id, panel_view.ts:99) | OK (fixed 3-closure.2) |
| `recording_tabs` + PANEL_KEYS | A1 key; B2 writer and PANEL_KEYS | panel row Recording; CC7, CC10 | OK (fixed) |
| `CallEntry.file` | A1 type; A7 writes | A7 siteCell | OK |
| hooks onResetTab/onTabDropped/onTabReplaced/onTeardown/onClientGone | existing (cdp.ts:160, group_lost.ts:76, replace.ts:23, native.ts:37, dispatch.ts:211) | B1, B2, A10 | OK |
| `withDomain`/`domainOff` | A4 | A8, B1 | OK |

### UI states
| State | Producer | Consumer(s) | Status |
|---|---|---|---|
| W1/W2 Page scripts | A9 | CC6, CC10, B5, IMG | OK |
| X rows Network / Recording | B1 / B2 | NR-*, RG-*, CC5, CC7, CC10 | OK |
| Q5/Q5w | A7 | CC2, A7 rows, IMG | OK |
| Q6 / Q7 | B3 / B4 | CB-*, CH-*, CC9 | OK |
| C2 call log | A6, A7, A9, B1-B3 | view tests, CC1 ax | OK |

### Gate harness (A2), pages, routes
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| rows folder, file names, runner.json last | A2 | each rows issue | OK |
| `--only` | A2 | each issue's live run | OK |
| `--record M4.md --evidence m4` | M3 #350 (project/13 main.go:97-98) | A2 targets, all rows | OK |
| `$repo` (e.repo, row.go:721) | A2 | CC2, CC3, CC8, CC10, M4-RUNNER-1 | OK |
| `$bin` (probe built by gate-run-tools, Makefile:117) | A2 | CC6 tools/list cmd, M4-RUNNER-1 | OK |
| `$client_<name>` (gaterun starts `lba mcp` directly, mcp.go:132; host tag = pid, watch.go:90) | A2 | CC10-exit, A10-gone, M4-RUNNER-2 | OK (A10-gone form, GAP 7) |
| `file.mode` | A2 | CC7 (0600, 0700), M4-RUNNER-1 | OK |
| `windows` (uidrive `windows <pid>`, main.swift:34) | A2 | CC2 (x2), A7-control, M4-RUNNER-1 | OK (fixed 3-closure.13) |
| cdp `enables`/`paired` | A2 | CC4, CC5, B5 (fixed); A8-errors omits them (checks.go:531) | GAP 3 |
| cdp `require` | A2 | CC7 | OK (A2 CkCDP block lacks the field, GAP 7) |
| `expect.contains` (path → list map) | A2 | CC5-headers, M4-RUNNER-1 | OK (fixed 3-closure.4); A2 criterion wording, GAP 7 |
| row `cleanup` | A2 | B3, B4, CC9 | OK |
| ui `host_term` | A2 | CC10-port, M4-RUNNER-2 | OK |
| pages form, upload(+plain), note.txt, console(+frame), network, script, steps, clipboard | A2 | A6-A10, B1-B4, CC1-CC10, A3, B5, C1 p.json | OK |
| `note-b.txt` (row `files`) | CC2 | CC2-two | OK |
| opener.html, popup_trip.html, `/m4/trip` | B5 | T22-popup-trip | OK |
| `/upload` form.file.* | A2 | CC2, A7, A3 J7/J9 | OK |
| `/auth` Set-Cookie lba_session=lba-test-token | A2 | CC5 no_text lba-test-token | OK (fixed 3-closure.10) |
| `/auth` log `form.auth` | A2 (AM58) | CC5 reads `auth` (query key, logs.go:250) | GAP 2 |

### Targets, records, task files
| Artifact | Producer | Consumer(s) | Status |
|---|---|---|---|
| `investigate-m4` stub → run.sh | A2 → A3 | gate step INV | OK |
| `acceptance-m4`, `acceptance-m4-lifecycle` | A2 | G1, G2, C2 docs | OK |
| `acceptance-m3-rows` | M3 (project/13 Makefile:186) | G3 | OK |
| M4.md "INV" | A2 part, A3 writes | INV | OK |
| M4.md "Changes of earlier rows" | A2 | B4, B5 (AM56) | OK (fixed) |
| M4.md parts G1, G2, IMG, G3, SIZE | nobody | B5 ("part of G1"), C2 criterion | GAP 5 |
| M4.md "T23R", "P" | C1 | orchestrator, C2 check | OK (A2's P command conflicts, GAP 5) |
| records-m4.md, 17.5 INV, 18.1 Enable? | A3 | A7, A8, A9, B1-B3, C2 | OK |
| `t23r.json` + staging (copy of the M3 table folder; tasks/t23.json replaced) | C1 | clientrun grid T23 (tables.go:688 loads tasks/, :961 tasks/<test>.json; no skip_tasks in cells.json; t23-file and t23-clipboard exist on project/13) | OK |
| `p.json` + staging (merged into tasks/t8.json) | C1 | gate step P via `clientrun --real-profile` (M3 C1: rule 4 pages only under m3/t8; rule 1 no prompt clicks; rule 8 `tools.json` helper without dev_tools); A0 AM59 check missing | GAP 1 |
| p.json required keys `category`, `page` (taskRequired, tables.go:237) | C1 ("same form"; not in its table) | clientrun loader | caught by the C1 dry-run criterion |

Summary: 7 findings. 1 blocker (step P / p.json against the M3 real-profile runner). 4 should-fix: CC5 `form.auth`, A8 `enables`/`paired`, the drafts.json reader, and the M4.md parts. 2 defer: the TS entry types, and the consumer and producer wording of A10, A9, and A2. All other artifacts have a named producer and a named consumer that fit the code. The first-pass gaps 3-closure.1 to .13 are closed in the drafts, except where a row above says otherwise.

## 6-state

### 1. State x transition matrix (plan 7.2 with AM47 and AM49; code at a672bd5)

Legend: each cell gives the effect, then its owner. "B1u" means a B1 unit test (AC), and the same for B2u, A9u, and A10u. A row name such as CC10-kill names the CC10 g2 row. GAP means the cell has no owner or the effect is wrong (see the findings).

| Transition | Network list (B1) | Recording (B2) | Page scripts (A9) | download_log entry (A10) |
|---|---|---|---|---|
| Kill switch, then Resume | ends via detachAll("stop") -> unlink -> onResetTab; B1u, CC10-kill | ends via stopRecordings; B2u, CC10-kill | off via setPageScripts(false) in stopStep; A9u, CC10-kill | keeps; held -> declined via endItem; A10u |
| Stop (panel), then Resume | as above; B1u, CC10-stop, NR-stop | as above; CC10-stop | as above; A9-stop, CC10-stop | keeps; A10u |
| Tab close (onRemoved) | ends via forgetTab -> resetTab; B1u, CC10-tab-close, NR-panel | ends via dropTab -> onTabDropped; B2u, CC10-tab-close, RG-close | n/a | keeps |
| Detach (Cancel on the bar) | ends via handleDetach -> unlink; B1u, CC10-detach | keeps (CC10 Out defers it in so many words); frames skipped while unlinked (AM48) | n/a | keeps |
| Retry unlink (cdp.ts:393) | ends via unlink; B1u. Self-race in step 1 (finding 6, defer) | keeps | n/a | n/a |
| client_gone | ends via (c) domainOff + dropClient detachTab; B1u, CC10-exit | ends via onClientGone; B2u, CC10-exit (hook must filter by map client, finding 7) | keeps (AM47); CC10-exit | list removed via dropClientLog; A10u, A10-gone, CC10-exit ($client_a) |
| Worker restart | ends (memory) + teardown empties key; B1u, CC10-worker | ends (memory) + teardown; B2u, CC10-worker | keeps; CC10-worker | keeps; CC10-worker |
| Port loss (host TERM, worker alive) | ends via detachAll("port_lost") -> unlink; B1u, CC10-port | GAP: no hook runs (no dropTab, no client_gone, teardown hook is worker_start only); same pid comes back (finding 1) | keeps (implicit; finding 5) | GAP: A10 removes the lists of live clients that come back with the same pid; held-across-loss answers are lost (finding 2) |
| Tab leaves the set (ungroup), stays open | ends via leave detachTab (+ (d)); B1u, CC10-leave | ends via onTabDropped; B2u, CC10-leave | n/a | keeps |
| Replaced tab (onReplaced) | ends via forgetTab(removed); B1u | moves via onTabReplaced(moveRecording); B2u | n/a | keeps (tab_id store-only); held claims move via moveDownloads |
| Navigation to another site | keeps, filter by top site; B1u. GAP: site tag from topFrameId is undefined before a commit since the attach, and the nav Document request gets the old site (finding 3) | no frame without an allowing answer; B2u | n/a | n/a |
| hand_over (state user) | adds no entry; B1u | GAP: "—", frames of read calls taken while the person works (finding 5) | eval_js refused (STATE_TOOLS); A9u | n/a |
| tab_add by another client | entry of another client absent; B1u | absent; B2u (CC10 table says "—", finding 5) | n/a | lists are by client id; A10u, A10-other-client |
| Stop during a handler | write before the first command, nothing after the end; B1u | same; B2u | n/a | n/a |
| Person turns the switch off | n/a | n/a | off; A9u, CC10-quit | n/a |
| Extension reload | ends (memory) | ends | off (session cleared); owner "recorded in 17.5", but A1's 17.5 text omits it (finding 4) | gone; A1 17.5 line 432 |
| Chrome quit | ends | ends | off; CC10-quit | gone; CC10-quit |
| Limits | 200 ring; B1u | 199 + newest, 40 MB; B2u | n/a | 50 for each client id; A10u |
| file_upload / clipboard_read grant | 120 s or call end (M2.2 grant rows; CC10 Out) | | | |
| Console replay | inside the call; V8 (CC10 Out) | | | |

### 2. Seam grep over extension/src (run again)

Command: `grep -rnE "\b(dropTab|detachTab|resetTab|unlink|detachAll|removeTab|takeTabSet|clearTabSets|replaceTab|handleReplaced|forgetTab|endForTab|markAllGone|markGone|addTab|dropState|createState)\("`.

| Existing path | File:line | B1 list | B2 recording | A9 switch | A10 log |
|---|---|---|---|---|---|
| stopStep | stop.ts:55-65 | via detachAll :63 -> unlink. OK | stopRecordings (new). OK | setPageScripts(false) (new). OK | stopDownloads -> endItem. OK |
| detachAll stop / port_lost / worker_start | cdp.ts:514-533 (unlink :517) | onResetTab. OK | port_lost: MISSED (F1) | untouched | n/a |
| runTeardown: markAllGone + clearTabSets | native.ts:56; store.ts:790, :950 | n/a | no dropTab, no client_gone: MISSED (F1) | untouched | port_lost hook removes live lists (F2) |
| upsertClient (hello takes the id off gone; same pid after a host restart) | store.ts:529-551; host watch.go:86-90 | n/a | revives the old recording under the same id (F1) | n/a | erased list does not come back (F2) |
| handleDetach | cdp.ts:490-505 | OK | keeps (deferred) | n/a | n/a |
| detachTab: join fail, leave, dropClient, tab_add fail | cdp.ts:458; group.ts:179, :293, :380; tools/tabAdd.ts:151 | OK via unlink | leave/client_gone via hooks. OK | n/a | n/a |
| send retry unlink | cdp.ts:393 | OK, but self-race in step 1 (F6) | n/a | n/a | n/a |
| attach failure unlinks | cdp.ts:273, :313, :326 | OK (handler throw deletes) | n/a | n/a | n/a |
| forgetTab -> resetTab (close, replace) | worker.ts:189-213 | OK | n/a (recording moves) | n/a | n/a |
| dropTab -> onTabDropped | group_lost.ts:82-87; worker.ts:204; tools/tabs.ts:117, :120; group.ts:293, :306 | (d) (redundant after detach) | OK; no hook after clearTabSets (owner null) (F1) | n/a | n/a |
| handleReplaced -> onTabReplaced | replace.ts:29-37; worker.ts:170-172 | ends via forgetTab | moveRecording. OK | n/a | moveDownloads moves the claims. OK |
| handleClientGone -> onClientGone | dispatch.ts:780-784; worker.ts:160-165 | (c). OK | OK if filtered by map client (F7) | keeps (AM47) | dropClientLog. OK |
| Page.frameNavigated / topFrameId | cdp.ts:609-626 (only setter :623); tab_state.ts:105-107 | site tag wrong before the first commit since the attach and on nav requests (F3) | uses topSite (tab URL). OK | n/a | n/a |
| teardownSafety keeps masks for tab_add | tab_safety.ts:347-353 | n/a | checkShot still sees masks. OK | n/a | n/a |
| webNavigation.onCommitted / handleCommitted | worker.ts:220; tab_safety.ts:372 | not used | not used | n/a | n/a |

### 3. Pass-criterion checklist

| Criterion | Status |
|---|---|
| Each cell of the matrix maps to an issue, or is deferred in so many words | FAIL: recording x port loss, recording x state user, and the "—" cells of CC10 (F1, F5); the 17.5 text that A1 writes leaves out AM47 (F4) |
| Each terminal state has a named recovery or teardown path | FAIL: recording orphaned by a port loss (F1); download_log removed for live clients, with no recovery (F2) |
| The seam grep has been run and its findings filed | Run (table 2). New misses F1, F2, F3, F6, F7 |
| One lifecycle and teardown integration-test issue | PRESENT: CC10, nine g2 rows including CC10-port and CC10-leave, which close first-pass F7 |
| Client flow-test plan | PRESENT: gaterun ui steps (menu, panel, ungroup, host_term, worker_stop, chrome_quit) and the IMG image cc10-kill |

First-pass findings 6-state.1 to 6-state.7 are fixed in the drafts (onResetTab funnel, onTabDropped/onTabReplaced for B2, the late-write rule, $client_a, the site filter, the CC10 rows). 6-state.8 was changed by AM49 into the over-removal of F2.

## 7-uc

### Trace 1: UC to issues (registry: plan section 2; coverage taken from each draft's Use cases served and Acceptance criteria, checked against the code at a672bd5 where a claim rests on it)

| UC | Hops | Covering issues (cited) | Chain or lifecycle issue | Verdict |
|---|---|---|---|---|
| UC1 form_fill with a secret | daemon, extension | A6, CC1 (CC1-fill, CC1-min, CC1-once) | CC1 | covered |
| UC2 per-field errors | daemon, extension | A6 (stale_ref, covered, use_type_secret), CC1 (CC1-partial) | CC1 | covered |
| UC3 console_read | extension, daemon | A8, CC4 (CC4-replay) | CC4 | covered |
| UC4 network_read and masks | extension, daemon | B1 (NR-*), CC5 | CC5 | covered |
| UC5 file_upload | daemon, extension | A7, CC2 | CC2 | covered |
| UC6 path_blocked | daemon | A7 (uploads.Check table), CC3 | CC3 | covered |
| UC7 eval_js with two switches | config, extension, panel | A9, CC6 (CC6-list, CC6-run) | CC6 | covered |
| UC8 record_gif | extension, daemon file | B2, CC7 | CC7 | covered |
| UC9 downloads_list fields | extension store, daemon | A10, CC8 | CC8 | covered |
| UC10 clipboard | extension | B3, CC9 | CC9 | covered |
| UC11 chords | daemon, extension | B4, CC9 | CC9 | covered |
| UC12 site and block lists | extension pipeline | A1 (table test of TOP_TOOLS, AM55), plus a site-prompt criterion in each of A6, A7, A8, A9 (now cites UC12, AM55), B1, B2, and B3. block.ts:38 and :57 use checksTop (site.ts:67), so membership in TOP_TOOLS gives both the site step and the block step | none (a rule for each tool) | covered (first-pass 7-uc.1 and 7-uc.2 fixed) |
| UC13 T7 for each reader | daemon walk, extension | A1, A8, A9, B1, B2, B4, CC4-mask, CC6-run, CC7-secret | none | **text drift**: record_gif skips frames and never returns secret_visible (D28). network_read has no type_secret gate row (NR-list is mis-tagged). Findings 2 and 3 |
| UC14 page block and detector | daemon | A1, A8, A9, A10, B1, B3, CC6 | CC6 | covered |
| UC15 CDP rows, off after the call | extension, gate | A1, A4, A8, B1, B5 (T20-P1), CC4 | B5, CC4 | covered for T20. **Text drift**: Network stays on (D20). Finding 2 |
| UC16 T10 audit | daemon | A1, A6, plus the audit criteria of A7, A9, A10, B2, and B3 | none | covered |
| UC17 R5 size | toolsize | A1 (drafts.json projection, 2,959 tokens), each tool issue (realTools), B5 (SIZE row), SIZE step | none | covered. TBD-2 is open (#353 OPEN on 2026-11-29) and owned by A5 |
| UC18 bad_args and loop breaker | daemon (generic checkArgs, args.go:46; loop.go) | A1, A6 (loop breaker), B1 (NR-max), B3, A9 (frame) | none | covered |
| UC19 T22 in full | gate | B5 (T22-*), CC8 (downloads), CC9 (clipboard) | B5 | **partial**: no alert-dialog row (finding 1) |
| UC20 earlier gates on M4 code | gate | C2 (record places), B4 (cc5.json:55, B1-clipboard), B5 (SIZE, UC32), G3 step | G3 | covered |
| UC21 T23R | gate | A5 (list), C1 (t23r.json), T23R step | C1 | covered. TBD-1 is open (#370 OPEN) |
| UC22 M3 findings fixed | none yet | A5 (drafts only, with an owner and a close condition) | none | TBD-1, as the plan allows (#370 OPEN; no issue has the m3-finding label yet) |
| UC23 deferred M2.1 features | none yet | A5 | none | TBD-1 |
| UC24 PSL | single | C2 | none | covered |
| UC25 docs | single | C2 (AM56 list) | none | covered |
| UC26 Stop ends P1 states | lifecycle | A4, CC10 (nine g2 rows plus the unit-test owners of AM47) | CC10 | covered for network_read, record_gif, Page scripts, and download_log. Text drift on 'a console_read that listens' (finding 2) |
| UC27 only my client's downloads | extension store | A10, CC8 | CC8 | covered. The AM49 limit is not in 2.7 (finding 4) |
| UC28 held and declined states | extension store | A10, CC8 | CC8 | covered |
| UC29 file_upload asks first | extension | A7, CC2 (CC2-decline, CC2-two) | CC2 | covered |
| SMOKE (UC1, UC3, UC4, UC8, UC9 are the smoke-tagged UCs) | real profile | C1 (p.json), step P | step P | covered |

Milestones (plan 3): M-A, M-B, and M-C together cover UC1 to UC29, with no UC missing.

### Trace 2: issue to UCs

| Draft | Cites | Verdict |
|---|---|---|
| A0 | infrastructure for UC1 to UC29 | ok |
| A1 | infrastructure for UC1 to UC29; UC12 to UC18 | ok |
| A2 | infrastructure for UC1 to UC29 | ok |
| A3 | infrastructure for UC1 to UC11 (its bullets also name UC29) | ok (nit: the range omits UC29) |
| A4 | UC15, UC26 | ok |
| A5 | UC21, UC22, UC23 | ok |
| A6 | UC1, UC2, UC16, UC18 | ok |
| A7 | UC5, UC6, UC12, UC29 | ok |
| A8 | UC3, UC13, UC14, UC15 | ok |
| A9 | UC12, UC7, UC13, UC14 | ok |
| A10 | UC9, UC27, UC28 | ok |
| CC1 | UC1, UC2 | ok |
| CC2 | UC5, UC29 | ok |
| CC3 | UC6 | ok |
| CC4 | UC3, UC15, UC13 | ok |
| CC6 | UC7, UC14, UC13 | ok |
| CC8 | UC9, UC27, UC28 | ok |
| B1 | UC4, UC13, UC14, UC15 | ok |
| B2 | UC8, UC13 | ok |
| B3 | UC10, UC12 | ok |
| CC5 | UC4 | ok |
| CC7 | UC8 | ok |
| B4 | UC11, UC13 | ok |
| CC9 | UC10, UC11 | ok |
| CC10 | UC26 | ok |
| B5 | UC15, UC19 | ok |
| C1 | UC21, plus UC1, UC3, UC4, UC8, UC9 (SMOKE) | ok |
| C2 | UC20, UC24, UC25 | ok |

Every draft serves at least one UC. The first-pass text fixes hold: CC1 Out now reads 'The T10 proof of form_fill (#A6) and its T20 row (#B5)', and plan 2.7 now has UC30 decided by D20.

### Trace 3: deferred items (plan 2.7), held as working notes until Phase 6 writes the epic (stage-5.5, 'Where check outputs go')

| Deferred item | To | In 2.7 | Named in a draft's Out |
|---|---|---|---|
| Packaging, Web Store, Homebrew; file access of a packed extension | M5 | yes | A7, C2 (file access) |
| Relay, account link, secure secret store | M6 | yes | none (not needed) |
| Clipboard data that is not text | Later | yes | B3, CC9 |
| Response and request bodies in network_read | Later | yes | B1, CC5 |
| Organization ban of a P1 tool | M5 | yes | A9, B1 |
| UC30 (page-load requests) | Closed by D20 | yes (fixed) | none |
| AM49 limit: a person's download tied by the fallback signal shows in the client's list | Recorded limit | **no** | A10 Out (line 1759) |

### Pass criterion

- No uncovered in-scope UC: **not met**. UC19 lacks the alert part of T22. The UC13, UC15, and UC26 texts promise behaviour that D20, D19, and D28 changed. UC22 and UC23 stay TBD-1, with an owner (A5) and a close condition, as the plan allows.
- No issue without a UC: **met**.
- Each deferred item held for the tracking issue: **not met**. The AM49 limit of UC27 is missing from plan 2.7.

## 8-conduction

## Check 8: hop tables (second pass, code at main a672bd5, planned code = draft Concrete changes)

Layers: D = daemon, H = host relay, E = extension, P = page or test server, R = gate row read. Status: OK = there is a reading line. BROKEN = no reading line, or the value dies at this hop.

### CC1: value = the secret `CC1M4-K7P2W9Q4` (key `Password`) and the one grant hash
| Hop | L | Line that reads the value | Line that hands it on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `kindFormFields` value check; `audit` case masks value/option, keeps the secret key (A6 fields.go) | `tool_form.go` step 1-2 builds `form_fill` | A6 | OK |
| 2 | D | step 2 `secret_site {tab_id, ref, form_fill}` via `callTabInner` in `sendStep`; `readSites` (tool_secret.go:119-135) | top/frame site | A6 | OK |
| 3 | H | relay route (R4 pass-through) | socket | — | OK |
| 4 | E | `hashInput` form_fill branch hashes `{tab_id, form_fill}` (A1, replaces prompts.ts:152-155); `asked`/`findKept` (pipeline.ts:127-138), READS_ONLY (:71) | grant | A1 | OK |
| 5 | D | `secrets.Lookup` (secrets.go:80), `keepSent` | `fields[i].secret {site,value}`, `field` | A6 | OK |
| 6 | E | `takeFieldSecrets` → `checkSites`, `checkField`, `typeText(secret.value)` by node; `endForDialog` excludes form_fill (dispatch.ts:515) | Input.* on node | A6 | OK |
| 7 | D | `toolOutcome.Result` merged by index → `readSuccess` `o.Result` (result.go:325-327) | MCP `result.fields` | A6 | OK |
| 8 | P/R | /204 form log `form.password` → `reportMatch` form.<field> (logs.go:233-260) | verdict | A2 / CC1 | OK |

### CC2: value = `note.txt` bytes (20 B, SHA-256 84d2…)
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `uploads.Check` → `Checked{Path,Shown,Size}` | `withArg` path/shown/size; `sendWithPrompt`+`callTab` | A7 | OK |
| 2 | E | `fileUploadVerdict` reads path/shown/size (part `<tab>:file_upload:<path>`), `need` | grant | A7 | OK |
| 3 | E | `onFileChooser` hook reads `backendNodeId` | `DOM.setFileInputFiles {files:[path]}` | A7 | OK (INV J9) |
| 4 | P/R | /upload logs `form.file.name/size/sha256` (A2); row reads `form.file.*` | verdict | A2 / CC2 | OK |

### CC3: value = `~/.ssh/lba-gate-absent`
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `Check` step 1 (`paths.Home`), step 4 text match before EvalSymlinks | `ErrBlocked` | A7 | OK |
| 2 | D | `failed(pathBlocked())` (tools.go:265); end line `cdp: null` | MCP failure | A7 | OK |
| 3 | R | audit end match `{…, "source":"builtin", "cdp":null}`; `source` is written only with a prompt (loop.go:183-186) | — | CC3 | **BROKEN (finding 1)** |

### CC4: value = `lba-console-load-error`, `lba-console-frame-error`
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `forward` (tools.go:270-282) | request | A8 | OK (pass-through allowed) |
| 2 | E | `onConsoleEvent` case in `handleEvent` after the session check (cdp.ts:663) | hook | A8 | OK |
| 3 | E | `withDomain` enable via `send`, then `domainOffFor` + `listFor` while the call is open (cdp.ts:154-156) | pair on `call.cdp` | A4 | OK |
| 4 | E | step 4 maps `args[].value`/`description` → `text`; filter, cut | `page.console` with `landedPage` header | A8 | OK |
| 5 | D | `pageBlock.Console`, `eachPageString` visits text/url (A1) | MCP, `***` (keepSent) | A1 | OK |
| 6 | R | `page_only`; cdp `paired`; save `cdp.0` from audit (row.go:660-712) | verdict | CC4 / A2 | OK |

### CC5: value = `Authorization: Bearer lba-test-token` → `***`
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | E | `networkRead` step 1: `Network.enable` (buffers 0) in each session | `listening: true` | B1 | OK |
| 2 | E | handleEvent cases for the five events by `requestId`; `maskHeaders` reads each name | entry with `***` | B1 | OK |
| 3 | E | step 3 reads the entry by `id` and site | `page.headers`, `result.listening` | B1 | OK |
| 4 | D | `pageBlock.Headers`, walk of name/value | MCP | A1 | OK |
| 5 | R | `expect.contains` (AM51) | verdict | CC5 / A2 | OK |
| 6 | P/R | /auth logs `form.auth` (A2); the row reads `auth` as a query key | — | CC5 vs A2 | **BROKEN (finding 3)** |
| 7 | E | Stop → `detachAll` → `resetTab` → `onResetTab` hook; next call `listening: true`, `cdp.0 = Network.enable` | — | B1 | OK |

### CC6: values = `page_scripts`; the `data-note` text in `page.script`
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `enabled: s.EvalJS` (A9), `setKey` eval_js (A1) | tools/list | A1, A9 | OK |
| 2 | E | step `stop`: `pageScriptsOn()` before block/site | `script_off` | A9 | OK |
| 3 | E | `handlePageScriptsMessage` → `setPageScripts` | `page_scripts` | A9 | OK |
| 4 | E | `checkShot`; `Runtime.evaluate` → `JSON.stringify(result.value)` | `page.script` | A9 | OK |
| 5 | D | `pageBlock.Script`, `detectStep` | `injection_suspected` (has a tab) | A1 | OK |
| 6 | R | audit end `{code: script_off, source: user}`: no prompt, so no `source` | — | CC6 | **BROKEN (finding 2)** |

### CC7: value = one JPEG frame for each call, then the GIF
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `recordGIF` via `sendWithPrompt`+`callTab` | request | B2 | OK |
| 2 | E | `runTool` after the handler → `takeFrame` → `checkShot`; `answer.cdp = [...call.cdp]` | frame; capture commands on the response (the `withSentCdp` keep, dispatch.ts:323-326) | B2 | OK |
| 3 | E | stop reads the recording | `result.frames` base64 (under the 64 MiB line limit, linecodec.go:13) | B2 | OK |
| 4 | D | override decodes frames, `gif.EncodeAll`, `OpenFile 0600` | `{path, frames, skipped}` via `o.Result` | B2 | OK |

### CC8: value = `state` of report-a.txt (`complete`) and report-redirect.txt (`declined`)
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | E | `hold` reads `source.client` (downloads.ts:522-554) → `logEntry`, `stateNow` | `download_log[client id]` | A10 | OK |
| 2 | E | `endItem` → `logChange(stateNow)`, `declined` kept; `handleDownloadChanged` reads `delta.state.current` | entry state | A10 | OK |
| 3 | E | `downloadsList` reads `download_log[call.client]` | page, no tab | A10 | OK |
| 4 | D | `readSuccess` no-tab rule: "has downloads" is unclear for `[]` | MCP | A1 | PARTIAL (finding 5) |
| 5 | D | `scanPages`/`compose:249` `injection_suspected` for a page with no tab | MCP flag | A1 | PARTIAL (finding 6) |

### CC9: value = `lba-clip-test`
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | D | `clipboardVariants` + `forward`; `text` masked in the audit | request | B3 | OK |
| 2 | E | `JSON.stringify(text)` in `Runtime.evaluate` in `withFocus` | system pasteboard | B3 | OK (J2) |
| 3 | E | `clipboardChord` → `pasteVerdict` → `need`; `commandsOf` `Meta+KeyV` | `commands:["paste"]` reads the pasteboard | B4 | OK (J3) |
| 4 | E | `refuseSecretCopy` reads `maskedRecord`/`readMask` | `secret_visible` | B4 | OK |
| 5 | E→D | read result form `{page:{clipboard}}` with no tab_id vs `readSuccess` (result.go:321) | MCP | B3 vs A1 | PARTIAL (finding 4; CC9 itself declines the read) |

### CC10: values = network list, recording, `page_scripts`, `download_log[client]`
| Hop | L | Read | Hand on | Owner | Status |
|---|---|---|---|---|---|
| 1 | E | `stopStep` → `detachAll("stop")` → `unlink` → `resetTab` → B1 `onResetTab` hook (cdp.ts:178-190, :514) | list gone | B1 | OK |
| 2 | E | `stopStep` → `stopRecordings()`; `onTabDropped`, `onClientGone`, `onTeardown` | `not_recording` | B2 | OK |
| 3 | E | `stopStep` → `setPageScripts(false)` | `script_off` | A9 | OK |
| 4 | E | `onClientGone(dropClientLog)` (hook gets the client id, dispatch.ts:108) | no list for `$client_a` | A10 | OK |
| 5 | E | `onTeardown(detachAll)` port_lost (worker.ts:137) → resetTab hook; `domainOff` at client_gone/leave | `listening: true`, `cdp.0 Network.enable` | B1, A4 | OK |

## Chain block ownership matrix
| Claim | Chain issue (exactly one) | Link issues whose ## Chain serves it | Neighbour mismatch |
|---|---|---|---|
| CC1 | CC1 | A1, A2, A6 | A1 Hands on (hash) is not in A6 Receives (finding 7) |
| CC2 | CC2 | A2, A7 | — |
| CC3 | CC3 | A7 | — |
| CC4 | CC4 | A1, A4, A8 | A1 Receives does not name A8's result (finding 7) |
| CC5 | CC5 | A1, A2, A4, B1 | A2 hands on `form.auth`, CC5 reads `auth` (finding 3) |
| CC6 | CC6 | A1, A9 | — |
| CC7 | CC7 | B2 | — |
| CC8 | CC8 | A1, A10 | — |
| CC9 | CC9 | A1, B3, B4 | B3 Hands on vs A1 readSuccess (finding 4) |
| CC10 | CC10 | A1, A4, A9, A10, B1, B2 | — |

Fixed since the first pass: findings 8-conduction.1, 2, 3, 4, 5, 6, 8, 9, and 10 (1 to 5). Of 8-conduction.7, the `contains` form and the Set-Cookie value are fixed. The `/auth` log field is not fixed (finding 3).

Pass criterion: NOT MET. CC3, CC5, and CC6 each have a hop with no reading line: gate rows that read values the code never writes. CC8 and CC9 have reads that are unclear at the daemon.

## 11-criteria

### 1. Coverage of each criteria row (plan 9.4 against the 28 Proves lines and the 9.3 G steps)

| Row | Kind | Proved by (9.4) | Proves lines that cite it | G step | Covered | Note |
|---|---|---|---|---|---|---|
| T11 | T | A6, CC1, G1 | A6, CC1 | G1 | yes | |
| T12 | T | A8, CC4, G1 | A8, CC4 | G1 | yes | |
| T13 | T | B1, CC5, G1 | B1, CC5 | G1 | yes | |
| T14 | T | A7, CC2, CC3, G1 | A7, CC2, CC3 | G1 | yes | |
| T15 | T | A9, CC6, G1, G2 | A9, CC6 | G1, G2 (A9-stop is g2) | yes | first-pass fix applied |
| T16 | T | B2, CC7, G1, IMG | B2, CC7 | G1, IMG | yes | |
| T22 | T | B5, CC8, CC9, G1 | B5, CC8, CC9 | G1 | yes | |
| T20-P1 | T | A4, B1, B5, G1 | A4, B1, B5 (infra A1-A3) | G1 | yes | first-pass fix applied |
| T10-P1 | T | A6-A10, B1-B4, G1 | A6, A7, A8, A9, A10, B1, B2, B3, B4 | G1 | yes | |
| T7-P1 | T | A8, A9, B1, B2, B4, CC4, CC7, G1 | A8, A9, B1, B2, B4, CC4, **CC6**, CC7 | G1 | yes | CC6 missing from Proved by (finding 3) |
| T24-P1 | T | A1, A8, A9, A10, B1, B3, CC6, G1 | A1, A8, A9, A10, B1, B3, CC6 | G1 | yes | |
| UC2 | T | A6, CC1, G1 | A6, CC1 | G1 | yes | |
| UC11 | T | B4, CC9, G1 | B4, CC9 | G1 | yes | |
| UC17 | T | A1, SIZE | A1 | SIZE | yes | G1 text also claims a SIZE row that does not exist (finding 5) |
| UC20 | T | G3 | infra B5 | G3 | yes, but the text says "M3 gates", and G3 runs only the M3 rows (finding 4) | |
| UC12 | T | A1, A6-A10, B1-B3, G1 | A1 only | G1 | yes (A1 + G1) | 8 named issues do not cite it; A9 has the criterion (line 1703) but not the ID (finding 3) |
| UC18 | T | A6-A10, B1-B3, G1 | none (A1 as infra) | G1 (NR-max, A6-bad) | yes, through G1 only | loop-breaker half has no G1 row (finding 3) |
| UC29 | T | A7, CC2, G1 | **none** | G1 (CC2-button/-decline/-two, uc UC29) | yes, through G1 only | A7 and CC2 Proves lines lack it (finding 3) |
| UC21 | E | A5, C1, T23R | C1; infra A5 | T23R | yes | |
| UC22 | UC | A5 | A5 | — | yes | |
| UC23 | UC | A5 | A5 | — | yes | |
| UC26 | T | A4, CC10, G2 | A4, CC10 | G2 | yes | IMG of g2 image unplaced (finding 6) |
| UC27 | T | A10, CC8, G1 | A10, CC8 | G1 | yes | |
| UC28 | T | A10, CC8, G1 | A10, CC8 | G1 | yes | |
| UC24 | UC | C2 | C2 | — | yes | |
| UC25 | UC | C2 | C2 | — | yes | |
| SMOKE | A | C1, P | C1 | P | nominal: P cannot run on the planned real-profile mode (finding 1), and the 9.3 command is wrong (finding 2) | |

### 2. Proves line citations (28 drafts)

| Draft | Proves | Unknown IDs |
|---|---|---|
| A0 | infra UC1-UC29 | none (UC IDs) |
| A1 | UC17, T24-P1, UC12; infra T10-P1, T20-P1, T7-P1, UC13-UC16, UC18 | none (CC1-CC10 removed: first-pass fix applied) |
| A2 | infra UC1-UC29, T20-P1 | none |
| A3 | infra UC1-UC11, T20-P1 | none |
| A4 | T20-P1, UC26 | none |
| A5 | UC22, UC23; infra UC21 | none |
| A6 | T11, UC2, T10-P1 | none |
| A7 | T14, T10-P1 | none |
| A8 | T12, T7-P1, T24-P1, T10-P1 | none |
| A9 | T15, T7-P1, T24-P1, T10-P1 | none |
| A10 | UC27, UC28, T24-P1, T10-P1 | none |
| CC1 | T11, UC2 | none |
| CC2, CC3 | T14 | none |
| CC4 | T12, T7-P1 | none |
| CC6 | T15, T24-P1, T7-P1 | none |
| CC8 | T22, UC27, UC28 | none |
| B1 | T13, T20-P1, T10-P1, T7-P1, T24-P1 | none |
| B2 | T16, T10-P1, T7-P1 | none |
| B3 | T10-P1, T24-P1 | none |
| CC5 | T13 | none |
| CC7 | T16, T7-P1 | none |
| B4 | UC11, T10-P1, T7-P1 | none |
| CC9 | T22, UC11 | none |
| CC10 | UC26 | none |
| B5 | T22, T20-P1; infra UC20 (SIZE, UC32 of G3) | none |
| C1 | UC21, SMOKE | none |
| C2 | UC24, UC25 | none |

Rows data `proves`: `T7-P1` / `T24-P1` now used (CC4-mask, CC6-run, CC7-secret). First-pass fix applied. CC IDs in `proves` follow the M2.2 convention (m22 rows).

### 3. Real-run rows (who, cost, window, command), tested against origin/project/13

| Row / step | Who | Cost | Window | Exact command | Verdict |
|---|---|---|---|---|---|
| UC21 / T23R | gate subagent, remote Mac; the person exports the Hermes hosted key (M3 D15) | hosted Sonnet 5.5 in 2 cells (2 tasks × 2 cells × 1 run; `testRuns["T23"]=1`, default modes deferred/eager are one mode each, main.go:52, grid.go:281-291), Claude Code plan usage, oMLX time | after C1 merges and after G3, Mac idle and unlocked, one live run | C1 staging (full `tasks/` copy, then t23r.json) + `clientrun grid --test T23 --cells ... --task ... --out` (flags exist, main.go:120-133) | pass. Nit: no build prerequisite (finding 7) |
| SMOKE / P | 9.3: the person with a gate subagent; C1: a subagent, with the person for the config line and the site prompt | Claude Code plan usage, 5 runs (claude-sonnet t8_modes = [eager]) and the person's minutes | after G1, G2, G3, T23R, before the merge of `m4` | **9.3 says `make acceptance-m3-c`**, which per the M3 C1 draft has no `--cells`/`--cell` and runs the M3 T8 tasks in every model cell. C1 has a different command. `--real-profile` exists on no branch, and its planned rule 4 (pages under `m3/t8/`) and rule 1 (no prompt clicks) refuse or stall the p.json tasks | **fail** (findings 1, 2) |
| G3 (UC20) | gate subagent, remote Mac (AM31) | no model | about 90 min | targets exist (project/13 Makefile:186 `acceptance-m3-rows`) | ok; the criterion text overclaims (finding 4) |
| IMG (T16) | second subagent | kind T (not required) | 10 min; no order after G1 and G2 | "the subagent reads the images" | not required for kind T; placement gap (finding 6) |

### 4. Issue acceptance criteria that name a real run, a person, a gate step, or a gap row

| Draft | Criterion | Verdict |
|---|---|---|
| A6-A10, B1, B4, CC1-CC10 | live `gaterun run ... --only <ids>` on a scratch Chrome | allowed (D43) |
| A2 | `make acceptance-m4` / `-lifecycle` with M4-RUNNER rows, scratch Chrome, "no person" | allowed (first pass, D43) |
| A3 | `make investigate-m4` (INV, owned by the A3 agent in 9.3); D33_STOP halt | allowed |
| A0, A5 | halt comment for the person | precondition halt of an intake/base issue (first pass did not confirm it) |
| CC2, CC6, CC7, CC9, CC10 | "has the image check ... for step IMG" | ok: the row carries the check, and IMG reads it |
| C1 | criteria stop at the dry runs and the record parts `not run`; the title no longer names a rerun | ok (first-pass fix applied). The 4672 dry run expects an ANSWER line that the real-profile mode would not click (finding 1) |
| C2 | records `not run` (AM20) | ok |
| any | "gap row" wording | none found |

Pass criterion result: **not met**. Every row is covered by a Proves line or a G step, and no Proves line cites an unknown ID. But the real-run row SMOKE has a step P whose 9.3 command is wrong, and whose tasks the real-profile mode that it depends on refuses (findings 1 and 2). Smaller gaps: the Proved by and Proves lines disagree for UC12, UC18, UC29, and T7-P1, the UC20 text overclaims, G1 names a SIZE row that does not exist, IMG has no place after G2, and T23R has no build step.
