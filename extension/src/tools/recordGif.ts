// record_gif (spec 17.5, record_gif; plan D26 to D28, AM15, AM41, AM47): `start` begins a
// recording of the tab and takes its first frame, and `stop` takes the last frame and returns the
// frames as base64 JPEG in the order of the steps, with the count of skipped frames. The daemon
// writes the GIF and gives the client only the path and the counts (D27). The pipeline checks the
// top site only for `start`: a `stop` is not gated, as tab_list (checksTop of checks/site.ts).
// recording.ts holds the recordings and takes the frame of each other call on the tab.
//
// A recording of another client than the client of the call is absent for it: it ends, and the
// call goes on as with none (AM47). A second `start` of the client takes no frame and keeps the
// frames (plan 7.2, AM15). A `stop` with no recording of the client gives not_recording.

import { withCall } from "../cdp.js";
import { landedPage } from "../checks/pipeline.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, callOpen, timeoutError } from "../dispatch.js";
import type { ProtocolError, RecordGifStop } from "../proto.js";
import { beginRecording, endRecording, recordingOf, takeFrame } from "../recording.js";
import type { PageHeader } from "../tab_read.js";

// The texts of spec 17.5, Error codes.
function notRecordingError(): ProtocolError {
  return {
    code: "not_recording",
    message: "No recording is on for this tab.",
    fix: "Call record_gif with op start.",
    source: "builtin",
  };
}

type Started = { tab_id: number; page: PageHeader; result: { recording: true } };
type Stopped = { tab_id: number; page: PageHeader; result: RecordGifStop };

// The key goes before the first command (beginRecording, AM47). A throw after it, as from the rule
// for the site where the call landed (landedPage), ends the recording that this call began. So
// does a start whose call already has its answer, as the limit or a dialog during its capture:
// the client did not get recording: true, and nothing is written after the end of a call (AM47).
async function start(call: ToolCall, tabId: number): Promise<Started> {
  const rec = await beginRecording(call, tabId);
  if (rec === null) return { tab_id: tabId, page: await landedPage(call, tabId), result: { recording: true } };
  try {
    await takeFrame(call, tabId);
    const page = await landedPage(call, tabId);
    if (!callOpen(call)) throw new ToolError(timeoutError("tool", call.tool));
    return { tab_id: tabId, page, result: { recording: true } };
  } catch (thrown) {
    endRecording(tabId, rec);
    throw thrown;
  }
}

// A stop whose call already has its answer keeps the recording, because nothing is written after
// the end of a call: the next stop gets the frames.
async function stop(call: ToolCall, tabId: number): Promise<Stopped> {
  const rec = recordingOf(tabId);
  if (rec === undefined) throw new ToolError(notRecordingError());
  await takeFrame(call, tabId);
  const page = await landedPage(call, tabId);
  if (!callOpen(call)) throw new ToolError(timeoutError("tool", call.tool));
  if (!endRecording(tabId, rec)) throw new ToolError(notRecordingError());
  return { tab_id: tabId, page, result: { frames: rec.frames, skipped: rec.skipped } };
}

// The daemon sends only `start` or `stop`. The recording of another client ends with no await
// before the first read of start and of stop, so each reads a recording of this client or none.
export const recordGif: ToolHandler = (call) =>
  withCall(call, async (): Promise<Started | Stopped> => {
    const tabId = call.args.tab_id as number;
    const held = recordingOf(tabId);
    if (held !== undefined && held.client !== call.client) endRecording(tabId, held);
    return call.args.op === "start" ? start(call, tabId) : stop(call, tabId);
  });
