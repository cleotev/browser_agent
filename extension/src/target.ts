// The one reader of a target (spec 17.4, Protected actions, items 4 and 12; plan D29, D35, and
// the J6 record of #244): for a node, its name and role in the stored tree, the `href` of its
// link, its form with the `action` and the `autocomplete` of the fields, and the URL of its
// frame. One DOMSnapshot.captureSnapshot with no styles and no enable, in the session of the
// node, holds the parent links, the attributes, and the backend node ids (J6: 0 to 5 ms, and a
// frame from another site needs the session of that frame). The reply can hold the value of a
// field in `inputValue`, and a field can hold a typed secret (review finding F12), so this
// module reads only the node names, types, parent links, backend node ids, attributes, and the
// URLs of each document, and it keeps no part of the reply after it returns. The rules of
// rules.ts and the step of checks/protected.ts read what it gives.

import type { CdpSession } from "./cdp.js";
import { objectOf, text } from "./dispatch.js";
import type { NodeRef } from "./locate.js";
import type { NodeKey } from "./store.js";
import { readTab } from "./tab_read.js";
import { frameOf, frameSession } from "./tab_state.js";
import { currentNode, rowOf } from "./tree.js";

const SNAPSHOT_METHOD = "DOMSnapshot.captureSnapshot";

// The form of a target. `action` is absolute: the `formaction` of the submit control, else the
// `action` of the form, else the URL of the document. `autocomplete` holds each token of each
// field of the form, in lower case. `submit` is true when the target is a submit control of the
// form, and `submits` holds the backend node ids of the submit controls of the form, in page
// order (#256 reads it for Enter in a field).
export interface TargetForm {
  action: string;
  autocomplete: string[];
  submit: boolean;
  submits: number[];
}

// A node of a target. `point` marks the hit node of a point, for the rule of D35.
export interface TargetNode extends NodeRef {
  point?: true;
}

// `node` is the key of the target node in the sticky ids (tab_safety.ts). `name` and `role` are
// its own, else those of `parent`. `parent` is its nearest parent with a name in the stored tree
// (D35), for a node with no name of its own and for each point: the rules run on the hit node
// and on that parent, so an icon with its own name inside "Buy now" still asks.
export interface TargetInfo {
  node: NodeKey;
  parent?: { node: NodeKey; name: string };
  name: string;
  role: string;
  href?: string;
  form?: TargetForm;
  frameUrl: string;
}

const DOCUMENT_NODE = 9;
const FRAGMENT_NODE = 11; // A shadow root.
// The elements that a form owns (HTML, from general knowledge). The walk to the form of a target
// stops at the first one, so a span inside a button takes the form of the button.
const CONTROLS = new Set(["BUTTON", "INPUT", "SELECT", "TEXTAREA"]);
const FIELDS = new Set(["INPUT", "SELECT", "TEXTAREA"]);
const LINKS = new Set(["A", "AREA"]);
const BUTTON_TYPES = new Set(["submit", "reset", "button"]);
const SUBMIT_INPUTS = new Set(["submit", "image"]);
const SPACES = /[\t\n\f\r ]+/;

// The key of a node: the frame id of its session (the target id of a frame from another site),
// absent for the top session, and its backend node id. Backend node ids are unique in one
// renderer process, and a session is one process, so the key names one node of the tab.
export function nodeKey(tabId: number, sessionId: string | undefined, backendNodeId: number): NodeKey {
  if (sessionId === undefined) return { node: backendNodeId };
  return { frame: frameSession(tabId, sessionId)?.frameId ?? sessionId, node: backendNodeId };
}

function numbers(value: unknown): number[] {
  return Array.isArray(value) ? value : [];
}

// One document of a snapshot reply, read by index. The reply has one table of strings, and each
// field of a node is an index into it.
class SnapshotDoc {
  readonly parents: number[];
  readonly types: number[];
  readonly backends: number[];
  readonly #names: number[];
  readonly #attributes: unknown[];
  readonly #strings: unknown[];
  readonly url: string;
  readonly base: string;
  readonly frameId: string;

  constructor(strings: unknown[], doc: Record<string, unknown>) {
    const nodes = objectOf(doc.nodes);
    this.#strings = strings;
    this.parents = numbers(nodes.parentIndex);
    this.types = numbers(nodes.nodeType);
    this.backends = numbers(nodes.backendNodeId);
    this.#names = numbers(nodes.nodeName);
    this.#attributes = Array.isArray(nodes.attributes) ? nodes.attributes : [];
    this.url = this.#text(doc.documentURL);
    this.base = this.#text(doc.baseURL) || this.url;
    this.frameId = this.#text(doc.frameId);
  }

  #text(index: unknown): string {
    return typeof index === "number" ? text(this.#strings[index]) : "";
  }

  // The parent index, or -1 at the root. The snapshot lists the nodes in page order, so a
  // parent comes before its children, and a link that does not is no link.
  parent(index: number): number {
    const parent = this.parents[index];
    return typeof parent === "number" && parent >= 0 && parent < index ? parent : -1;
  }

  tag(index: number): string {
    return this.#text(this.#names[index]).toUpperCase();
  }

  // The first value of an attribute. `attributes` of a node is a flat list of name and value
  // indexes.
  attribute(index: number, name: string): string | undefined {
    const pairs = numbers(this.#attributes[index]);
    for (let at = 0; at + 1 < pairs.length; at += 2) {
      if (this.#text(pairs[at]) === name) return this.#text(pairs[at + 1]);
    }
    return undefined;
  }

  // A shadow root and a document end a walk to a form: a form owns no node of another tree.
  endsTree(index: number): boolean {
    return this.types[index] === DOCUMENT_NODE || this.types[index] === FRAGMENT_NODE;
  }
}

// The document of the reply that holds the node, with its index there.
function findNode(reply: unknown, backendNodeId: number): { doc: SnapshotDoc; index: number; first: boolean } | undefined {
  const { documents, strings } = objectOf(reply);
  if (!Array.isArray(documents)) return undefined;
  const table = Array.isArray(strings) ? strings : [];
  for (const [at, entry] of documents.entries()) {
    const backends = numbers(objectOf(objectOf(entry).nodes).backendNodeId);
    const index = backends.indexOf(backendNodeId);
    if (index >= 0) return { doc: new SnapshotDoc(table, objectOf(entry)), index, first: at === 0 };
  }
  return undefined;
}

// A URL made absolute with the base of the document, or undefined for one that does not parse.
function absolute(value: string, base: string): string | undefined {
  try {
    return new URL(value, base || undefined).href;
  } catch {
    return undefined;
  }
}

// A name counts when it has a character that is not white space.
function hasName(entry: { name: string } | undefined): boolean {
  return entry !== undefined && entry.name.trim() !== "";
}

// The `href` attribute of the node or of its nearest A or AREA parent, absolute. An A with no
// `href` is no link. The walk stays in the document of the node.
function hrefOf(doc: SnapshotDoc, index: number): string | undefined {
  for (let at = index; at >= 0 && doc.types[at] !== DOCUMENT_NODE; at = doc.parent(at)) {
    if (!LINKS.has(doc.tag(at))) continue;
    const href = doc.attribute(at, "href");
    if (href !== undefined) return absolute(href.trim(), doc.base);
  }
  return undefined;
}

// A BUTTON with the type submit or no valid type, or an INPUT with the type submit or image.
function isSubmit(doc: SnapshotDoc, index: number): boolean {
  const type = (doc.attribute(index, "type") ?? "").trim().toLowerCase();
  if (doc.tag(index) === "BUTTON") return type === "submit" || !BUTTON_TYPES.has(type);
  return doc.tag(index) === "INPUT" && SUBMIT_INPUTS.has(type);
}

// The forms of a document: the nearest FORM of each node, itself included, in one pass over
// the page order, and the first element of each id in page order, a FORM or not.
class FormMap {
  readonly #doc: SnapshotDoc;
  readonly #above: Int32Array;
  readonly #byId = new Map<string, number>();

  constructor(doc: SnapshotDoc) {
    this.#doc = doc;
    this.#above = new Int32Array(doc.backends.length).fill(-1);
    for (let index = 0; index < doc.backends.length; index++) {
      const id = doc.attribute(index, "id");
      if (id !== undefined && id !== "" && !this.#byId.has(id)) this.#byId.set(id, index);
      if (doc.tag(index) === "FORM") {
        this.#above[index] = index;
      } else if (!doc.endsTree(index)) {
        const parent = doc.parent(index);
        this.#above[index] = parent < 0 ? -1 : this.#above[parent];
      }
    }
  }

  // The nearest FORM of the node or of a parent in its tree, or -1.
  above(index: number): number {
    return this.#above[index] ?? -1;
  }

  // The form that owns a control: the form that its `form` attribute names, else its nearest
  // FORM parent. The attribute names the first element with that id, and when that element
  // is not a FORM, or there is none, the control has no form (HTML, from general knowledge).
  owner(index: number): number {
    const id = this.#doc.attribute(index, "form");
    if (id === undefined || !CONTROLS.has(this.#doc.tag(index))) return this.above(index);
    const named = this.#byId.get(id);
    return named !== undefined && this.#doc.tag(named) === "FORM" ? named : -1;
  }
}

// The nearest control of the node or of a parent, before a FORM or the end of the tree.
function controlOf(doc: SnapshotDoc, index: number): number {
  for (let at = index; at >= 0 && !doc.endsTree(at); at = doc.parent(at)) {
    if (CONTROLS.has(doc.tag(at))) return at;
    if (doc.tag(at) === "FORM") return -1;
  }
  return -1;
}

// The form of the target, or undefined for a node in no form.
function formOf(doc: SnapshotDoc, index: number): TargetForm | undefined {
  const forms = new FormMap(doc);
  const control = controlOf(doc, index);
  const form = control >= 0 ? forms.owner(control) : forms.above(index);
  if (form < 0) return undefined;
  const submit = control >= 0 && isSubmit(doc, control);
  const autocomplete: string[] = [];
  const submits: number[] = [];
  for (let at = 0; at < doc.backends.length; at++) {
    if (!CONTROLS.has(doc.tag(at)) || forms.owner(at) !== form) continue;
    if (FIELDS.has(doc.tag(at))) {
      const tokens = (doc.attribute(at, "autocomplete") ?? "").toLowerCase().split(SPACES);
      autocomplete.push(...tokens.filter((token) => token !== ""));
    }
    if (isSubmit(doc, at)) submits.push(doc.backends[at]);
  }
  // HTML: the `formaction` of the submit control wins, and an empty action is the document URL.
  const action = ((submit ? doc.attribute(control, "formaction") : undefined) ?? doc.attribute(form, "action") ?? "").trim();
  return {
    action: (action === "" ? undefined : absolute(action, doc.base)) ?? doc.url,
    autocomplete,
    submit,
    submits,
  };
}

// The URL of the frame of the node: the tab URL for the top document of the top session, else
// the URL of its frame in the frame map, or the tab URL for a frame that the map does not have
// (it is then on the top site, spec 17.4, Site permission, item 11 (4)). The first document of
// a reply is the root of its session, and a later one is a frame in the same process.
function frameUrlOf(tabId: number, node: NodeRef, found: { doc: SnapshotDoc; first: boolean } | undefined, tabUrl: string): string {
  const inProcess = found !== undefined && !found.first ? found.doc.frameId : undefined;
  const frameId = inProcess || (node.sessionId === undefined ? undefined : frameSession(tabId, node.sessionId)?.frameId);
  const url = frameId === undefined ? undefined : frameOf(tabId, frameId)?.url;
  return url || tabUrl;
}

// The nearest parent of the node with a name in the stored tree, up to the document, whose name
// is the page title and does not count.
function namedParent(
  tabId: number,
  node: NodeRef,
  { doc, index }: { doc: SnapshotDoc; index: number },
): { node: NodeKey; name: string; role: string } | undefined {
  for (let at = doc.parent(index); at >= 0 && doc.types[at] !== DOCUMENT_NODE; at = doc.parent(at)) {
    const parent = currentNode(tabId, node.sessionId, doc.backends[at]);
    if (parent !== undefined && hasName(parent)) return { ...parent, node: nodeKey(tabId, node.sessionId, doc.backends[at]) };
  }
  return undefined;
}

// The name of the target (D35): its own name in the stored tree, else the name of its nearest
// parent with a name there. A point gets that parent also when the hit node has a name.
function nameOf(
  tabId: number,
  node: TargetNode,
  found: { doc: SnapshotDoc; index: number } | undefined,
): Pick<TargetInfo, "name" | "role" | "parent"> {
  const own = currentNode(tabId, node.sessionId, node.backendNodeId);
  const named = hasName(own);
  const parent = found === undefined || (named && node.point !== true) ? undefined : namedParent(tabId, node, found);
  const shown = named || parent === undefined ? own : parent;
  return {
    name: shown?.name ?? "",
    role: shown?.role ?? "",
    ...(parent === undefined ? {} : { parent: { node: parent.node, name: parent.name } }),
  };
}

// The reader (D29). The `href` of the DOM comes first, because the snapshot is of the moment of
// the input and the stored row is of the last read, and the `url` of the row of the node is the
// fallback. A node that the snapshot does not hold, as one that left the page, has no form.
// `tabUrl` is the URL of the tab, read when the caller has none.
export async function readTarget(session: CdpSession, tabId: number, node: TargetNode, tabUrl?: string): Promise<TargetInfo> {
  const [reply, url] = await Promise.all([
    session.send<unknown>(tabId, SNAPSHOT_METHOD, { computedStyles: [] }, node.sessionId),
    tabUrl ?? readTab(tabId).then((tab) => tab.url ?? ""),
  ]);
  const found = findNode(reply, node.backendNodeId);
  const { name, role, parent } = nameOf(tabId, node, found);
  const href = (found === undefined ? undefined : hrefOf(found.doc, found.index)) ?? rowOf(tabId, node.sessionId, node.backendNodeId)?.url;
  const form = found === undefined ? undefined : formOf(found.doc, found.index);
  return {
    node: nodeKey(tabId, node.sessionId, node.backendNodeId),
    ...(parent === undefined ? {} : { parent }),
    name,
    role,
    ...(href === undefined ? {} : { href }),
    ...(form === undefined ? {} : { form }),
    frameUrl: frameUrlOf(tabId, node, found, url),
  };
}
