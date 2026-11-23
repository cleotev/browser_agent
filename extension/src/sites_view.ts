// The blocks "Sites" and "Categories" of the side panel (plan section 6, board U). A
// view is a pure function of its list: it reads no storage, sends no message, and has
// no clock. A press calls a function of the caller, and the next paint shows what the
// store did with it. Every string goes through textContent.

import type { Category } from "./proto.js";
import { CATEGORY_NAMES } from "./prompt_kinds_view.js";
import { button, textElement } from "./prompt_view.js";

export interface SavedSite {
  site: string;
  kind: "always" | "session";
}

export type CategoryStateName = "ask" | "allowed" | "blocked_user" | "blocked_organization";

export interface CategoryLine {
  id: Category;
  state: CategoryStateName;
}

const SITE_KINDS: Record<SavedSite["kind"], string> = { always: "always", session: "this session" };
const CATEGORY_STATES: Record<CategoryStateName, string> = {
  ask: "asks before each action",
  allowed: "allowed",
  blocked_user: "blocked by you",
  blocked_organization: "blocked by your organization",
};
// The order of the lines of "Categories".
const CATEGORY_ORDER: Category[] = ["financial", "adult", "piracy"];

// A line with its text, and with one button when the line has an action. The label
// names the entry, so two "Remove" buttons differ for assistive technology.
function line(
  doc: Document,
  text: string,
  action?: { text: string; label: string; press: () => void },
): HTMLElement {
  const element = doc.createElement("div");
  element.className = "line";
  element.append(textElement(doc, "span", text));
  if (action !== undefined) {
    const control = button(doc, action.text, action.press);
    control.setAttribute("aria-label", action.label);
    element.append(control);
  }
  return element;
}

function block(doc: Document, title: string, children: HTMLElement[]): HTMLElement {
  const element = doc.createElement("section");
  element.className = "block";
  element.append(textElement(doc, "h2", title), ...children);
  return element;
}

// U1, and U2 with no saved site.
export function renderSites(
  doc: Document,
  sites: SavedSite[],
  on: { remove: (site: string) => void },
): HTMLElement {
  if (sites.length === 0) return block(doc, "Sites", [textElement(doc, "p", "No saved site.", "help")]);
  return block(
    doc,
    "Sites",
    sites.map(({ site, kind }) =>
      line(doc, `${site} · ${SITE_KINDS[kind]}`, {
        text: "Remove",
        label: `Remove ${site}`,
        press: () => on.remove(site),
      }),
    ),
  );
}

// Always three lines, in the fixed order. A category that the list does not have is in
// the state `ask`. A blocked category has no button.
export function renderCategories(
  doc: Document,
  categories: CategoryLine[],
  on: { allow: (id: Category) => void; askAgain: (id: Category) => void },
): HTMLElement {
  const lines = CATEGORY_ORDER.map((id) => {
    const state = categories.find((category) => category.id === id)?.state ?? "ask";
    const name = CATEGORY_NAMES[id];
    const text = `${name} · ${CATEGORY_STATES[state]}`;
    if (state === "ask") {
      return line(doc, text, { text: "Allow", label: `Allow ${name}`, press: () => on.allow(id) });
    }
    if (state === "allowed") {
      return line(doc, text, { text: "Ask again", label: `Ask again for ${name}`, press: () => on.askAgain(id) });
    }
    return line(doc, text);
  });
  return block(doc, "Categories", lines);
}
