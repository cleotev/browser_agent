// The page of row J10 of the M2.2 investigation kit (#244). run.sh copies it beside
// lba.css in the test copy. It shows the site prompt of the product (renderSitePrompt,
// plan section 6.2, prompt P) with its four buttons, and it sends what it measures to the
// worker of the test copy. The query surface is "panel" for the side panel and "window"
// for the prompt window. The page has no button handler that does anything.

import { renderSitePrompt } from "./dist/prompt_kinds_view.js";
import { textElement } from "./dist/prompt_view.js";

const surface = new URLSearchParams(location.search).get("surface") ?? "unknown";
const view = {
  site: "127.0.0.1:48123",
  client_name: "gate-alpha",
  client_path: "/Applications/Hermes Agent.app/Contents/MacOS/hermes-agent",
};
if (surface === "window") document.body.append(textElement(document, "h1", "LBA"));
document.body.append(renderSitePrompt(document, view, null, { answer: () => {} }));

const measure = () => {
  const root = document.documentElement;
  const buttons = [...document.querySelectorAll(".buttons button")].map((button) => {
    const r = button.getBoundingClientRect();
    return {
      text: button.textContent ?? "",
      left: Math.round(r.left), right: Math.round(r.right), top: Math.round(r.top), bottom: Math.round(r.bottom),
    };
  });
  const rows = new Set(buttons.map((b) => b.top)).size;
  const whole = buttons.every((b) => b.left >= 0 && b.right <= root.clientWidth);
  return {
    surface, rows, whole, buttons,
    inner_width: window.innerWidth, inner_height: window.innerHeight,
    client_width: root.clientWidth, scroll_width: root.scrollWidth, body_scroll_width: document.body.scrollWidth,
    h_scroll: root.scrollWidth > root.clientWidth,
  };
};

const tell = () => {
  chrome.runtime.sendMessage({ inv22: "buttons", ...measure() }).catch(() => {});
};
setTimeout(tell, 500);
setTimeout(tell, 2000);
window.addEventListener("resize", () => setTimeout(tell, 300));
