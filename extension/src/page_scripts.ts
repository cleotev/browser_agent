// The switch "Page scripts" of the side panel (spec 17.5, eval_js, item 1; plan D17, AM7, AM9, AM47;
// #406). The session key page_scripts is the truth (store.ts): it ends when Chrome quits and at an
// extension reload, and client_gone, a worker start, and a port loss keep it, so no teardown hook
// reads it. Its readers: the pipeline step stop (checks/pipeline.ts), eval_js again right before its
// Runtime.evaluate (tools/evalJs.ts), and the panel (panel_view.ts). Its writers: a press of Turn on
// or Turn off in the panel, through the message of handlePageScriptsMessage below, and Stop and the
// kill switch, which write false (stopStep, stop.ts).

import type { ProtocolError } from "./proto.js";
import { setPageScripts } from "./store.js";

// The texts of spec 17.5, Error codes, as schema/fixtures/valid/response_error_script_off.json has them.
export function scriptOffError(): ProtocolError {
  return {
    code: "script_off",
    message: "Page scripts are off.",
    fix: "The person can turn on Page scripts in the LBA side panel.",
    source: "user",
  };
}

// The page message of the buttons Turn on and Turn off. It is not on the wire, so the schema has no
// form for it.
export interface PageScriptsMessage {
  type: "page_scripts";
  on: boolean;
}

function isPageScriptsMessage(message: unknown): message is PageScriptsMessage {
  const { type, on } = (message ?? {}) as Partial<Record<keyof PageScriptsMessage, unknown>>;
  return type === "page_scripts" && typeof on === "boolean";
}

// The onMessage handler of the block "Page scripts". A message of another form changes nothing. The
// worker writes, because a page writes no storage. It returns nothing, because a sendMessage waits on
// a listener that returns true.
export function handlePageScriptsMessage(message: unknown): void {
  if (!isPageScriptsMessage(message)) return;
  setPageScripts(message.on).catch(console.error);
}
