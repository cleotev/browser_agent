// The block "LBA program" of the side panel (plan section 8, boards H and V; #486). It shows
// the fault of the native port in the words of a person: the reason, the next step with its
// command, a button for one try now, and a link to the fault guide, or the two release versions
// of a skew (V1, V2; #485). A view is a pure function of its input: it reads no storage, sends
// no message, and has no clock. A press calls a function of the caller, and the next paint shows
// what the worker stored. Every string goes through textContent.

import { PROTOCOL_VERSION } from "./proto.js";
import type { Clients, HostError } from "./store.js";
import { block, button, buttonRow, cutText, MATCH_MAX, TEXT_MAX, termRow, textElement } from "./view_parts.js";

type FaultKind = "h1" | "h2" | "h3";
type VersionKind = "v1" | "v2";

// The states H1, H2, and H3 are the kinds. H4, a pressed try, is `trying` on the kind of the
// stored fault, so it keeps the reason, the step, and the link of that fault. The view has no
// time of the fault: a repeat of the same fault must not build the button again (areaPainter).
// V1 and V2 carry the release of this extension and the one of the daemon hello.
export type ProgramView =
  | { kind: FaultKind; chromeText: string; trying: boolean }
  | { kind: VersionKind; extension: string; program: string };
type VersionView = Extract<ProgramView, { kind: VersionKind }>;

// A test of kind with === does not narrow away a variant whose kind is itself a union, so the
// guard names the variant.
function isVersion(view: ProgramView): view is VersionView {
  return view.kind === "v1" || view.kind === "v2";
}

export const FAULT_GUIDE_URL = "https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md";

// The anchor of the part of the fault guide for each state. Each is the GitHub anchor of
// a heading of docs/user/FAULTS.md, and a test of the documents reads this map.
export const FAULT_ANCHORS = {
  h1: "chrome-cannot-find-the-lba-program",
  h2: "the-lba-program-does-not-accept-this-extension",
  h3: "the-lba-program-stopped",
  v1: "the-lba-program-is-older-than-this-extension",
  v2: "this-extension-is-older-than-the-lba-program",
} as const;

const TITLE = "LBA program";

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

// The copy of a skew (plan 8.2 with AM68): the extension is an unpacked copy, so its step is a
// new folder and the reload control, and the reload ends a Stop and the session answers.
const VERSION_COPY: Record<VersionKind, { reason: string; step: string }> = {
  v1: {
    reason: "The LBA program is older than this extension.",
    step: "Run the LBA install command again. Then start your MCP client again.",
  },
  v2: {
    reason: "This extension is older than the LBA program.",
    step: "Get the extension of the new LBA release and put it in place of the extension folder. Then press the reload control of LBA on the Extensions page.",
  },
};
const EXTENSIONS_PAGE = "chrome://extensions";
const RELOAD_NOTE = 'The reload ends a Stop and each answer "for this session".';

// The state of a fault text of Chrome (plan 8.1), by equality with the two fixed texts (spec
// 17.6, Investigation records, K4). Each other text is H3, also the fallback text of native.ts.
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

// The first live client, in the key order of clients, whose daemon hello has another protocol.
// A lower one is an older program (V1), a higher one an older extension (V2). A gone client
// shows no skew, and a hello of the protocol of this build ends it.
export function selectVersion(clients: Clients, live: string[], extension: string): ProgramView | null {
  for (const id of live) {
    const { protocol_version: protocol, lba_version: release } = clients[id];
    if (typeof protocol !== "number" || protocol === PROTOCOL_VERSION) continue;
    const program = typeof release === "string" && release !== "" ? release : "unknown";
    return { kind: protocol < PROTOCOL_VERSION ? "v1" : "v2", extension, program };
  }
  return null;
}

// The link opens the fault guide in a new tab at the part of the fault. A click of the
// person opens it, and the extension itself sends no request.
function guideLink(doc: Document, kind: keyof typeof FAULT_ANCHORS): HTMLElement {
  const link = textElement(doc, "a", "Open the fault guide");
  link.setAttribute("href", `${FAULT_GUIDE_URL}#${FAULT_ANCHORS[kind]}`);
  link.setAttribute("target", "_blank");
  link.setAttribute("rel", "noopener noreferrer");
  return link;
}

// The parts in the order of the mockup (plan 8.2). A try that runs (H4) has no note of the
// 30 seconds. V1 and V2 have no button: a try cannot end a skew.
export function renderProgram(doc: Document, view: ProgramView, on: { retry: () => void }): HTMLElement {
  if (isVersion(view)) return renderVersion(doc, view);
  const { reason, step, command } = FAULT_COPY[view.kind];
  const retry = button(doc, view.trying ? "Trying…" : "Try again", on.retry);
  retry.disabled = view.trying;
  return block(
    doc,
    textElement(doc, "h2", TITLE),
    textElement(doc, "p", reason, "error"),
    textElement(doc, "p", step),
    textElement(doc, "p", command, "path"),
    buttonRow(doc, retry, guideLink(doc, view.kind)),
    textElement(doc, "p", `Chrome says: ${cutText(view.chromeText, MATCH_MAX)}`, "help"),
    ...(view.trying ? [] : [textElement(doc, "p", "LBA tries again every 30 seconds.", "help")]),
  );
}

// The rows are a dl with no class, as in the block "This browser". A release is text of the
// other side, so each is cut at TEXT_MAX. The note of V2 comes after the link, as the notes of H.
function renderVersion(doc: Document, view: VersionView): HTMLElement {
  const { reason, step } = VERSION_COPY[view.kind];
  const rows = doc.createElement("dl");
  rows.append(
    termRow(doc, "Extension", cutText(view.extension, TEXT_MAX)),
    termRow(doc, "Program", cutText(view.program, TEXT_MAX)),
  );
  const v2 = view.kind === "v2";
  return block(
    doc,
    textElement(doc, "h2", TITLE),
    textElement(doc, "p", reason, "error"),
    rows,
    textElement(doc, "p", step),
    ...(v2 ? [textElement(doc, "p", EXTENSIONS_PAGE, "path")] : []),
    buttonRow(doc, guideLink(doc, view.kind)),
    ...(v2 ? [textElement(doc, "p", RELOAD_NOTE, "help")] : []),
  );
}
