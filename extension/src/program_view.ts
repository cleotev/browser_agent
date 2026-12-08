// The block "LBA program" of the side panel (plan section 8, boards H and V; #486). It shows
// the fault of the native port in the words of a person: the reason, the next step with its
// command, a button for one try now, and a link to the fault guide. A view is a pure function
// of its input: it reads no storage, sends no message, and has no clock. A press calls a
// function of the caller, and the next paint shows what the worker stored. Every string goes
// through textContent.

import type { HostError } from "./store.js";
import { block, button, buttonRow, cutText, MATCH_MAX, textElement } from "./view_parts.js";

// The states H1, H2, and H3 are the kinds. H4, a pressed try, is `trying` on the kind of the
// stored fault, so it keeps the reason, the step, and the link of that fault. The view has no
// time of the fault: a repeat of the same fault must not build the button again (areaPainter).
export type ProgramView =
  | { kind: "h1" | "h2" | "h3"; chromeText: string; trying: boolean }; // #485 adds v1, v2.

type FaultKind = ProgramView["kind"];

export const FAULT_GUIDE_URL = "https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md";

// The anchor of the part of the fault guide for each state. Each is the GitHub anchor of
// a heading of docs/user/FAULTS.md, and a test of the documents reads this map.
export const FAULT_ANCHORS = {
  h1: "chrome-cannot-find-the-lba-program",
  h2: "the-lba-program-does-not-accept-this-extension",
  h3: "the-lba-program-stopped",
} as const;

// The two fixed texts of chrome.runtime.lastError that name a state (row K4 of
// test/investigate/m5/records-m5.md, Chrome 158).
const NOT_FOUND_TEXT = "Specified native messaging host not found.";
const FORBIDDEN_TEXT = "Access to the specified native messaging host is forbidden.";

// The copy of each state (plan 8.2). The commands are the short ones (plan AM8).
const FAULT_COPY: Record<FaultKind, { reason: string; step: string; command: string }> = {
  h1: {
    reason: "Chrome cannot find the LBA program.",
    step: "Install LBA with the command from the quick start. If LBA is installed, run this command in Terminal:",
    command: "lba register",
  },
  h2: {
    reason: "The LBA program does not accept this extension.",
    step: "The registration is from another version of LBA. Run this command in Terminal:",
    command: "lba register",
  },
  h3: {
    reason: "The LBA program stopped.",
    step: "Run this command in Terminal. It finds the fault and gives the fix:",
    command: "lba doctor",
  },
};

// The state of a fault text of Chrome (plan 8.1). The match is equality with the two fixed
// texts of row K4 (spec 17.6, Investigation records, K4): the one gives H1, the other H2,
// and each other text gives H3, also the fallback text of native.ts.
export function hostFault(message: string): FaultKind {
  if (message === NOT_FOUND_TEXT) return "h1";
  if (message === FORBIDDEN_TEXT) return "h2";
  return "h3";
}

// The block shows only with a stored fault and no live client: a live client proves the
// port, so a fault that is still stored is an old one.
export function selectHost(error: HostError | undefined, live: string[]): ProgramView | null {
  if (error === undefined || live.length > 0) return null;
  return { kind: hostFault(error.message), chromeText: error.message, trying: error.trying === true };
}

// The link opens the fault guide in a new tab at the part of the fault. A click of the
// person opens it, and the extension itself sends no request.
function guideLink(doc: Document, kind: FaultKind): HTMLElement {
  const link = textElement(doc, "a", "Open the fault guide");
  link.setAttribute("href", `${FAULT_GUIDE_URL}#${FAULT_ANCHORS[kind]}`);
  link.setAttribute("target", "_blank");
  link.setAttribute("rel", "noopener noreferrer");
  return link;
}

// The parts in the order of the mockup: the title, the reason, the step, the command, the
// button and the link, and the notes. While a try runs the button is disabled and the note
// of the 30 seconds is absent. The text of Chrome is cut at MATCH_MAX.
export function renderProgram(doc: Document, view: ProgramView, on: { retry: () => void }): HTMLElement {
  const { reason, step, command } = FAULT_COPY[view.kind];
  const retry = button(doc, view.trying ? "Trying…" : "Try again", on.retry);
  retry.disabled = view.trying;
  return block(
    doc,
    textElement(doc, "h2", "LBA program"),
    textElement(doc, "p", reason, "error"),
    textElement(doc, "p", step),
    textElement(doc, "p", command, "path"),
    buttonRow(doc, retry, guideLink(doc, view.kind)),
    textElement(doc, "p", `Chrome says: ${cutText(view.chromeText, MATCH_MAX)}`, "help"),
    ...(view.trying ? [] : [textElement(doc, "p", "LBA tries again every 30 seconds.", "help")]),
  );
}
