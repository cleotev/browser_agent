// page_text: the text of a tab in reading order (spec 17.1, Tool details, item 7).
// `readText` is the seam for G2: if DOMSnapshot wins, it and the AX code above it go,
// and the paging below stays.

import { type CdpSession, withCall } from "../cdp.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError } from "../dispatch.js";
import { loadedPage } from "../tab_read.js";

const DEFAULT_MAX_CHARS = 20_000;
const TEXT_ROLE = "StaticText";
// A native text field keeps its content in StaticText children (checked 2026-11-04).
// `spinbutton` is here because `<input type=number>` is a text control (from source,
// not tested live). `isEditable` does not replace this list, because G2 measured no
// `editable` on `<select>` (2026-11-05). A Date is not skipped and has no `editable`,
// and it gives only its two `/` separators as text (checked 2026-11-06).
const FIELD_ROLES = new Set<unknown>(["textbox", "searchbox", "combobox", "spinbutton"]);
// Chrome sends `editable` as `richtext` on a contenteditable, and as `plaintext` on a text
// control and on `contenteditable="plaintext-only"` (checked 2026-11-06). A read-only node
// has no entry. This lists the values that mean "not editable" and not the tokens, so a
// new token drops text and cannot leak.
const NOT_EDITABLE = new Set<unknown>([false, "false"]);
// No leading zero and no "0", because no call emits them.
const CURSOR = /^[1-9][0-9]*$/;

// `value` is left out on purpose, so reading it does not compile.
interface AXNode {
  nodeId: string;
  ignored?: boolean;
  role?: { value?: unknown };
  name?: { value?: unknown };
  parentId?: string;
  childIds?: string[];
  properties?: unknown;
}

// A node with no `properties` is not editable, because the protocol makes the list
// optional. A list of another type drops the node, because nothing shows what it holds.
// A malformed entry is ignored, so a real entry after it still counts.
function isEditable(node: AXNode): boolean {
  const { properties } = node;
  if (properties === undefined) return false;
  if (!Array.isArray(properties)) return true;
  return properties.some((property) => property?.name === "editable" && !NOT_EDITABLE.has(property.value?.value));
}

// True if the skip of this node can lose text of the page, so the result has
// `skipped_editable` (spec 17.1, Tool details, item 7). Only for a node that the walk
// skipped, so another role needs no check. A form field is out: most pages have one, and
// it holds what a person typed, so a plain form must not look like a page with hidden
// content. A native text control has a field role and `plaintext`, and `<select>` has no
// entry. `richtext` on a field role is `<div contenteditable role="textbox">`. This names
// the token, so a new token on a field role cannot mark every form.
function isEditorSkip(node: AXNode): boolean {
  if (!FIELD_ROLES.has(node.role?.value)) return true;
  const { properties } = node;
  return Array.isArray(properties) && properties.some((property) => property?.name === "editable" && property.value?.value === "richtext");
}

// `nodes` is not in reading order, so only the child ids give it. The stack
// is explicit, because a DOM built by script can overflow the call stack. Only a
// StaticText gives text, so a heading or link name does not repeat. An ignored node
// can hold real content, so its children are walked. A child can be missing from
// `nodes`, because Chrome skips detached children (from source, not tested live).
// `onSkip` gets each skipped node, so the rule of the signal stays out of the walk and out
// of its copy in test/investigate/README.md.
function textNames(nodes: readonly AXNode[], onSkip: (node: AXNode) => void): string[] {
  const byId = new Map(nodes.map((node) => [node.nodeId, node]));
  const root = nodes.find((node) => node.parentId === undefined);
  const stack = root === undefined ? [] : [root];
  const names: string[] = [];
  for (let node = stack.pop(); node !== undefined; node = stack.pop()) {
    // Chrome sends an ignored field with role `none` and no `properties`, so this check
    // cannot see it (from source, not tested live). Its inner text stays out only if that
    // is ignored too. A skip drops the whole subtree, also a read-only island in it.
    if (FIELD_ROLES.has(node.role?.value) || isEditable(node)) {
      onSkip(node);
      continue;
    }
    const name = node.name?.value;
    const isText = !node.ignored && node.role?.value === TEXT_ROLE;
    if (isText && typeof name === "string" && name.trim() !== "") names.push(name);
    const childIds = node.childIds ?? [];
    for (let index = childIds.length - 1; index >= 0; index--) {
      const child = byId.get(childIds[index]);
      if (child !== undefined) stack.push(child);
    }
  }
  return names;
}

// No `enable`, because this command has no enabled check, and so no `disable`. The
// AX context stays on the document until detach (from source, not tested live).
async function readText(session: CdpSession, tabId: number): Promise<{ text: string; skippedEditable: boolean }> {
  const { nodes = [] } = await session.send<{ nodes?: AXNode[] }>(tabId, "Accessibility.getFullAXTree");
  let skippedEditable = false;
  const names = textNames(nodes, (node) => {
    skippedEditable ||= isEditorSkip(node);
  });
  return { text: names.join("\n"), skippedEditable };
}

// The index `count` code points after `start`. A cut here cannot split a surrogate
// pair. Unicode counts and not UTF-16 units, so a page that changes between calls
// cannot put a cursor inside a pair.
function advance(text: string, start: number, count: number): number {
  let index = start;
  for (let left = count; left > 0 && index < text.length; left--) {
    index += text.codePointAt(index)! > 0xffff ? 2 : 1;
  }
  return index;
}

// The error text repeats no value, because a model can copy a cursor from a page.
function offsetOf(cursor: string | undefined): number {
  if (cursor === undefined) return 0;
  const offset = Number(cursor);
  if (CURSOR.test(cursor) && Number.isSafeInteger(offset)) return offset;
  throw new ToolError({
    code: "bad_args",
    message: "This cursor did not come from page_text.",
    fix: "Call page_text with no cursor to start again.",
    source: "builtin",
  });
}

// The cursor is the count of code points already returned, and each call reads the
// tree again. So the worker keeps no state, and the text can shift if the page
// changes. `skipped_editable` is for the whole tree of this call and not for the slice,
// so each page of a walk has it. The daemon checks the cap on `max_chars`.
export const pageText: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const maxChars = (call.args.max_chars as number | undefined) ?? DEFAULT_MAX_CHARS;
    const offset = offsetOf(call.args.cursor as string | undefined); // Before any send.
    const { text, skippedEditable } = await readText(session, tabId);
    const start = advance(text, 0, offset);
    const end = advance(text, start, maxChars);
    const page = await loadedPage(call.client, tabId);
    return {
      tab_id: tabId,
      page: { ...page, ...(skippedEditable ? { skipped_editable: true } : {}), text: text.slice(start, end) },
      result: end < text.length ? { more_cursor: String(offset + maxChars) } : {},
    };
  });
