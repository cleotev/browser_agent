// The recordings of record_gif (spec 17.5, record_gif; plan D26 to D28, AM15, AM47, AM48, AM63):
// the frames of each recording tab, in worker memory only. A recording takes steps, not a clock.
// record_gif start takes one frame, each other call on the tab takes one at its end, after its
// quiet wait and before its answer (frameAtEnd, which dispatch.ts runs through registerCallEnd),
// and stop takes the last one. So each CDP command stays inside a call. A frame is the capture of
// screenshot (measureView and captureView), as a JPEG of quality 60 at most 800 pixels wide. A
// frame that cannot be taken counts in `skipped`, and a capture never changes the answer of its
// call. The session key recording_tabs holds the client, the frame count, and the skipped count of
// each recording tab for the panel, and the frames stay here (AM10, AM43). Each end discards the
// recording with no file: Stop and the kill switch, a tab that leaves its set (a close, a
// tab_close, a leave), client_gone of its client, and each teardown. A replaced tab moves it to
// the new id.

import type { CdpSession } from "./cdp.js";
import { callSession, isLinked, withinLimit } from "./cdp.js";
import { siteAllows } from "./checks/site.js";
import { dialogOf, isMarked, raceDialog } from "./dialog.js";
import type { ToolCall } from "./dispatch.js";
import { callOpen, callTimeLeft } from "./dispatch.js";
import type { TabDrop } from "./group_lost.js";
import type { TabReplace } from "./replace.js";
import { checkShot } from "./secrets.js";
import type { RecordingTabs } from "./store.js";
import { STORAGE_KEYS, changeSession } from "./store.js";
import type { ShotFormat } from "./tools/screenshot.js";
import { captureView, measureView } from "./tools/screenshot.js";

export const MAX_FRAMES = 200; // D26.
export const MAX_FRAME_BYTES = 40_000_000; // 40 MB of base64 (AM48).
const FRAME_WIDTH = 800;
const FRAME_SHOT: ShotFormat = { format: "jpeg", quality: 60 };

// The longest wait for the reply of a capture (spec 17.5, record_gif, item 3; #415). Chrome holds
// the commands of a tab while its navigation waits for its server (spec 17.4, Downloads, item
// 11), so after a click that starts a slow load a capture can have no reply until the load ends.
// INV J8 measured a capture at 336 ms at most, the first one in a new window just after its
// attach, and 36 to 58 ms for the others (test/investigate/m4/records-m4.md).
export const FRAME_WAIT_MS = 3_000;
// The time of the call that a capture leaves, so the answer of the handler goes out before the
// call limit (CALL_LIMIT_MS of dispatch.ts).
export const FRAME_MARGIN_MS = 1_000;

// `bytes` is the base64 length of the frames, which the budget reads.
export interface Recording {
  client: string;
  frames: string[];
  skipped: number;
  bytes: number;
}

const recordings = new Map<number, Recording>();

export function recordingOf(tabId: number): Recording | undefined {
  return recordings.get(tabId);
}

// The cap of 200 frames, and the budget of 40 MB past which the recording acts as at the cap (D26,
// AM48): the first frames stay, and the last place holds the newest frame.
export function keepFrame(rec: Recording, data: string): void {
  while (rec.frames.length > 0 && (rec.frames.length >= MAX_FRAMES || rec.bytes + data.length > MAX_FRAME_BYTES)) {
    rec.bytes -= rec.frames.pop()!.length;
  }
  rec.frames.push(data);
  rec.bytes += data.length;
}

// The key as the memory holds it, or undefined with no recording, so that the key goes.
function storedTabs(): RecordingTabs | undefined {
  if (recordings.size === 0) return undefined;
  const tabs: RecordingTabs = {};
  for (const [tabId, { client, frames, skipped }] of recordings) tabs[tabId] = { client, frames: frames.length, skipped };
  return tabs;
}

// The memory is the one truth, so each write is a copy of it, on the store chain. It never
// rejects, so a failed write changes no answer.
function writeTabs(): Promise<void> {
  return changeSession(STORAGE_KEYS.recordingTabs, () => storedTabs()).then(() => undefined, console.error);
}

// A new recording of the client of the call, with its key written before the first command of
// the call (AM47). null when the tab has a recording of this client. A recording of another
// client is replaced.
export async function beginRecording(call: ToolCall, tabId: number): Promise<Recording | null> {
  if (recordings.get(tabId)?.client === call.client) return null;
  const rec: Recording = { client: call.client, frames: [], skipped: 0, bytes: 0 };
  recordings.set(tabId, rec);
  await writeTabs();
  return rec;
}

// The recording of the tab leaves the memory and the key, or only `only` when it is given. It
// gives the recording that ended.
export function endRecording(tabId: number, only?: Recording): Recording | undefined {
  const rec = recordings.get(tabId);
  if (rec === undefined || (only !== undefined && rec !== only)) return undefined;
  recordings.delete(tabId);
  void writeTabs();
  return rec;
}

// A send that refuses a tab with no link, with no command: the send of the session would attach it.
function linkedOnly(session: CdpSession): Pick<CdpSession, "send"> {
  return {
    send: <R>(tabId: number, method: string, params?: object): Promise<R> =>
      isLinked(tabId) ? session.send<R>(tabId, method, params) : Promise.reject(new Error(`tab ${tabId} has no link`)),
  };
}

async function capture(call: ToolCall, tabId: number): Promise<string> {
  const linked = linkedOnly(callSession(call));
  const view = await measureView(linked, tabId);
  return (await captureView(linked, tabId, view, FRAME_WIDTH, FRAME_SHOT)).data;
}

// The JPEG of a frame as base64, or null for a frame that is skipped (spec 17.5, record_gif, item
// 3): a tab_close; a mask of the tab, where checkShot throws secret_visible; a top site with no
// allowing answer; a tab with no link; an open dialog or a mark, because Page gives no answer
// then; a call with FRAME_MARGIN_MS or less left, with no command; a capture with no reply within
// FRAME_WAIT_MS or within the time of its call less FRAME_MARGIN_MS, whose late reply is dropped.
// The checks of the link and of the dialog come last, with no await before the first command, and
// a dialog that opens during the capture ends the wait for it.
async function frameOf(call: ToolCall, tabId: number): Promise<string | null> {
  if (call.tool === "tab_close") return null;
  await checkShot(tabId);
  if (!(await siteAllows(call, tabId))) return null;
  const bound = Math.min(FRAME_WAIT_MS, callTimeLeft(call) - FRAME_MARGIN_MS);
  if (bound <= 0 || !isLinked(tabId) || dialogOf(tabId) !== null || isMarked(tabId)) return null;
  let frame: string | null = null;
  const shot = raceDialog(tabId, capture(call, tabId)).then((raced) => {
    if ("value" in raced) frame = raced.value;
  });
  return (await withinLimit(shot, bound)) ? frame : null;
}

// One frame of the call, or one more skipped, in the recording of its client on the tab. Nothing
// is written after the end of the call or of the recording, also when the capture ends later
// (AM47).
export async function takeFrame(call: ToolCall, tabId: number): Promise<void> {
  const rec = recordings.get(tabId);
  if (rec === undefined || rec.client !== call.client || !callOpen(call)) return;
  let data: string | null;
  try {
    data = await frameOf(call, tabId);
  } catch {
    data = null; // A capture that throws is a skipped frame (AM48).
  }
  if (!callOpen(call) || recordings.get(tabId) !== rec) return;
  if (data === null) rec.skipped += 1;
  else keepFrame(rec, data);
  await writeTabs();
}

// The end hook of each call (registerCallEnd): a frame of a call on a tab that the client of the
// call records. record_gif takes its own frames, and the act of a type_secret takes the frame of
// its inner secret_site (D26). Any other call gives undefined, so it waits for nothing.
export function frameAtEnd(call: ToolCall): Promise<void> | undefined {
  const tabId = call.args.tab_id;
  if (typeof tabId !== "number" || call.tool === "record_gif" || call.tool === "secret_site") return undefined;
  if (recordings.get(tabId)?.client !== call.client) return undefined;
  return takeFrame(call, tabId);
}

// The recordings that `ends` takes leave the memory and the key. With none, nothing is written.
function endWhere(ends: (tabId: number, rec: Recording) => boolean): Promise<void> {
  let ended = false;
  for (const [tabId, rec] of recordings) {
    if (!ends(tabId, rec)) continue;
    recordings.delete(tabId);
    ended = true;
  }
  return ended ? writeTabs() : Promise.resolve();
}

// Stop and the kill switch (stopStep). It runs after the abort, so a capture that ends later
// writes nothing.
export function stopRecordings(): Promise<void> {
  return endWhere(() => true);
}

// Each teardown, port_lost and worker_start (AM63): a teardown clears the sets with no dropTab, so
// this hook ends each recording. A new worker has none, and the write drops the key that a
// stopped worker left.
export function teardownRecordings(): Promise<void> {
  recordings.clear();
  return writeTabs();
}

// client_gone of the client id. dropClient took the tab set first, so this reads no set (AM63).
export function recordingsGone(client: string): Promise<void> {
  return endWhere((_, rec) => rec.client === client);
}

// A tab that left its set (onTabDropped): a close, a tab_close, or a leave.
export function dropRecording({ tabId }: TabDrop): Promise<void> {
  return endWhere((id) => id === tabId);
}

// A replaced tab (D78, AM47): the recording and its key move to the new id.
export function moveRecording({ added, removed }: TabReplace): Promise<void> {
  const rec = recordings.get(removed);
  if (rec === undefined) return Promise.resolve();
  recordings.delete(removed);
  recordings.set(added, rec);
  return writeTabs();
}
