// The snapshot readers of a target (spec 17.4, Protected actions, items 4 and 12; plan D29, D35, and
// the J6 record of #244): for a node, its name and role, the `href` of its
// link, its form with the `action` and the `autocomplete` of the fields, and the URL of its
// frame. One DOMSnapshot.captureSnapshot with no styles and no enable, in the session of the
// node, holds the parent links, the attributes, and the backend node ids (J6: 0 to 5 ms, and a
// frame from another site needs the session of that frame). The reply can hold the value of a
// field in `inputValue`, and a field can hold a typed secret (review finding F12), so this
// module reads only the node names, types, parent links, backend node ids, attributes, and the
// URLs of each document, and it keeps no part of the reply after it returns. The rules of
// rules.ts and the step of checks/protected.ts read what readTargets gives. The other reader,
// fileInputOf (#554; spec 17.5, file_upload, item 4), reads one such snapshot under the same rule
// for the one file input that a control of file_upload stands for.
//
// The keys of #256 (spec 17.4, Protected actions, item 15): with `keys`, a field of a form
// counts as a submit control of that form, with the `action` of the form, because Enter there
// submits it, and the first submit control of the form, the default button that Enter clicks
// (HTML, from general knowledge), is a second target with its own name, `formaction`, and key.
// The names of the rules come from the stored tree, else, for a node that came after it, from
// one read of the AX tree of the document of that node, or from the names that the caller read.

import type { CdpSession } from "./cdp.js";
import { objectOf, text } from "./dispatch.js";
import type { NodeRef } from "./locate.js";
import type { NodeKey } from "./store.js";
import { readTab } from "./tab_read.js";
import { frameOf, frameSession } from "./tab_state.js";
import type { NameSource, NodeName } from "./tree.js";
import { currentNode, frameRefused, namesIn, nodesOf, rowOf } from "./tree.js";

const SNAPSHOT_METHOD = "DOMSnapshot.captureSnapshot";

// The form of a target. `action` is absolute: the `formaction` of the submit control, else the
// `action` of the form, else the URL of the document. `autocomplete` holds each token of each
// field of the form, in lower case. `submit` is true when the target is a submit control of the
// form, or with `keys` a field of it, and `submits` holds the backend node ids of the submit
// controls of the form, in page order: the first is the default button of a key (#256).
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
// its own, else those of `parent`. `parent` is its nearest parent with a name in the source of
// the names (D35), for a node with no name of its own and for each point: the rules run on the
// hit node and on that parent, so an icon with its own name inside "Buy now" still asks.
// `fields` are the text fields above the node in the source, else above `parent`, and
// `sessionId` the session of the node, so a prompt can show its name through the mask (#305).
// The parent is above the node, so a parent under a masked field has the node under it too. The
// fields of the node also mask the name of a parent that is outside the field, the safe side.
export interface TargetInfo {
  node: NodeKey;
  parent?: { node: NodeKey; name: string };
  name: string;
  role: string;
  fields?: readonly number[];
  sessionId?: string;
  href?: string;
  form?: TargetForm;
  frameUrl: string;
}

// `tabUrl` is the URL of the tab, read when the caller has none. `keys` reads the node as the
// target of Enter or Space (#256). `names` is the source of the names, in place of the stored
// tree.
export interface ReadOptions {
  tabUrl?: string;
  keys?: boolean;
  names?: NameSource;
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

// The one send of each reader: the snapshot with no styles, in the session of the node (J6).
function snapshotOf(session: CdpSession, tabId: number, node: NodeRef): Promise<unknown> {
  return session.send<unknown>(tabId, SNAPSHOT_METHOD, { computedStyles: [] }, node.sessionId);
}

// Another node of the document of `node`, so in its session.
function inSessionOf(node: NodeRef, backendNodeId: number): NodeRef {
  return { ...(node.sessionId === undefined ? {} : { sessionId: node.sessionId }), backendNodeId };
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

// A node of a reply: its document and its index there. The first document of a reply is the
// root of its session, and a later one is a frame in the same process, whose id is `frameId`.
interface Found {
  doc: SnapshotDoc;
  index: number;
  frameId?: string;
}

// The document of the reply that holds the node, with its index there.
function findNode(reply: unknown, backendNodeId: number): Found | undefined {
  const { documents, strings } = objectOf(reply);
  if (!Array.isArray(documents)) return undefined;
  const table = Array.isArray(strings) ? strings : [];
  for (const [at, entry] of documents.entries()) {
    const backends = numbers(objectOf(objectOf(entry).nodes).backendNodeId);
    const index = backends.indexOf(backendNodeId);
    if (index < 0) continue;
    const doc = new SnapshotDoc(table, objectOf(entry));
    return { doc, index, ...(at === 0 || doc.frameId === "" ? {} : { frameId: doc.frameId }) };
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

// The `type` attribute of a control, trimmed and in lower case.
function typeOf(doc: SnapshotDoc, index: number): string {
  return (doc.attribute(index, "type") ?? "").trim().toLowerCase();
}

// A BUTTON with the type submit or no valid type, or an INPUT with the type submit or image.
function isSubmit(doc: SnapshotDoc, index: number): boolean {
  const type = typeOf(doc, index);
  if (doc.tag(index) === "BUTTON") return type === "submit" || !BUTTON_TYPES.has(type);
  return doc.tag(index) === "INPUT" && SUBMIT_INPUTS.has(type);
}

// A field that Enter submits the form from (#256): a SELECT, a TEXTAREA, or an INPUT that is not
// a submit control and not of a button type. A checkbox counts too, because a page can submit on
// any key.
function isField(doc: SnapshotDoc, index: number): boolean {
  const tag = doc.tag(index);
  if (!FIELDS.has(tag) || isSubmit(doc, index)) return false;
  return tag !== "INPUT" || !BUTTON_TYPES.has(typeOf(doc, index));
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

// The form of a node: the owner of its nearest control, else its nearest FORM parent, or -1.
function formAt(doc: SnapshotDoc, forms: FormMap, index: number): { control: number; form: number } {
  const control = controlOf(doc, index);
  return { control, form: control >= 0 ? forms.owner(control) : forms.above(index) };
}

// The absolute action of a form. HTML: the `formaction` of the submit control that submits it
// wins, and an empty action is the document URL. A field has no `formaction`.
function actionOf(doc: SnapshotDoc, form: number, submitter: number | undefined): string {
  const action = ((submitter === undefined ? undefined : doc.attribute(submitter, "formaction")) ?? doc.attribute(form, "action") ?? "").trim();
  return (action === "" ? undefined : absolute(action, doc.base)) ?? doc.url;
}

// A form read: the form of the target, and with `keys` for a field, the form of its default
// button and the index of that button, from the same pass.
interface FormRead {
  form: TargetForm;
  button?: { index: number; form: TargetForm };
}

// The form of the target, or undefined for a node in no form. With `keys`, a field counts as a
// submit control of its form (#256).
function formOf(doc: SnapshotDoc, index: number, keys: boolean): FormRead | undefined {
  const forms = new FormMap(doc);
  const { control, form } = formAt(doc, forms, index);
  if (form < 0) return undefined;
  const submitter = control >= 0 && isSubmit(doc, control) ? control : undefined;
  const asField = keys && control >= 0 && isField(doc, control);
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
  const own = { action: actionOf(doc, form, submitter), autocomplete, submit: submitter !== undefined || asField, submits };
  if (!asField || submits.length === 0) return { form: own };
  const first = doc.backends.indexOf(submits[0]);
  return { form: own, button: { index: first, form: { ...own, action: actionOf(doc, form, first), submit: true } } };
}

// The URL of the frame of the node: the tab URL for the top document of the top session, else
// the URL of its frame in the frame map, or the tab URL for a frame that the map does not have
// (it is then on the top site, spec 17.4, Site permission, item 11 (4)).
function frameUrlOf(tabId: number, node: NodeRef, found: Found | undefined, tabUrl: string): string {
  const frameId = found?.frameId ?? (node.sessionId === undefined ? undefined : frameSession(tabId, node.sessionId)?.frameId);
  const url = frameId === undefined ? undefined : frameOf(tabId, frameId)?.url;
  return url || tabUrl;
}

// The nearest parent of the node with a name in the source, up to the document, whose name is
// the page title and does not count.
function namedParent(
  tabId: number,
  node: NodeRef,
  { doc, index }: { doc: SnapshotDoc; index: number },
  names: NameSource,
): (NodeName & { node: NodeKey }) | undefined {
  for (let at = doc.parent(index); at >= 0 && doc.types[at] !== DOCUMENT_NODE; at = doc.parent(at)) {
    const parent = names(node.sessionId, doc.backends[at]);
    if (parent !== undefined && hasName(parent)) return { ...parent, node: nodeKey(tabId, node.sessionId, doc.backends[at]) };
  }
  return undefined;
}

// The name of the target (D35): its own name in the source, else the name of its nearest parent
// with a name there. A point gets that parent also when the hit node has a name.
function nameOf(
  tabId: number,
  node: TargetNode,
  found: { doc: SnapshotDoc; index: number } | undefined,
  names: NameSource,
): Pick<TargetInfo, "name" | "role" | "parent" | "fields"> {
  const own = names(node.sessionId, node.backendNodeId);
  const named = hasName(own);
  const parent = found === undefined || (named && node.point !== true) ? undefined : namedParent(tabId, node, found, names);
  const shown = named || parent === undefined ? own : parent;
  const fields = (own ?? parent)?.fields;
  return {
    name: shown?.name ?? "",
    role: shown?.role ?? "",
    ...(parent === undefined ? {} : { parent: { node: parent.node, name: parent.name } }),
    ...(fields === undefined ? {} : { fields }),
  };
}

// The source of the names when the caller gives none (#256): the stored tree, when it holds each
// node that the rules read by name, or the snapshot does not hold the node. Else a node came
// after the stored tree, and one Accessibility.getFullAXTree of its document gives the names of
// the page now: in its session, with the `frameId` of a later document of the snapshot, which is
// a frame in the same process. Chrome can refuse that frame (#164 item 3), and then the stored
// tree gives the names, as a page read leaves that frame out. Any other failure fails the call
// before the input.
async function namesFor(session: CdpSession, tabId: number, nodes: readonly NodeRef[], found: Found | undefined): Promise<NameSource> {
  const stored: NameSource = (sessionId, backendNodeId) => currentNode(tabId, sessionId, backendNodeId);
  if (found === undefined || nodes.every(({ sessionId, backendNodeId }) => stored(sessionId, backendNodeId) !== undefined)) return stored;
  const { sessionId } = nodes[0];
  const { frameId } = found;
  try {
    return namesIn([{ sessionId, nodes: await nodesOf(session, tabId, sessionId, frameId === undefined ? undefined : { frameId }) }]);
  } catch (thrown) {
    if (frameId !== undefined && frameRefused(thrown)) return stored;
    throw thrown;
  }
}

// What the reader gives for one node of a snapshot. The `href` of the DOM comes first, because
// the snapshot is of the moment of the input and the stored row is of the last read, and the
// `url` of the row of the node is the fallback.
function infoOf(
  tabId: number,
  node: TargetNode,
  found: Found | undefined,
  form: TargetForm | undefined,
  tabUrl: string,
  names: NameSource,
): TargetInfo {
  const { name, role, parent, fields } = nameOf(tabId, node, found, names);
  const href = (found === undefined ? undefined : hrefOf(found.doc, found.index)) ?? rowOf(tabId, node.sessionId, node.backendNodeId)?.url;
  return {
    node: nodeKey(tabId, node.sessionId, node.backendNodeId),
    ...(parent === undefined ? {} : { parent }),
    name,
    role,
    ...(fields === undefined ? {} : { fields }),
    ...(node.sessionId === undefined ? {} : { sessionId: node.sessionId }),
    ...(href === undefined ? {} : { href }),
    ...(form === undefined ? {} : { form }),
    frameUrl: frameUrlOf(tabId, node, found, tabUrl),
  };
}

// The reader (D29): one snapshot for the node. The first target is the node. With `keys`, the
// default button of the form of a field follows it. A node that the snapshot does not hold, as
// one that left the page, has no form.
export async function readTargets(
  session: CdpSession,
  tabId: number,
  node: TargetNode,
  { tabUrl, keys = false, names }: ReadOptions = {},
): Promise<TargetInfo[]> {
  const [reply, url] = await Promise.all([snapshotOf(session, tabId, node), tabUrl ?? readTab(tabId).then((tab) => tab.url ?? "")]);
  const found = findNode(reply, node.backendNodeId);
  const read = found === undefined ? undefined : formOf(found.doc, found.index, keys);
  // The default button is in the document and the session of the field.
  const button =
    found === undefined || read?.button === undefined
      ? undefined
      : {
          node: inSessionOf(node, found.doc.backends[read.button.index]),
          at: { ...found, index: read.button.index },
          form: read.button.form,
        };
  const source = names ?? (await namesFor(session, tabId, button === undefined ? [node] : [node, button.node], found));
  const own = infoOf(tabId, node, found, read?.form, url, source);
  return button === undefined ? [own] : [own, infoOf(tabId, button.node, button.at, button.form, url, source)];
}

// --- The file input of a control (#554; spec 17.5, file_upload, item 4)

// An INPUT with the type file, in any case, and no `disabled` attribute on it or on a FIELDSET above
// it in its tree. A form does not submit a field under a disabled FIELDSET, except a field in the
// first LEGEND of that FIELDSET (HTML, from general knowledge). Here a field in a LEGEND counts as
// disabled too, the safe side: LBA never gives a file to an input that its form would not submit.
function isFileField(doc: SnapshotDoc, index: number): boolean {
  if (doc.tag(index) !== "INPUT" || typeOf(doc, index) !== "file" || doc.attribute(index, "disabled") !== undefined) return false;
  for (let at = doc.parent(index); at >= 0 && !doc.endsTree(at); at = doc.parent(at)) {
    if (doc.tag(at) === "FIELDSET" && doc.attribute(at, "disabled") !== undefined) return false;
  }
  return true;
}

// The root of the tree of a node: its document or its shadow root, or -1 for a broken link.
function treeOf(doc: SnapshotDoc, index: number): number {
  let at = index;
  while (at >= 0 && !doc.endsTree(at)) at = doc.parent(at);
  return at;
}

// Rule 1: a LABEL with a non-empty `for` stands only for the first element with that id in its
// tree (its document or its shadow root). That element is the input when it is a file input; in
// each other case the label stands for no input, and the list is empty. Undefined for a node that
// is not such a label.
function labelled(doc: SnapshotDoc, index: number): number[] | undefined {
  if (doc.tag(index) !== "LABEL") return undefined;
  const id = doc.attribute(index, "for");
  if (id === undefined || id === "") return undefined;
  const tree = treeOf(doc, index);
  if (tree < 0) return []; // A broken parent link names no tree, so it matches no other node.
  for (let at = 0; at < doc.backends.length; at++) {
    if (doc.attribute(at, "id") === id && treeOf(doc, at) === tree) return isFileField(doc, at) ? [at] : [];
  }
  return [];
}

// Rule 2: the file inputs among the descendants of the node, also in its shadow roots, and not in
// a TEMPLATE. A parent comes before its children, so one pass in page order marks each node under
// the node. A frame is another document of the reply, so the pass never goes into it.
function inside(doc: SnapshotDoc, index: number): number[] {
  const under = new Uint8Array(doc.backends.length);
  under[index] = 1;
  const found: number[] = [];
  for (let at = index + 1; at < doc.backends.length; at++) {
    const parent = doc.parent(at);
    if (parent < 0 || under[parent] === 0 || doc.tag(parent) === "TEMPLATE") continue;
    under[at] = 1;
    if (isFileField(doc, at)) found.push(at);
  }
  return found;
}

// Rule 3: the file inputs that the form of the node owns, by a FORM parent or by `form`.
function inForm(doc: SnapshotDoc, index: number): number[] {
  const forms = new FormMap(doc);
  const { form } = formAt(doc, forms, index);
  if (form < 0) return [];
  const found: number[] = [];
  for (let at = 0; at < doc.backends.length; at++) {
    if (isFileField(doc, at) && forms.owner(at) === form) found.push(at);
  }
  return found;
}

// The file inputs that the node stands for: rule 1 alone for a LABEL with a non-empty `for`, else
// rule 2 when it finds an input, else rule 3.
function fileInputsAt(doc: SnapshotDoc, index: number): number[] {
  const label = labelled(doc, index);
  if (label !== undefined) return label;
  const within = inside(doc, index);
  return within.length > 0 ? within : inForm(doc, index);
}

// The one file input that a control stands for (#554; spec 17.5, file_upload, item 4), from one
// snapshot in the session of the node, or undefined (none, two or more, or a node that left the
// page). Each input is in the document of the node, so it has the session, the frame, and the site
// of the node, which targetOf checked. A failed send fails the call, as in readTargets.
export async function fileInputOf(session: CdpSession, tabId: number, node: NodeRef): Promise<NodeRef | undefined> {
  const found = findNode(await snapshotOf(session, tabId, node), node.backendNodeId);
  if (found === undefined) return undefined;
  const inputs = fileInputsAt(found.doc, found.index);
  return inputs.length === 1 ? inSessionOf(node, found.doc.backends[inputs[0]]) : undefined;
}
