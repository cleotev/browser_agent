// network_read (spec 17.5, network_read; plan D20, AM11, AM41, AM46, AM47, AM63; #414, #526). The
// first call on a tab starts the list (network.ts): it writes the list and its network_tabs entry,
// attaches the tab as each tool does, sends Network.enable with the three buffer parameters in the
// top session and then in each frame session, and returns listening: true and no request. Each
// later call reads the list with no CDP command and writes nothing: with no id the requests of the
// current top site, newest last, cut to max (default 20 here, AM41), and with an id the headers of
// that request, a copy of the masked lists. A call that starts the list ignores id and max. The
// pipeline checks the top site (TOP_TOOLS of checks/site.ts).
//
// A list of another client than the client of the call is absent for it: it ends with no command,
// and the call goes on as with none (AM47).

import type { CdpSession } from "../cdp.js";
import { withCall, withinLimit } from "../cdp.js";
import { detachedError } from "../cdp_errors.js";
import { landedPage, landedTop } from "../checks/pipeline.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, callOpen, callTimeLeft, timeoutError } from "../dispatch.js";
import type { NetworkList } from "../network.js";
import {
  DEFAULT_MAX,
  NETWORK_MARGIN_MS,
  NETWORK_PARAMS,
  NETWORK_WAIT_MS,
  beginList,
  enableInFrame,
  endList,
  listOf,
  listed,
  pageEntry,
  restoreList,
} from "../network.js";
import type { ProtocolError, RequestEntry, RequestHeaders } from "../proto.js";
import type { PageHeader } from "../tab_read.js";
import { enabledIn, frameSession, stateOf } from "../tab_state.js";

// The texts of an unknown id (spec 17.5, network_read, item 4): an id that is not in the list, that
// left the ring, whose requestWillBeSent did not come yet, or of another top site.
function noRequestError(): ProtocolError {
  return {
    code: "bad_args",
    message: "No request has this id.",
    fix: "Call network_read with no id to list the requests.",
    source: "builtin",
  };
}

type Answer = {
  tab_id: number;
  page: PageHeader & ({ requests: RequestEntry[] } | { headers: RequestHeaders });
  result: { listening: true };
};

// The list of the client of the call on the tab, or undefined. A list of another client ends here,
// with no await, so the caller reads a list of this client or none (AM47).
function ownList(call: ToolCall, tabId: number): NetworkList | undefined {
  const list = listOf(tabId);
  if (list === undefined || list.client === call.client) return list;
  endList(tabId, list);
  return undefined;
}

// Network.enable in the top session, and then in each frame session that the tab has after it,
// because an unlinked tab has no state before its attach. A frame session that went during the
// call is skipped, and one that attaches meanwhile got the enable through the hook of network.ts,
// so send sends no second one (18.1, rule 3).
async function turnOn(call: ToolCall, session: CdpSession, tabId: number, list: NetworkList): Promise<void> {
  await session.send(tabId, "Network.enable", NETWORK_PARAMS);
  // AM63: a retry unlink of send ran resetTab during the enable. The list went with the old link,
  // and the new link has Network on in its top session. It comes back before the frames are read,
  // so the hook of a frame session that attaches from now on finds it.
  if (callOpen(call) && listOf(tabId) === undefined && enabledIn(tabId)?.has("Network.enable")) restoreList(tabId, list);
  const frames = [...(stateOf(tabId)?.sessions.keys() ?? [])];
  // A reply that came after the call had its answer (a held reply): the send of the call now
  // refuses, so each frame session gets the enable through the raw path while the tab has a list.
  if (!callOpen(call)) {
    for (const sessionId of frames) enableInFrame({ tabId, sessionId });
    return;
  }
  await Promise.all(
    frames.map((sessionId) =>
      session.send(tabId, "Network.enable", NETWORK_PARAMS, sessionId).catch((thrown: unknown) => {
        if (frameSession(tabId, sessionId) !== undefined) throw thrown;
      }),
    ),
  );
}

// The first call (AM47, AM63). The list and its key go before any CDP command, and a throw ends
// the list that this call began, as does a call that already has its answer (a Stop, the limit),
// so nothing stays after the end of a call that did not answer listening: true. The wait for the
// replies of the enables ends after NETWORK_WAIT_MS, or the time left of the call less
// NETWORK_MARGIN_MS: a reply that Chrome holds during a load ends the wait and not the call, the
// list stays, and a late failure of an enable ends it. An end of the list during the call (a
// Cancel, a detach by Chrome, a frame session that was not attached) gives debugger_detached.
// `top` is the site that the landed rules of the call checked (item 5).
async function start(call: ToolCall, session: CdpSession, tabId: number, top: string | null): Promise<Answer> {
  const list = await beginList(call.client, tabId, top);
  try {
    await session.ready(tabId);
    const enabled = turnOn(call, session, tabId, list);
    const bound = Math.min(NETWORK_WAIT_MS, callTimeLeft(call) - NETWORK_MARGIN_MS);
    if (!(await withinLimit(enabled, bound))) enabled.catch(() => endList(tabId, list));
    const page = await landedPage(call, tabId);
    if (!callOpen(call)) throw new ToolError(timeoutError("tool", call.tool));
    if (listOf(tabId) !== list) throw new ToolError(detachedError(tabId));
    return { tab_id: tabId, page: { ...page, requests: [] }, result: { listening: true } };
  } catch (thrown) {
    endList(tabId, list);
    throw thrown;
  }
}

// A later call: no command and no write. An id lists as in the list form (listed), and the header
// lists are copies, so no later event changes an answer.
function read(call: ToolCall, tabId: number, list: NetworkList, page: PageHeader, top: string | null): Answer {
  const { id, max } = call.args;
  if (typeof id === "string") {
    const entry = listed(list, top).find((one) => one.id === id);
    if (entry === undefined) throw new ToolError(noRequestError());
    const headers = { request: [...entry.request], response: [...entry.response] };
    return { tab_id: tabId, page: { ...page, headers }, result: { listening: true } };
  }
  const requests = listed(list, top)
    .slice(-(typeof max === "number" ? max : DEFAULT_MAX))
    .map(pageEntry);
  return { tab_id: tabId, page: { ...page, requests }, result: { listening: true } };
}

// The daemon checked the args (tab_id, id of 1 to 200 characters, max of 1 to 100). The page and
// the top site come from the one read of the tab that the landed rules checked (landedTop), so no
// entry of a site that no rule of the call saw goes out. The call is a first call or a later one
// by the list after that read: beginList writes the memory before its first await, so a parallel
// first call of the same client reads the list of the other and starts none.
export const networkRead: ToolHandler = (call) =>
  withCall(call, async (session): Promise<Answer> => {
    const tabId = call.args.tab_id as number;
    const { page, top } = await landedTop(call, tabId);
    const list = ownList(call, tabId);
    return list === undefined ? start(call, session, tabId, top) : read(call, tabId, list, page, top);
  });
