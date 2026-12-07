// The offscreen document of a clipboard read (spec 17.5, clipboard, item 2; #528). The
// worker opens it for one read (clipboard_read.ts). It pastes the clipboard into a textarea
// of its own, which the permission clipboardRead allows, replies with the text, and keeps
// nothing. It answers no other message.

import { type OffscreenReply, isOffscreenRead } from "./clipboard_read.js";

function paste(): OffscreenReply {
  const area = document.createElement("textarea");
  document.body.append(area);
  try {
    area.focus();
    const ok = document.execCommand("paste");
    return { ok, text: area.value };
  } finally {
    area.remove();
  }
}

// The reply goes at once, so the listener returns nothing: a listener that returns true
// keeps the channel open.
chrome.runtime.onMessage.addListener((message: unknown, _sender, sendResponse) => {
  if (!isOffscreenRead(message)) return;
  sendResponse(paste());
});
