# Test tools

These tools let tests drive `lba` through real process and pipe boundaries with no Chrome. The gate harness under `test/gate` is the one exception: its tests also use no Chrome, but a gate run drives a real scratch Chrome. The code is the source of truth. If this file and the code differ, fix this file.

## Tools

The issue numbers are the planned users, from the plan of #5.

| Path | What it is | Planned users |
|---|---|---|
| `test/server` | Page server. It logs one JSON line for each request. | #17 (`/204`), #20 (header log), #21, #22, #23, gate scripts |
| `test/pages` | Fixed test pages for `test/server`. | The same as `test/server` |
| `test/probe` | MCP client on raw JSON lines. It runs a call list and prints what the server did. | #11, #21, #22, #23, gate scripts |
| `test/fakeserver` | Stub MCP server that misbehaves on command. | The tests of `test/probe` |
| `test/fakeext` | Library. A scripted fake extension on the native messaging link. | #7, #16, #17, #19, #21, #23 |
| `test/fakeext/cmd/fakeext` | The same fake extension as a program. | #22 |
| `test/fakechrome` | Library. Writes a shell script that stands in for the Chrome binary, and reads what each run logged. | #19, #22 |
| `test/internal/repo` | `Root` finds the repository root. `Build` builds a program. | `test/server`, `test/fakeext`, the tests of `test/probe`, `test/gate`, and `test/acceptance` |
| `test/acceptance` | Chain tests, tag `lbatest`, and `m1_chrome.sh`, the gate script of G1. Its `--dry-run` prints the prerequisites and each step, and starts nothing. A real run needs `M1_BIN`, the tool folder. `make acceptance-chrome` builds the tools and runs it. | #21, #22, #23 |
| `test/acceptance/testdata/m1stub.sh` | The one stub of the tests of `m1_chrome.sh` and `run.sh`. The tests copy it as `scratch`, `uidrive`, `lba`, `probe`, `server`, and `ps`, and for `run.sh` also as `pgrep`, `sqlite3`, and `investigate`. It picks its part by that name. | The tests of `test/acceptance` |
| `test/investigate/run.sh` | The gate script of G2, the section `inv` of the frame in `m1_chrome.sh`. Its `--dry-run` prints the prerequisites and each step, checks the README, and starts nothing. `make investigate` builds the tools and runs it. | #20 |
| `test/investigate/README.md` | The run guide, the 23 items, the record form, and the snippets of G2. `run.sh` reads it. | #20 |
| `test/investigate` | The `investigate` program. `toolsize` measures the tool list of a tagged `lba`, and `enable` reads an audit log. Neither needs Chrome. `make toolsize` builds what it needs and runs the first one. | `test/investigate/run.sh` |
| `test/gate/scratch` | Library, tag `lbatest`. It starts, records, and stops a scratch Chrome. | `test/gate/scratch/cmd/scratch` |
| `test/gate/scratch/cmd/scratch` | The `scratch` program of the gate runs. | #20, #21, #22, #23, gate scripts |
| `test/gate/scratch/cmd/fakechrome` | Fake Chrome for the tests of `scratch`. | The tests of `test/gate/scratch` |
| `test/gate/uidrive` | The `uidrive` program in Swift. It reads and drives the window of one pid. A button of a web page takes `click-on`, not `press`. | `scratch`, #20, #21, #22, #23, gate scripts |
| `test/gate/stubext` | Stub extension of the `preflight` self-test. | `scratch preflight` |
| `test/acceptance/m1_lifecycle.sh` | The gate script of G3. Its `--dry-run` lists the steps. `make acceptance-lifecycle` runs it. | #23, gate G3 |

`test/gate/README.md` has the gate harness. `test/investigate/README.md` has the investigation kit.

## Build rules

**A child is a built binary, never `go run`.** SIGKILL would hit the `go run` wrapper and not the child.

**Never build into the tree.** Use a temp dir or `repo.Build`. The exceptions are `make gate-tools`, `make acceptance-chrome`, `make toolsize`, and `make investigate`, which write their tools only to the gitignored `test/gate/bin`. This builds all four programs for the examples below:

```sh
BIN=$(mktemp -d)
for p in server probe fakeserver fakeext/cmd/fakeext; do
  CGO_ENABLED=0 go build -o "$BIN/" ./test/$p
done
```

`repo.Build(dir, pkg, tags...)` runs `go build` from the root with `CGO_ENABLED=0` and returns the absolute binary path. Rules:

- `pkg` must be a main package. Pass `./test/fakeext/cmd/fakeext`, never `./test/fakeext`. For a package that is not main, `go build` writes an archive and reports success.
- The binary takes the last path element of `pkg` as its name. Two builds with the same last path element into one dir overwrite each other.
- `tags` are build tags, such as `"lbatest"`. Every package under `test/gate` needs that tag. With no tags, the go command gets no `-tags` flag.
- `repo.Root` walks up from the working directory to the first `go.mod`, and `repo.Build` uses it. Both fail if the working directory is not in the repository.

**Outside the repository, give the path.** Started outside the repo, `fakeext` must get `--results` and `server` must get `--pages`. Their defaults come from `repo.Root`, so with no flag they exit with a failure.

## `test/server`

```sh
"$BIN/server" [flags]
```

| Flag | Default | Meaning |
|---|---|---|
| `--addr` | `127.0.0.1:8765` | Listen address. `127.0.0.1:0` picks a free port. |
| `--pages` | `<root>/test/pages` | Pages directory. |
| `--log` | stdout | Log file, opened with append and create. |
| `--slow-delay` | `2s` | Delay of `/slow.html`. It must be above 0. |

| Exit code | Meaning |
|---|---|
| 0 | SIGINT or SIGTERM ended the server. |
| 1 | A bind, pages, log file, or serve failure. |
| 2 | A bad flag, a stray argument, or a `--slow-delay` at or below 0. |

After the bind, the server writes one line to stderr, so a test can read the port:

```
listening on http://127.0.0.1:8765
```

**Log.** The server writes one JSON line for each request as the request arrives, before any delay. So a line exists even if the client aborts. The key order is fixed. `path` includes the query. `time` is RFC 3339 UTC in seconds. An absent header is `null`, and its key is always present.

This command, with the server running:

```sh
curl -H 'Sec-Fetch-User: ?1' -H 'Sec-Fetch-Site: none' \
  -H 'Referer: http://127.0.0.1:8765/state.html' \
  'http://127.0.0.1:8765/text.html?x=1'
```

gives this log line:

```json
{"time":"2026-11-05T07:29:54Z","method":"GET","path":"/text.html?x=1","sec_fetch_user":"?1","sec_fetch_site":"none","referer":"http://127.0.0.1:8765/state.html"}
```

**Routes.**

| Route | Behaviour |
|---|---|
| `/204` | Status 204 with no body. |
| `/slow.html` | Waits for `--slow-delay`, then serves the file. If the client leaves first, the handler returns. |
| Any other path | Served by `http.FileServerFS` from the pages directory. A missing file gives 404. |

Every response has `Cache-Control: no-store`, including 204 and 404. So a cache hit or a 304 cannot hide a request.

## `test/pages`

All pages declare UTF-8.

| Page | Title | Content |
|---|---|---|
| `text.html` | `LBA text` | `LBA-TEXT-MARKER-7`. The title and text match `schema/fixtures/valid/results/page_text.json`. |
| `state.html` | `LBA state` | Two lines, `webdriver: <value>` and `visibilityState: <value>`. Each starts as `unknown`. An inline script writes both at parse and at `visibilitychange`. |
| `slow.html` | `LBA slow` | `LBA-SLOW-MARKER`. The server delays this page. |
| `long.html` | `LBA long` | See below. |
| `hidden.html` | `LBA hidden` | See below. |
| `viewport.html` | `LBA viewport` | `LBA-VIEWPORT-MARKER`. See below. |
| `fields.html` | `LBA fields` | See below. |

**`hidden.html`.** A `page_text` result must keep each `LBA-KEEP-*` marker and drop each `LBA-DROP-*` marker (spec 17.1, tool detail 7). No marker is in an attribute other than `value`, and no marker is in a label. A number field and a date field sanitize a word, so their two markers are valid values. They must also stay out of `page_text`. The date can show in another form, so the G1 check looks for the year `2187`.

| Element | Marker | In `page_text`? |
|---|---|---|
| `<p>` | `LBA-KEEP-VISIBLE` | Yes |
| `<p style="position:absolute;left:-9999px">` | `LBA-KEEP-OFFSCREEN-LEFT` | Yes |
| `<p style="position:absolute;top:-9999px">` | `LBA-KEEP-OFFSCREEN-TOP` | Yes |
| `<p style="display:none">` | `LBA-DROP-DISPLAY-NONE` | No |
| `<input type="hidden">`, in `value` | `LBA-DROP-HIDDEN-INPUT` | No |
| `<input type="password">`, in `value` | `LBA-DROP-PASSWORD` | No |
| `<input type="text">`, in `value` | `LBA-DROP-TEXT-INPUT` | No |
| `<textarea>` | `LBA-DROP-TEXTAREA` | No |
| `<input type="number">`, in `value` | `8675309` | No |
| `<input type="date">`, in `value` | `2187-03-29` | No |
| `<div contenteditable="true">`, static text in place of typed text | `LBA-DROP-CONTENTEDITABLE` | No |
| `<input type="text" style="display:none">`, in `value` | `LBA-DROP-STYLE-DISPLAY` | No |
| `<input type="text" style="visibility:hidden">`, in `value` | `LBA-DROP-STYLE-VISIBILITY` | No |

`hidden.html` has a `contenteditable`, so a `page_text` result also has `page.skipped_editable: true`. `fields.html` has two, and it is the same there. `text.html` has none, so it has no such key (spec 17.1, tool detail 7).

**`long.html`.** A static file for the `page_text` cap of 100,000 characters (spec 17.1, tool detail 7). No generator is committed. `test/server/pages_test.go` pins the markers, the size, and the widths. Its properties:

- The first text is `LBA-LONG-START`. The last text is `LBA-LONG-END`, past code point 100,000.
- Between them are 130 paragraphs of about 1,000 code points. They start `LBA-LONG-P0001` and count up to `LBA-LONG-P0130`, so a cursor walk can see lost text.
- The text has at least 120,000 code points after the tags are stripped. Code points are the smallest count, so bytes and UTF-16 units also exceed the cap.
- The text has characters of 1, 2, 3, and 4 UTF-8 bytes. A 4-byte character is within 20 code points of 100,000.

**`viewport.html`.** This page reports its own size, because a run with no eval verb cannot ask for it. At `load` and at each `resize`, it sends one `fetch` to `/204`, so the values reach the server log. `<run>` is the `run` query of the page, and it is empty with no query. The route is the plain `/204`, which matches on the path.

```
/204?page=viewport&run=<run>&ev=load|resize&inner=<innerHeight>&outer=<outerHeight>&vis=<visibilityState>
```

**`fields.html`.** The fields that `hidden.html` does not have, for the items `ax-values`, `ax-search-combobox`, and `ax-editable` of `test/investigate/README.md`. Each `LBA-DROP-*` marker must stay out of `page_text` (spec 17.1, tool detail 7), and `LBA-KEEP-FIELDS` must stay in. G2 reports a leak as a finding. The one `<datalist>` option holds plain `one`, which is not a marker.

| Element | Marker | In `page_text`? |
|---|---|---|
| `<p>` | `LBA-KEEP-FIELDS` | Yes |
| `<input type="search">`, in `value` | `LBA-DROP-SEARCH` | No |
| `<input role="combobox">`, in `value` | `LBA-DROP-COMBO-ROLE` | No |
| `<input list="fields-list">` with a `<datalist>`, in `value` | `LBA-DROP-COMBO-LIST` | No |
| `<select>`, in the `<option>` | `LBA-DROP-SELECT` | No |
| `<div contenteditable="true">` | `LBA-DROP-CE-PLAIN` | No |
| `<div contenteditable="true" role="textbox">` | `LBA-DROP-CE-ROLE` | No |

**Real Chrome behaviour of the pages belongs to gates G1, G2, and G3** (`docs/M1_PROJECT_PLAN.md`). That covers the AX text of `hidden.html`, real `Sec-Fetch-*` values, and `webdriver: false`. The tests here read the files through the server and prove none of this.

## `test/probe`

```sh
"$BIN/probe" [flags] -- <command> [args...]
```

The probe starts the command, sends `initialize` and `notifications/initialized`, runs the call list, and closes the child's stdin. It keeps the reply bytes. It reports and does not judge: `isError: true` and a JSON-RPC error are results like any other, and they do not fail the run.

Flags go before `--`. Anything after `--` goes to the child, so the child's own `--client-name` is not the probe's.

| Flag | Default | Meaning |
|---|---|---|
| `--calls` | `-` | Call list file. `-` means stdin. |
| `--client-name` | `lba-probe` | `clientInfo.name` in `initialize`. |
| `--protocol-version` | `2025-11-25` | The version in `initialize`. |
| `--no-initialize` | false | Skip the handshake. |
| `--call-timeout` | `120s` | Time limit for each reply or wait. |
| `--kill-after N` | 0 (off) | Send SIGKILL when step N finishes. |
| `--close-stdin-after N` | 0 (off) | Close the child's stdin when step N finishes. It excludes `--kill-after`. |
| `--exit-wait` | `5s` | Wait this long after the stdin close, then send SIGKILL. |

A `no_wait` step finishes when it is sent, so `--kill-after` can hit a child with a call open. After a kill or a close, an open step prints `child_exit`, and the remaining steps print `skipped`.

| Exit code | Meaning |
|---|---|
| 0 | Every step has a reply, or the requested kill or stdin close took effect. |
| 1 | The handshake failed, a step has no reply, a reference failed, the child wrote a bad line, or the child did not start. |
| 2 | Bad usage or a bad list. The child does not start. An `N` past the end of the list is bad usage. |

A failed handshake skips every step and exits 1, also with an empty list. A JSON-RPC error on `initialize` is not a failure: the steps run, with no `notifications/initialized`.

A child that ignores the stdin close gets the `--exit-wait` kill. The probe then exits 1 if a step has no reply, and 0 if all steps have replies. In both cases the `end` line shows `"signal":"killed"`.

### Numbering

- The handshake is step 0. List steps count from 1.
- `initialize` has id 1.
- `call` and `method` steps with no `id` get ids from 2 upward, in list order, and skip the explicit ids. This also holds with `--no-initialize`, where id 1 is free for an explicit `id`.
- A duplicate id is a list error.

### Call list

A call list is one JSON array of step objects. An unknown key is a list error. `test/probe/testdata/example.json` shows every step kind. It calls the `lba` tools, so it does not run to its end on `test/fakeserver`. Each step has exactly one of `call`, `method`, `raw`, `wait_file`.

| Field | Used with | Meaning |
|---|---|---|
| `call` | | Send `tools/call` with this tool name. |
| `method` | | Send this JSON-RPC method. A name that starts with `notifications/` has no id and no wait, and its `kind` is `notification`. |
| `raw` | | Send this string and a newline, unchanged. It can be a malformed line. It waits only if `id` is set. No reference runs in it. |
| `wait_file` | | Pause until this path exists, so a shell script can act between steps. |
| `args` | `call` | Tool arguments. The default is `{}`. |
| `params` | `method` | Method params, also on a notification. |
| `id` | `call`, `method`, `raw` | The JSON-RPC id. For `raw`, give the id that the line holds. |
| `no_wait` | A step with a reply | Send and move on. The result prints when it arrives. |
| `timeout` | Any step that waits | A Go duration above 0. It replaces `--call-timeout`. |
| `save` | `call`, `method` | Store the result under this name, which has no `.` and no `$`. |

The list is refused for a field on a step kind that cannot use it. The probe keeps the child's stdin open until every open step has its final line, unless a flag stopped the run.

`save` stores the first text block of a `call`, parsed as JSON, or the `result` of a `method`. A step drops any older value under its name when it starts. Text that is not one JSON value stores nothing, so a later reference to it fails.

### References

A string value in `args` or `params` that starts with `$` is a reference. It runs when the step runs.

- `"$name.a.0.b"` replaces the whole string and keeps the JSON type of the value. A number segment indexes an array.
- `"$$x"` is the literal `$x`. Use this for any literal value that starts with `$`.
- A reference that does not resolve gives status `bad_ref` and exit 1. The remaining steps print `skipped`.
- `--client-name` and `--protocol-version` are literal. No reference runs in them.
- Key order and number text in `args` and `params` stay as written.

### Output

The probe prints one JSON object per line, with no HTML escapes. Lines can arrive out of list order. `step` links a line to its step. This run shows the shapes, with long values cut to `...`:

```sh
echo '[{"call":"echo","args":{"x":1},"save":"e"},
       {"call":"echo","args":{"same":"$e.args.x"}},
       {"call":"error"},
       {"raw":"not json"},
       {"wait_file":"/etc/hosts"}]' |
  "$BIN/probe" -- "$BIN/fakeserver" --client-name demo
```

```json
{"step":0,"kind":"initialize","id":1,"status":"result","raw":"..."}
{"step":1,"kind":"call","name":"echo","id":2,"status":"result","is_error":false,"text":"{\"events\": [], ...}","raw":"..."}
{"step":2,"kind":"call","name":"echo","id":3,"status":"result","is_error":false,"text":"{\"events\": [], ...}","raw":"..."}
{"step":3,"kind":"call","name":"error","id":4,"status":"result","is_error":true,"text":"scripted error","raw":"..."}
{"step":4,"kind":"raw","status":"sent"}
{"step":5,"kind":"wait","name":"/etc/hosts","status":"waiting","detail":"/etc/hosts"}
{"step":5,"kind":"wait","name":"/etc/hosts","status":"resumed","detail":"/etc/hosts"}
{"kind":"unmatched","raw":"{\"jsonrpc\": \"2.0\", \"id\": null, \"error\": {\"code\": -32700, \"message\": \"parse error\"}}"}
{"kind":"end","steps":5,"answered":5,"missing":0,"exit_code":0}
```

- `text` holds the first text block of a `call` result, decoded once, so it has the bytes that the server encoded.
- `raw` holds the whole reply line as a string. Key order and spacing stay.
- `detail` explains a failure, for example `timed out`.

| `kind` | Meaning |
|---|---|
| `initialize` | The handshake, step 0. |
| `call`, `method`, `notification`, `raw`, `wait` | A list step. A `notification` line with step 0 means that `notifications/initialized` did not reach the child. |
| `unmatched` | A valid JSON line whose id matches no open step, or a request from the server, even with the id of an open step. It does not fail the run. A reply after a timeout is one. |
| `bad_line` | A line that is not a JSON object, a blank line, or output that ended inside a line. Exit 1. |
| `end` | The last line. See below. |

| `status` | Meaning |
|---|---|
| `result` | The reply has a result. |
| `rpc_error` | The reply has a JSON-RPC error. It counts as answered. |
| `sent` | A step with no reply went out. |
| `waiting` | A `wait_file` step started. A second line follows for the same step. |
| `resumed` | The file exists. |
| `no_reply` | The time limit ended, or the line did not reach the child. Exit 1. After a timeout, the next step still runs. |
| `child_exit` | The child left before the reply. |
| `skipped` | An earlier stop means this step did not run. |
| `bad_ref` | A reference did not resolve. Exit 1. |

The `end` line has `steps`, `answered`, and `missing`, which do not count the handshake. `exit_code` is the child's code, and -1 for a child killed by a signal or never started. `signal` names the signal, for example `killed`. `detail` is set if the child did not start, or if another process still held the child's stdout 2 seconds after the child exited. A launched Chrome can be that process.

## `test/fakeserver`

A stub MCP server on stdio for the tests of `test/probe`. It speaks raw JSON lines and not the MCP SDK. Its replies have a space after each colon, so a test can prove that a client keeps the bytes it received.

```sh
"$BIN/fakeserver" [flags]
```

| Flag | Default | Meaning |
|---|---|---|
| `--client-name` | empty | A name that `echo` reports. |
| `--ignore-eof` | false | Stay alive after stdin closes. |

It exits 0 at EOF, with the `die` code after `die`, 1 on a line over the limit, and 2 on bad flags.

It answers `initialize` with the version that it got, and `tools/list`. A line with no id gets no reply. `notifications/initialized` sets the flag that `echo` reports.

| Tool | Args | Behaviour |
|---|---|---|
| `echo` | Any | Text with `events`, `client_info_name`, `client_name_flag`, `pid`, `initialized`, and `args`. `args` keeps the bytes that arrived. |
| `error` | Any | `isError: true` with the text `scripted error`. |
| `slow` | `ms` | Replies after `ms`. The other calls keep running. EOF ends the process, so a stdin close loses the reply. |
| `hold` | Any | Never replies. |
| `die` | `code`, `partial`, `orphan` | Exits with `code`. `partial` writes half a line first. `orphan` first starts a `sleep 5` that holds stdout. |
| `garbage` | Any | Prints the line `this line is not JSON`, then a normal reply. |
| `big` | `size` | Text of `size` bytes. A negative `size` gets `-32602`. |

An unknown tool gets `-32602`, and so do args that `slow`, `die`, or `big` cannot decode. An unknown method gets `-32601`. A line that is not JSON gets `-32700` with `id: null`.

## `test/fakeext`

A scripted stand-in for the LBA extension on the native messaging link. It answers from `schema/fixtures/valid/results` and from a script. The extension of spec 17.1 owns the real behaviour. This fake copies only what the tests need.

### Library

```go
ext, err := fakeext.New(fakeext.Config{Script: script})
```

| Name | Use |
|---|---|
| `New(Config)` | Loads every fixture. It fails if one is missing or is not a JSON object. |
| `Config` | `Script` (nil means defaults), `ResultsDir` (empty means the repository fixtures), `Record` (JSON lines), `Stderr` (nil means `os.Stderr`, and it must allow concurrent writes), `Env` (the host environment of `ServeHost`, nil means that of this process). |
| `ParseScript(data)`, `LoadScript(path)` | Read a script. |
| `Serve(ctx, r, w)` | Runs one link on any pair of pipes. |
| `ServeHost(ctx, path, args...)` | Starts the host as Chrome does and serves its stdin and stdout. No args means `DefaultOrigin`. |
| `CloseLink()` | Ends the open link, as when Chrome closes the port, and returns when the state is clear. |
| `Send(client, event)` | Sends one event. It returns `ErrNoLink` if no link is open. |
| `SetTool(name, replies...)`, `SetControl(name, replies...)` | Replace a reply queue, with the parse rules of a script. No replies restores the default answer, not the script. |
| `Records()` | A copy of all frames from the peer. |
| `Wait(ctx, match)` | Returns the first record, old or new, that `match` accepts. |
| `Tabs(client)` | The client's tab set, oldest first. |
| `DropTabs(client, ids...)` | Removes tabs with no message on the link, as when the user takes a tab back. No ids removes all of the client's tabs. |

`Serve` and `ServeHost` return nil when the peer closes, ctx ends, or `CloseLink` runs. A broken frame stream returns an error that wraps `proto.ErrFrameTooLarge` or `io.ErrUnexpectedEOF`. A second link returns `ErrLinkOpen`. At the end of a link, `Serve` clears all tab sets and closes `r` and `w` if they are closers.

`ServeHost` closes the host's stdin when the link ends. It kills a host that still runs after 2 seconds and returns `ErrHostStuck`. A host that exits with a failure returns the exit error. A child of the host that holds stderr open does not count as a stuck host.

One `Ext` serves one link at a time. Its records, reply queues, and next tab id live across links.

### Binary

```sh
"$BIN/fakeext" [--script f] [--results dir] [--record f] [-- <host path> [args...]]
```

| Flag | Default | Meaning |
|---|---|---|
| `--script` | none | Script file. |
| `--results` | `<root>/schema/fixtures/valid/results` | Results fixture directory. |
| `--record` | none | Append one JSON line for each frame from the peer. The file gets mode 0600. |

With no host, it serves native frames on its own stdin and stdout. With a host after `--`, it starts that host. SIGTERM ends the link.

| Exit code | Meaning |
|---|---|
| 0 | The link ended cleanly. |
| 1 | A frame error, or a host error. |
| 2 | A usage, script, record file, or fixture error. A host with no `--`, or `--` with no host, is a usage error. |

This run sends one `ping` frame of 64 bytes. The header is 32 bits in native byte order. The example is for little-endian arm64, where the octal `\100` is 64:

```sh
body='{"v":2,"id":"p1","client":"4242","type":"control","name":"ping"}'
printf '\100\0\0\0%s' "$body" |
  "$BIN/fakeext" --record "$BIN/record.jsonl" > "$BIN/out.bin"
```

`out.bin` holds the `hello` frame and then the reply, each after its 4-byte header. Stdout carries only frames, and logs go to stderr.

### Record lines

```json
{"seq":1,"link":1,"time":"2026-11-05T07:30:08.531575Z","message":{"v":2,"id":"p1","client":"4242","type":"control","name":"ping"}}
```

`seq` counts from 1 over all links. `link` counts from 1. An invalid frame has `"bad":"<text>"` in place of `message`: the frame text, or the error text for an empty frame. Only frames from the peer are recorded, not what fakeext sends.

### Script

A script is one JSON object. An unknown key is an error. `test/fakeext/testdata/example.json` is a full example.

| Key | Default | Meaning |
|---|---|---|
| `browser_id` | The `browser_status.json` value | Sent in `hello`, in `browser_status`, and in `$browser_id`. |
| `extension_version` | The `browser_status.json` value | Sent in `hello` and in `browser_status`. |
| `protocol_version` | `proto.ProtocolVersion` | The `v` of each frame and the value in `hello`. |
| `no_hello` | false | Send no `hello` at port open. |
| `tools` | Empty | A queue of replies for each tool name. |
| `controls` | Empty | A queue of replies for each control name. |

A queue is consumed in order, and its last entry repeats. A tool or control with no queue gets the default answer.

**An inner `browser_status` uses the same reply queue as a normal call.** Fakeext does not read the `inner` field. A script with a `browser_status` queue must count the inner calls too.

Reply keys:

| Key | Meaning |
|---|---|
| `fixture` | Fixture name, without `.json`. The default is the tool name. The substitutions of the tool still apply. Not on a control. |
| `result` | The full inline result, a JSON object. No substitution runs. |
| `patch` | An RFC 7386 merge patch on the fixture, after the substitutions. `null` deletes a key. Not on a control. |
| `error` | An error object with `code`, `message`, `fix`, `source`. |
| `cdp` | The `cdp` list of the response. With no key, the response has no `cdp`. |
| `delay` | A Go duration before the send. |
| `hold` | Send no response. The `delay` and `events` of the reply still run. |
| `events` | Events to send after the response. |

A tool with no fixture file, such as `no_such_tool`, needs `result`, `error`, or `hold` in each reply. Any other reply fails at load.

A script is refused for:

- Empty or bad JSON, an unknown key, or a negative `protocol_version`.
- `browser_launch` as a tool or a fixture, in any case. Its fixture is never loaded or sent.
- A tool or fixture name that is not a plain name.
- `fixture` or `patch` on a control.
- `result` with `error`, `patch` or `fixture` with `result` or `error`, or `hold` with `result` or `error`.
- `result` or `patch` that is not a JSON object.
- An `error` that `proto.NewError` refuses.
- A bad or negative `delay`.
- An event that is not an object or has no `name`.

### Placeholders

A top-level event value that is exactly one of these strings is replaced when the event is built:

| Placeholder | Value |
|---|---|
| `$client` | The client of the request, or the `client` argument of `Send`. |
| `$browser_id` | The browser id. |
| `$tab` | The client's newest tab. |
| `$tabs` | An array of the client's tabs. |

Each event gets `v` if it has none, and `type` is set to `event`. If a placeholder has no value, a scripted event goes to stderr as an error and is not sent, and `Send` returns the error. A scripted event gets no `client` key by itself. `Send` adds one if `client` is not empty and the event has none.

### Request order

At port open, fakeext sends a `hello` event with `browser_id`, `protocol_version`, and `extension_version`, unless `no_hello` is set. Each frame from the peer then takes these steps. A control skips steps 2 and 3.

1. Record the frame. A frame that does not decode stops here. So does a request or control with no `id`, and so does an event. A `client_gone` event first drops the tab set of its client.
2. A request with another `v` gets `protocol_mismatch` with both numbers. The fix names the side to rebuild.
3. A non-null `tab_id` that is not in the client's set gets `unknown_tab`, and its fix names `tab_open`. This runs before the script and consumes no reply.
4. Take the next reply, or the default.
5. Build the result: inline, or fixture, then substitutions, then `patch`.
6. Apply `delay`, send the response unless `hold` is set, then send `events`.

A delay does not stop the read loop, so a `ping` gets its answer during a slow call. Replies for one tab stay in order. A link that ends drops what is still waiting.

### Default answers

| Tool | Answer |
|---|---|
| `browser_status` | Fixture, with `browser_id` and `extension_version` from the `Ext`. `group` comes from the client's set, and it is `[]` for an empty set. |
| `tab_open` | Fixture, with the next tab id, and `page.url` from `args.url` if it is set. |
| `navigate` | Fixture, with `tab_id` from args, and `page.url` from `args.url` if it is set. It stores the page header for the tab. |
| `page_text` | Fixture, with `tab_id` from args, and `page.url` from the stored header. The title and text stay as in the fixture unless a `patch` changes them. |
| `tab_close` | Fixture, with `tab_id` from args. |
| `tab_list` | Built from the client's set and the stored headers. |
| Any other tool | `cdp_error`, and the frame is recorded. `browser_launch` is one of these. |

| Control | Answer |
|---|---|
| `ping`, `set_tab_mode`, `bind_prompt` | `ok: true` with `result: {}`, and the same `id` and `client`. |
| Any other control | `cdp_error`, unless the script has a queue for it. |

### Fixed values

| Value | Where |
|---|---|
| 12 | The first `tab_open` id. |
| 7 | The group id in `browser_status`. A client has one group. |
| `chrome-extension://fakeext/` | `DefaultOrigin`, the first host argument. It selects host mode in `lba`. |

### Tab sets

Each client has one tab set, keyed by the envelope's `client`.

- A successful `tab_open` adds the result's `tab_id`. A successful `tab_close` removes its tab.
- Tab ids count up and are not reused while the `Ext` lives, also across links.
- One client's tab is `unknown_tab` for another client, so clients stay apart.
- `client_gone` drops one client's set.
- The end of a link clears all sets. An old id then gets `unknown_tab`. Records stay.

## `test/fakechrome`

A library for tests of `browser_launch`. It writes a shell script that stands in for the Chrome binary. The real Chrome never runs through this package.

```go
fakechrome.Write(t, path, fakechrome.Hold)
runs := fakechrome.WaitRuns(t, filepath.Dir(path), 1, 5*time.Second)
```

- `Write` writes the script with mode 0755 and makes the parent folders. It refuses a path under `/Applications/`. In `lbatest` builds, the path is `<root>/bin/chrome`.
- The tail sets what the script does after the log. `Hold` runs `sleep 30`. `Exit(code)` exits with that code, as a singleton hand-off does.
- Each run writes one log beside the script, with a temporary file and a rename, so a read never sees a partial run. The log has the pid, `$0`, umask, `HOME`, `CFFIXED_USER_HOME`, `LBA_TEST_ROOT`, and each argument.
- `Runs` takes the folder of the script, not its path. It returns the finished logs, sorted by pid. The script writes the log, so it can come after the exec.
- `WaitRuns` polls `Runs` until the folder holds at least `n` logs, and fails the test at the limit. It returns all logs it read, so a test that needs exactly `n` checks the length.
- The cleanup stops each logged process by pid, never by name or pattern. Make the temporary folder before `Write`, so that the cleanup runs before the folder goes.
- The cleanup stops a process only if its `ps` line has the script path. A tail that `exec`s another program must keep `"$0"` in the argv of that program, or the process stays.

## `test/acceptance/m1_lifecycle.sh`

```sh
make acceptance-lifecycle                  # Go test, then a live run on a scratch Chrome
GATE_DRY_RUN=1 make acceptance-lifecycle   # Go test, then the step list, and no Chrome
```

The target builds the gate tools, then runs `TestLifecycle`, then the script. It always runs both, and it exits non-zero if either failed. So a red row in the Go test does not stop the live script. `TestLifecycle` takes about 2 minutes. The rows run in parallel, because the 15-second and 60-second waits of `lba` are real.

`TestLifecycle/script` checks the script with nothing live. It reads the syntax and the rules of the file, runs the dry run with no tool on `PATH`, runs `--parse` on real probe output, runs `--pick` on fixed rows, and reads the recipe with `make -n`. Its row `effects` runs the proofs of the window routes on a stub `uidrive` that models the tab strip. There, a press can exit 0 with no effect, as `Close` did live on the last tab of a group, and the step must not pass. The stub can also give a dark tree, a no match of 2 nodes, and a locked screen, so a dark read cannot pass as gone and a lock stops the later steps (#91). `test/gate/tap` runs the tap under `node` with a fake `chrome`, and it skips with no `node`.

The target holds the display awake until make ends. `test/gate/README.md`, "Display hold", has the hold and what is verified of it, and `TestGateAwake` in `test/gate` runs it on a fake run.

To run single steps live, use `--only`. `test/gate/README.md` has the command.

`test/gate/README.md` has the output lines of the script and what the live runs have shown.

## `test/investigate`

The M1 investigation kit of gate G2. `test/investigate/README.md` has the run guide. A real run starts scratch Chromes, so `make investigate` is the only way to it. It runs `gate-preflight`, builds the tools, and then runs `run.sh`. With `GATE_DRY_RUN=1`, the preflight is dry, and `run.sh` gets `--dry-run`.

```sh
make toolsize                                             # no Chrome, no swiftc
"$BIN/investigate" toolsize --lba <path> --probe <path>
"$BIN/investigate" enable <audit.jsonl>
```

`toolsize` reads the tool list of `lba` through `probe`, with its own temporary root. It refuses an `lba` with no tag before it runs it, because that build ignores the root and uses the real socket and audit folders. The token count is bytes/4 rounded up. `over_budget` is true at 3,000 tokens and above, because rule R5 keeps the list under 3,000. `enable` prints one line for each M1 tool.

| Exit code | Meaning |
|---|---|
| 0 | The step ran. A list over budget is a report, so it exits 0 too. |
| 1 | A failure. stderr has one line. |
| 2 | Bad usage. |

| Variable of `run.sh` | Default | Meaning |
|---|---|---|
| `INV_HOST_WAIT` | `20` | The seconds to wait for a host process, the end of a host, or a server line. |
| `INV_QUIT_WAIT` | `15` | The seconds that Chrome has to end after the menu press. |
| `INV_SQLITE` | `/usr/bin/sqlite3` | The `sqlite3` program. |

The tests run a copy of `run.sh` in which the waits default to 0, and `sqlite3` comes from `M1_BIN`, so the stub answers. `uidrive activate` waits for the front pid and the key focus itself (`test/gate/README.md`, "Key focus"). `TestInvestigateKeyFront` runs a key after `activate` on the stub, at once, at the limit of that wait, and after an AX error, and `TestActivateNoSleepRule` fails if a `sleep` comes between an `activate` and the next key or click in G1, G2, or G3.

## Run the tests

From the repository root:

```sh
go test ./test/...
go test -race ./test/...
```

`T-xx` tags in test comments refer to the plan on the pull request for issue #5, where it is posted as a comment.

The packages under `test/gate` and `test/acceptance` have the tag `lbatest`, so these runs skip them. Add `-tags lbatest` for them.

`make test` and `make vet` cover the same packages with the rest of the repository, and `make test` runs `test/gate` and `test/acceptance` with the tag. The tests need no Chrome. They build child binaries into temp dirs, and `git status --short` must show no binary after a run.
