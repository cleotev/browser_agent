// The clipboard read of the worker (spec 17.5, clipboard, item 2; #528). In a background
// agent window Chrome leaves navigator.clipboard.readText pending and shows its own prompt
// (INV J2, #400), so the person chose the permission clipboardRead and an offscreen
// document: the worker opens offscreen.html for one read, asks it for the text
// (offscreen.ts), and closes it. Nothing here runs at import time, so the offscreen page
// can import the message type.

// The message type of a read, from the worker to the offscreen document.
export const OFFSCREEN_READ = "lba_offscreen_read";

// The reply of the offscreen document: ok is the result of execCommand("paste").
export type OffscreenReply = { ok: boolean; text: string };

// A read message for the offscreen document (offscreen.ts, and the fake of the tests).
export function isOffscreenRead(message: unknown): boolean {
  return typeof message === "object" && message !== null && (message as { type?: unknown }).type === OFFSCREEN_READ;
}

const OFFSCREEN_URL = "offscreen.html";
const JUSTIFICATION = "Read the clipboard once after the person allows it.";

// One offscreen document may exist for each extension, so the reads take turns.
let tail: Promise<unknown> = Promise.resolve();

// A rejected create or send rejects the read, and the caller maps it. The text is whole.
// `open` is asked when the turn of the read comes: a read whose call ended while it waited
// (the limit, Stop, a dialog) rejects and reads nothing.
export function readClipboard(open: () => boolean = () => true): Promise<OffscreenReply> {
  const run = tail.then(() => (open() ? readOnce() : Promise.reject(new Error("the call ended before the clipboard read"))));
  // The tail keeps the order and no reply, so no clipboard text stays in the worker.
  tail = run.then(() => undefined, () => undefined);
  return run;
}

async function readOnce(): Promise<OffscreenReply> {
  // A document that a stopped worker left would make the create fail.
  await closeOffscreen();
  try {
    await chrome.offscreen.createDocument({
      url: OFFSCREEN_URL,
      reasons: [chrome.offscreen.Reason.CLIPBOARD],
      justification: JUSTIFICATION,
    });
    const reply: unknown = await chrome.runtime.sendMessage({ type: OFFSCREEN_READ });
    return isReply(reply) ? { ok: reply.ok, text: reply.text } : { ok: false, text: "" };
  } finally {
    await closeOffscreen();
  }
}

// Chrome rejects a close with no document, which is no failure here.
function closeOffscreen(): Promise<void> {
  return chrome.offscreen.closeDocument().catch(() => {});
}

function isReply(value: unknown): value is OffscreenReply {
  if (typeof value !== "object" || value === null) return false;
  const reply = value as Record<string, unknown>;
  return typeof reply.ok === "boolean" && typeof reply.text === "string";
}
