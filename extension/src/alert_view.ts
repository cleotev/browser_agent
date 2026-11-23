// The alerts of M2.2 (plan section 6, board S): a CAPTCHA (S1), a handover that the
// agent asked for (S2), and an injection match (S3), for the side panel and for the
// prompt window (S4). A view is a pure function of its record: it reads no storage,
// sends no message, and has no clock. Every string goes through textContent.

import { MATCH_MAX, TEXT_MAX, buttonRow, cutText } from "./prompt_kinds_view.js";
import { button, textElement } from "./prompt_view.js";

export type Alert =
  | { kind: "captcha"; host: string; client_name: string }
  | { kind: "request"; host: string; client_name: string; reason: string }
  | { kind: "injection"; host: string; match: string };

export type AlertSurface = "panel" | "window";

interface AlertHandlers {
  done: () => void;
  clear: () => void;
}

function lines(doc: Document, alert: Alert): HTMLElement[] {
  switch (alert.kind) {
    case "captcha":
      return [
        textElement(doc, "p", `A CAPTCHA appeared on ${alert.host}. Solve it in the tab, then click Done.`),
        textElement(doc, "p", `Tab of ${alert.client_name}`, "help"),
      ];
    case "request":
      return [
        textElement(doc, "p", `${alert.client_name} asks you to do a step on ${alert.host}.`),
        textElement(doc, "p", `Reason: ${cutText(alert.reason, TEXT_MAX)}`),
        textElement(doc, "p", "Do the step in the tab, then click Done."),
      ];
    case "injection":
      return [
        textElement(doc, "p", `A page on ${alert.host} may hold instructions for the agent.`),
        textElement(doc, "p", cutText(alert.match, MATCH_MAX), "path"),
        textElement(doc, "p", "The agent now asks before each action on this tab. Click Clear to end that."),
      ];
  }
}

// The alert, and for the window also the help line after it (S4). The caller puts the
// h1 before them. "Clear" ends the mode of an injection alert, and "Done" ends each
// other alert.
export function renderAlert(
  doc: Document,
  alert: Alert,
  surface: AlertSurface,
  on: AlertHandlers,
): HTMLElement[] {
  const clears = alert.kind === "injection";
  const label = clears ? "Clear" : "Done";
  const notice = doc.createElement("section");
  notice.className = "notice";
  notice.append(
    ...lines(doc, alert),
    buttonRow(doc, button(doc, label, () => (clears ? on.clear() : on.done()))),
  );
  if (surface === "panel") return [notice];
  const help = `You can close this window. The alert stays in the side panel until you click ${label}.`;
  return [notice, textElement(doc, "p", help, "help")];
}
