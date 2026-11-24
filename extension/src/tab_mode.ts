// The mode ask_each of a tab (spec 17.4, Injection, modes, categories, items 2 to 8, and
// Teardown and failure; plan D68 to D70, A12, A13, A22, A24, A26, A31, R5, R11, R12, R17): the
// control set_tab_mode of the detector (#261), the injection alert with its surface, Clear and
// the flag `cleared` of the document, and modeOf, which the protected checks read
// (checks/protected.ts). The mode lives in tab_safety (#251), so it holds for all clients,
// through a debugger detach, a Stop, a navigation, and a tab that leaves its agent set (R17),
// and it ends at Clear, at a tab close, at a worker start, and at a port loss. Its alert shares
// the surfaces of a handover (#254): each step runs on the chain of the prompt router, which
// owns them. A site of a category gives the mode with no stored entry and no alert
// (categories.ts).

import { categoryMode } from "./categories.js";
import type { ControlCall } from "./dispatch.js";
import { ToolError, unknownTabError } from "./dispatch.js";
import { hostOf } from "./group.js";
import type { TeardownReason } from "./native.js";
import type { Category, ErrorSource } from "./proto.js";
import { closeWindowIfDone, liveWindow, newPlace, routerStep, showWindow } from "./prompt_router.js";
import type { ModeClearMessage } from "./prompts.js";
import { getTabs } from "./store.js";
import type { TabMode } from "./store.js";
import { readTab } from "./tab_read.js";
import { beginMode, safetyEntries, safetyOf, setMode, takeMode, updateModes } from "./tab_safety.js";

// A `match` of set_tab_mode has 200 code points at most, as the schema and the daemon count
// them (R5).
const MATCH_MAX = 200;

// What set the mode of a tab: the detector, or a category, with the source of the rule (A24).
// `reason` is the `ask_each_reason` of the prompt view (R12).
export interface ModeReason {
  reason: "injection" | Category;
  source: ErrorSource;
}

function badArgs(need: string): ToolError {
  return new ToolError({
    code: "bad_args",
    message: `set_tab_mode needs ${need}`,
    fix: "Send set_tab_mode with the args in the schema.",
    source: "builtin",
  });
}

// The code points, not the UTF-16 units: a cut match of 200 emoji has 400 units, and a check
// by units would refuse it, so page text could turn the mode off (R5).
function checkArgs({ mode, reason, match }: Record<string, unknown>): string {
  if (mode !== "ask_each") throw badArgs('mode "ask_each"');
  if (reason !== "injection") throw badArgs('reason "injection"');
  const length = typeof match === "string" ? [...match].length : 0;
  if (typeof match !== "string" || length < 1 || length > MATCH_MAX) throw badArgs(`a match of 1 to ${MATCH_MAX} code points`);
  return match;
}

// The mode, its alert, and its surface, unless the document has `cleared` (A12) or the tab has
// an injection mode already (the alert keeps its first text). The surface is the place of a new
// prompt record: the panel of the focused window, else the prompt window, which opens now. A
// failed open is logged, and with no live window the mode gets `window_closed`, so the mode
// holds and the panel shows the alert: no window shows it, and it has no notification. `host`
// is the host of the tab now, and `match` is page text, which only the pages show. The set of
// the client is read again on the chain, so a control that waited on the chain through a
// teardown, which empties each set, sets no mode on a tab of the old set.
async function setStep(client: string, tabId: number, match: string): Promise<void> {
  if (!(await getTabs(client)).includes(tabId)) throw new ToolError(unknownTabError(tabId));
  const { mode, cleared } = await safetyOf(tabId);
  if (cleared === true || mode?.reason === "injection") return;
  const tab = await readTab(tabId);
  const place = await newPlace();
  const next: TabMode = {
    mode: "ask_each",
    reason: "injection",
    match,
    host: hostOf(tab.url || tab.pendingUrl || ""),
    source: "builtin",
    ...place,
  };
  if (!(await beginMode(tabId, next)) || place.surface !== "window") return;
  try {
    await showWindow();
  } catch (thrown) {
    console.error(thrown);
    if ((await liveWindow()) !== null) return;
    await updateModes((stored, id) =>
      id === tabId && stored.surface === "window" && stored.window_closed !== true ? { ...stored, window_closed: true } : stored,
    );
  }
}

// The control set_tab_mode (spec 17.4, Injection, modes, categories, item 3). The tab must be in
// the set of the client, else unknown_tab, and then each argument must have its form, else
// bad_args. The result is empty, also when nothing changed. The daemon needs no memory of a
// Clear: a control for a cleared document changes nothing.
export async function handleSetTabMode(call: ControlCall): Promise<void> {
  const tabId = call.args.tab_id;
  if (!Number.isInteger(tabId) || !(await getTabs(call.client)).includes(tabId as number)) {
    throw new ToolError(unknownTabError(tabId));
  }
  const match = checkArgs(call.args);
  await routerStep(() => setStep(call.client, tabId as number, match));
}

// A tab close, after dropSafety in the onRemoved listener: the window closes when it shows
// nothing more. A tab that left its agent set keeps its alert (R17), and its close runs no hook
// of onTabDropped, so no handover step closes the window for it.
export function closeForTab(): Promise<void> {
  return routerStep(closeWindowIfDone);
}

// A worker start and a port loss: teardownSafety drops each mode (A22, A26, A31), and a
// set_tab_mode that was on the chain at the teardown can write its mode after that, so each
// injection mode left goes here, and the window closes when it shows nothing more. runTeardown
// never passes `stop`; the check keeps this hook right if that changes.
export async function teardownModes(reason: TeardownReason): Promise<void> {
  if (reason === "stop") return;
  await routerStep(async () => {
    const entries = Object.entries(await safetyEntries());
    for (const [tabId, { mode }] of entries) if (mode?.reason === "injection") await setMode(Number(tabId), null);
    await closeWindowIfDone();
  });
}

function isModeClear(message: unknown): message is ModeClearMessage {
  const { type, tab_id } = (message ?? {}) as Partial<Record<keyof ModeClearMessage, unknown>>;
  return type === "mode_clear" && Number.isInteger(tab_id);
}

// The page message of Clear (R11): the mode and the alert go, and the flag `cleared` holds
// until the top frame navigates (A12). A message with no integer tab id, or for a tab with no
// injection mode, as a tab on a category site, changes nothing. The window closes when it shows
// nothing more. It returns nothing, because a sendMessage waits on a listener that returns true.
export function handleModeMessage(message: unknown): void {
  if (!isModeClear(message)) return;
  const tabId = message.tab_id;
  routerStep(async () => {
    if ((await takeMode(tabId))?.surface === "window") await closeWindowIfDone();
  }).catch(console.error);
}

// The mode of a tab for the rule ask_each (D69): the stored injection mode, else the category
// of the top site that is not allowed, else null.
export async function modeOf(tabId: number, topUrl: string): Promise<ModeReason | null> {
  const { mode } = await safetyOf(tabId);
  if (mode?.reason === "injection") return { reason: "injection", source: mode.source };
  return categoryMode(topUrl);
}
