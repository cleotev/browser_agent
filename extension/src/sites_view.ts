// The blocks "Sites" and "Categories" of the side panel (plan section 6, board U). A
// view is a pure function of its list: it reads no storage, sends no message, and has
// no clock. A press calls a function of the caller, and the next paint shows what the
// store did with it. Every string goes through textContent.

import type { Category } from "./proto.js";
import { block, button, CATEGORY_NAMES, textElement } from "./view_parts.js";
import type { CategoryStateValue } from "./store.js";

export interface SavedSite {
  site: string;
  kind: "always" | "session";
}

export interface CategoryLine {
  id: Category;
  state: CategoryStateValue;
}

interface LineAction {
  text: string;
  label: string;
  press: () => void;
}

const SITE_KINDS: Record<SavedSite["kind"], string> = { always: "always", session: "this session" };
const CATEGORY_STATES: Record<CategoryStateValue, string> = {
  ask: "asks before each action",
  allowed: "allowed",
  blocked_user: "blocked by you",
  blocked_organization: "blocked by your organization",
};
// The lines of "Categories" follow the order of CATEGORY_NAMES, which has each category.
const CATEGORY_ORDER = Object.keys(CATEGORY_NAMES) as Category[];

// A line with its text, and with one button when the line has an action. The label
// names the entry, so two "Remove" buttons differ for assistive technology.
function line(doc: Document, text: string, action?: LineAction): HTMLElement {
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

function titledBlock(doc: Document, title: string, children: HTMLElement[]): HTMLElement {
  return block(doc, textElement(doc, "h2", title), ...children);
}

// The lines of "Sites" from the two lists (#252): `always` first, then `session`, each by
// name. A site in both lists shows once, as `always`. A pure function, so the panel and the
// worker share one order.
export function siteLines(always: readonly string[], session: readonly string[]): SavedSite[] {
  const byName = (sites: readonly string[]): string[] => [...sites].sort();
  return [
    ...byName(always).map((site): SavedSite => ({ site, kind: "always" })),
    ...byName(session.filter((site) => !always.includes(site))).map((site): SavedSite => ({ site, kind: "session" })),
  ];
}

// U1, and U2 with no saved site.
export function renderSites(
  doc: Document,
  sites: SavedSite[],
  on: { remove: (site: string) => void },
): HTMLElement {
  if (sites.length === 0) return titledBlock(doc, "Sites", [textElement(doc, "p", "No saved site.", "help")]);
  return titledBlock(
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
    const action: LineAction | undefined =
      state === "ask"
        ? { text: "Allow", label: `Allow ${name}`, press: () => on.allow(id) }
        : state === "allowed"
          ? { text: "Ask again", label: `Ask again for ${name}`, press: () => on.askAgain(id) }
          : undefined;
    return line(doc, `${name} · ${CATEGORY_STATES[state]}`, action);
  });
  return titledBlock(doc, "Categories", lines);
}
