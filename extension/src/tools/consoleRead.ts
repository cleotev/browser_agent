// console_read (spec 17.5, console_read; plan D12, D14, D19, AM8, AM32, AM37, AM41; #405). The page
// header comes from one read of the tab before any command (landedPage), so a landed ask comes before
// the replay and an allow does not send it twice. Then, in the top session and after that pass in
// each frame session of the tab, one session after the other, the call turns Runtime and then Log on
// and off through withDomain. The enables of Runtime and of Log send again the messages of the
// document before their reply, each session only its own (INV J1, J5), and a hook of the call
// (onConsoleEvent) keeps them as entries until the answer. The pipeline checks the top site
// (TOP_TOOLS of checks/site.ts), and the call runs in state user, as read_page (D12).

import type { CdpDomain, CdpSession, DomainEvent } from "../cdp.js";
import { onConsoleEvent, withCall, withinLimit } from "../cdp.js";
import { capUrl, cutTo } from "../caps.js";
import { landedPage } from "../checks/pipeline.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError, callOpen, callTimeLeft, objectOf, text, timeoutError } from "../dispatch.js";
import type { ConsoleEntry } from "../proto.js";
import type { PageHeader } from "../tab_read.js";
import { stateOf } from "../tab_state.js";

// The order of spec 17.5, console_read, item 2: Runtime, then Log.
const DOMAINS: readonly CdpDomain[] = ["Runtime", "Log"];
const DEFAULT_MAX = 20; // AM41: the extension applies the default of max.
const TEXT_MAX = 500; // D19, in code points (schema page_console).
// The time that the call keeps for its answer after the wait for the replay, as NETWORK_MARGIN_MS and
// SCRIPT_MARGIN_MS: a reply that Chrome holds ends the wait, not the call.
const REPLAY_MARGIN_MS = 1_000;

type Answer = { tab_id: number; page: PageHeader & { console: ConsoleEntry[] }; result: { dropped: number } };

// One entry with the timestamp of its event, for the order across the sessions. An exception keeps
// the key of its session and exceptionId, so an exceptionRevoked can take it back.
interface Timed {
  at: number;
  entry: ConsoleEntry;
  key?: string;
}

type Params = Record<string, unknown>;

// The replay comes before the reply of the enable (INV J1), so the work inside the domain is none.
const nothing = async (): Promise<void> => {};

// The level of a console call (AM8): error and assert give error, warning gives warning, and each
// other type (log, info, debug, table, trace, and so on) gives info.
function callLevel(type: unknown): ConsoleEntry["level"] {
  if (type === "error" || type === "assert") return "error";
  return type === "warning" ? "warning" : "info";
}

// One arg of a console call: its value (a string as it is, another value as JSON), else its
// description, else its type, so undefined reads "undefined".
function argText(arg: unknown): string {
  const { value, description, type } = objectOf(arg);
  if (typeof value === "string") return value;
  if (value !== undefined) return JSON.stringify(value);
  return text(description) || text(type);
}

// The text cut at 500 code points, and the url with the cap of each P1 url, absent when empty (spec
// 17.5, Rules for each P1 tool, item 8).
function entryOf(level: ConsoleEntry["level"], source: ConsoleEntry["source"], raw: string, url: string): ConsoleEntry {
  const capped = capUrl(url);
  return { level, source, text: cutTo(raw, TEXT_MAX), ...(capped === "" ? {} : { url: capped }) };
}

function timeOf(value: unknown): number {
  return typeof value === "number" ? value : 0;
}

// The key of an exception: its session and its exceptionId, which Chrome gives again in the
// exceptionRevoked of a rejected promise that the page handled later (from general knowledge of the
// V8 inspector, not verified live). The replay sends the revoke after its exception.
function exceptionKey(sessionId: string | undefined, id: unknown): string | undefined {
  return typeof id === "number" ? `${sessionId ?? ""}|${id}` : undefined;
}

// The entry of one event, at the hook, so no raw params stay. A console call joins its args with
// one space and takes the url of its first stack frame. An exception takes the description of the
// exception (an Error, with its stack), else the text of exceptionDetails. A Log entry keeps the
// source network, and each other source is other.
function timed({ method, params, sessionId }: DomainEvent): Timed | undefined {
  switch (method) {
    case "Runtime.consoleAPICalled": {
      const args = Array.isArray(params.args) ? params.args : [];
      const frames = objectOf(params.stackTrace).callFrames;
      const top = Array.isArray(frames) ? objectOf(frames[0]) : {};
      return { at: timeOf(params.timestamp), entry: entryOf(callLevel(params.type), "console", args.map(argText).join(" "), text(top.url)) };
    }
    case "Runtime.exceptionThrown": {
      const details = objectOf(params.exceptionDetails);
      const described = text(objectOf(details.exception).description) || text(details.text);
      const key = exceptionKey(sessionId, details.exceptionId);
      const entry = entryOf("error", "exception", described, text(details.url));
      return { at: timeOf(params.timestamp), entry, ...(key === undefined ? {} : { key }) };
    }
    case "Log.entryAdded": {
      const entry = objectOf(params.entry);
      const level = entry.level === "error" || entry.level === "warning" ? entry.level : "info";
      const source = entry.source === "network" ? "network" : "other";
      return { at: timeOf(entry.timestamp), entry: entryOf(level, source, text(entry.text), text(entry.url)) };
    }
  }
  return undefined;
}

// The level filter: error keeps error, warning keeps error and warning, and all or no level keeps
// each entry.
function shown(entry: ConsoleEntry, level: unknown): boolean {
  if (level === "error") return entry.level === "error";
  if (level === "warning") return entry.level !== "info";
  return true;
}

// The entries of all sessions in the order of their timestamps (a stable sort, so a tie keeps the
// order of arrival), newest last, cut to max from the newest. dropped counts only that cut, after
// the level filter (AM8).
function listed(kept: readonly Timed[], level: unknown, max: unknown): { entries: ConsoleEntry[]; dropped: number } {
  const filtered = kept.filter(({ entry }) => shown(entry, level)).sort((a, b) => a.at - b.at);
  const entries = filtered.slice(-(typeof max === "number" ? max : DEFAULT_MAX)).map(({ entry }) => entry);
  return { entries, dropped: filtered.length - entries.length };
}

// The pairs of one session. No enable goes after the bound or after the answer.
async function replaySession(session: CdpSession, tabId: number, sessionId: string | undefined, open: () => boolean): Promise<void> {
  for (const domain of DOMAINS) {
    if (!open()) return;
    await session.withDomain(tabId, domain, nothing, sessionId);
  }
}

// A frame session that ended during the call: stale_ref from ready, or Chrome's -32001 "Session with
// given id not found.", which mapFailure gives as stale_ref. Each other failure goes on.
function skipGone(thrown: unknown): void {
  if (!(thrown instanceof ToolError && thrown.error.code === "stale_ref")) throw thrown;
}

// The top session, then each frame session that the tab has after that pass, because an unlinked tab
// has no state before its attach (as networkRead.ts). A frame session that attaches later gets no
// pass. The check of the code and not of the frame map does not depend on whether the detach event
// of a frame comes before the refusal of its command.
async function replay(session: CdpSession, tabId: number, open: () => boolean): Promise<void> {
  await replaySession(session, tabId, undefined, open);
  for (const sessionId of [...(stateOf(tabId)?.sessions.keys() ?? [])]) {
    await replaySession(session, tabId, sessionId, open).catch(skipGone);
  }
}

// The daemon checked the args (tab_id, level of error, warning, or all, max of 1 to 100). The wait
// for the pairs ends at the time left of the call less REPLAY_MARGIN_MS, measured after the attach,
// so a held reply ends the wait and not the call. At that bound the call answers with the entries
// that it has and sends no other enable. The late reply of an enable still gets its disable through
// the raw path of withDomain, which is not on the list of the call (spec 17.5, Rules for each P1
// tool, item 9). A failure within the bound goes on as the error of the call.
export const consoleRead: ToolHandler = (call) =>
  withCall(call, async (session): Promise<Answer> => {
    const tabId = call.args.tab_id as number;
    const page = await landedPage(call, tabId);
    await session.ready(tabId);
    // With no time left for the replay, no enable goes, as for the script of eval_js.
    const wait = callTimeLeft(call) - REPLAY_MARGIN_MS;
    if (wait <= 0) throw new ToolError(timeoutError("tool", call.tool));
    const until = Date.now() + wait;
    const open = (): boolean => callOpen(call) && Date.now() < until;
    const kept: Timed[] = [];
    const remove = onConsoleEvent((event) => {
      if (event.tabId !== tabId) return;
      if (event.method === "Runtime.exceptionRevoked") {
        const key = exceptionKey(event.sessionId, event.params.exceptionId);
        const at = key === undefined ? -1 : kept.findIndex((one) => one.key === key);
        if (at !== -1) kept.splice(at, 1);
        return;
      }
      const one = timed(event);
      if (one !== undefined) kept.push(one);
    });
    try {
      const replayed = replay(session, tabId, open);
      // A late end, or a late failure, changes nothing.
      if (!(await withinLimit(replayed, wait))) replayed.catch(() => undefined);
    } finally {
      remove();
    }
    const { entries, dropped } = listed(kept, call.args.level, call.args.max);
    return { tab_id: tabId, page: { ...page, console: entries }, result: { dropped } };
  });
