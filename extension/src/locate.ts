// Where a target is on the page, and whether a click there reaches it (spec 17.3,
// Click, items 2, 3, and 5, and section 18, items 4 and 8). A node's box comes from its
// own session, in the viewport of that session. The mouse goes to the top session in
// page coordinates, so a node of a frame session adds the offset of the content box of
// each frame above it (spec 17.3, Frames). act uses all of it, and wait_for (#132),
// type (#133), scroll and drag (#134), and link_click (#137) use the parts they need.

import type { CdpSession } from "./cdp.js";
import { isNotVisible, staleRefError, staleSessionError } from "./cdp_errors.js";
import { RETRY_FIX, ToolError, objectOf, text } from "./dispatch.js";
import type { Point } from "./input.js";
import { wheelAt } from "./input.js";
import type { PageCover, ProtocolError } from "./proto.js";
import { readMask } from "./secrets.js";
import { frameSession, sessionOfFrame } from "./tab_state.js";
import { nodeOf, shownName, tableOf } from "./tree.js";

export const WHEEL_STEPS = 10; // Then DOM.scrollIntoViewIfNeeded (spec 18, item 8.3).
export const WHEEL_PAUSE_MS = 50; // So the scroll of a wheel step or of the fallback shows in the next box.
const MAX_FRAME_DEPTH = 10; // Frames in frames, as a guard against a loop.
// The Chrome role of an <iframe> node in the AX tree (the Chrome 156 capture of
// test/fixtures/ax_contenteditable.json).
const IFRAME_ROLE = "Iframe";
// The message of a backend node id with no node, not of a gone frame session.
const STALE_NODE = staleRefError().message;

// The input types of a date or time field, whose parts (the month, the day, ...) are nodes of
// the user agent shadow tree of the INPUT (#466, from general knowledge). act.ts spreads it into
// NOT_TEXT_TYPES. Not `datetime`, which HTML does not know, so it is a text box.
export const DATE_TIME_TYPES: ReadonlySet<string> = new Set(["date", "month", "week", "time", "datetime-local"]);

export interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}

// A node of one session of the tab: the top session has no sessionId.
export interface NodeRef {
  sessionId?: string;
  backendNodeId: number;
}

// The node at a point, with the frame that DOM.getNodeForLocation names for it, when it
// names one: a same-process frame has no session of its own, so only this tells it (#252).
export interface HitNode extends NodeRef {
  frameId?: string;
}

// The layout viewport of a session in CSS pixels (Page.getLayoutMetrics,
// cssLayoutViewport): its scroll offset in the document, and its size.
export interface Viewport {
  pageX: number;
  pageY: number;
  width: number;
  height: number;
}

// The border box and the content box of a node, in the viewport of its session.
export interface BoxModel {
  border: Rect;
  content: Rect;
}

// The center of a node's border box and the visible part of its session (the top
// viewport, cut by each frame above the node), both in page coordinates.
export interface Place {
  center: Point;
  area: Rect;
}

// What a DOM.describeNode reply holds of a node (the CDP docs). `distributedNodes` lists
// the nodes that a <slot> holds, each as a BackendNode with its backendNodeId and its
// nodeName. `shadowRootType` is the type of a shadow root: `user-agent`, `open`, or
// `closed`.
export interface DomNode {
  backendNodeId?: unknown;
  nodeName?: unknown;
  nodeValue?: unknown;
  shadowRootType?: unknown;
  distributedNodes?: unknown;
  attributes?: unknown;
  frameId?: unknown;
  children?: unknown;
  shadowRoots?: unknown;
  contentDocument?: unknown;
  pseudoElements?: unknown;
  templateContent?: unknown;
}

const isNumber = (value: unknown): value is number => typeof value === "number" && Number.isFinite(value);

const ORIGIN: Point = { x: 0, y: 0 };

export function coveredError(): ProtocolError {
  return {
    code: "covered",
    message: "Another element covers the target.",
    fix: "Another element covers the target. Scroll, close the cover, or call read_page again.",
    source: "builtin",
  };
}

// The fix of spec 17.3, Click, item 5, for an empty box and for a center that the
// scroll did not bring into view.
export function notVisibleError(ref: string): ProtocolError {
  return {
    code: "bad_args",
    message: `${ref} is not visible.`,
    fix: `${ref} is not visible. Call read_page again.`,
    source: "builtin",
  };
}

// A point outside the viewport (spec 17.3, Tool inputs, field rule 2).
export function outsideViewportError(view: Viewport): ProtocolError {
  return {
    code: "bad_args",
    message: "The point is outside the viewport.",
    fix: `Use a point inside the viewport of ${Math.floor(view.width)} by ${Math.floor(view.height)} CSS pixels.`,
    source: "builtin",
  };
}

// The messages are fixed, as for every cdp_error (spec 17.1, MCP result).
function noAnswer(what: string): ToolError {
  return new ToolError({
    code: "cdp_error",
    message: `Chrome gave no ${what} for the act.`,
    fix: RETRY_FIX,
    source: "builtin",
  });
}

const noLayout = (): ToolError => noAnswer("viewport size");
const noHit = (): ToolError => noAnswer("node at the point");

export function inside(point: Point, rect: Rect): boolean {
  return point.x >= rect.x && point.x < rect.x + rect.width && point.y >= rect.y && point.y < rect.y + rect.height;
}

function viewRect(view: Viewport): Rect {
  return { x: 0, y: 0, width: view.width, height: view.height };
}

function intersect(a: Rect, b: Rect): Rect {
  const x = Math.max(a.x, b.x);
  const y = Math.max(a.y, b.y);
  const width = Math.max(0, Math.min(a.x + a.width, b.x + b.width) - x);
  const height = Math.max(0, Math.min(a.y + a.height, b.y + b.height) - y);
  return { x, y, width, height };
}

function centerOf(rect: Rect): Point {
  return { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 };
}

function clamp(value: number, low: number, high: number): number {
  return Math.min(Math.max(value, low), Math.max(low, high));
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// The bounding rect of a CDP quad (four x, y pairs), or null for another value.
function rectOf(quad: unknown): Rect | null {
  if (!Array.isArray(quad) || quad.length !== 8 || !quad.every(isNumber)) return null;
  const xs = [quad[0], quad[2], quad[4], quad[6]];
  const ys = [quad[1], quad[3], quad[5], quad[7]];
  const x = Math.min(...xs);
  const y = Math.min(...ys);
  return { x, y, width: Math.max(...xs) - x, height: Math.max(...ys) - y };
}

export async function viewportOf(session: CdpSession, tabId: number, sessionId?: string): Promise<Viewport> {
  const { cssLayoutViewport } = await session.send<{ cssLayoutViewport?: unknown }>(
    tabId,
    "Page.getLayoutMetrics",
    undefined,
    sessionId,
  );
  const { pageX, pageY, clientWidth, clientHeight } = objectOf(cssLayoutViewport);
  if (!isNumber(pageX) || !isNumber(pageY) || !isNumber(clientWidth) || !isNumber(clientHeight)) throw noLayout();
  return { pageX, pageY, width: clientWidth, height: clientHeight };
}

// The one function of D11: a point in the viewport of a session to the point of
// DOM.getNodeForLocation, which takes document coordinates, so the scroll offset of
// the layout viewport adds (the I4 record). The command takes integers.
export function hitPoint(point: Point, view: Viewport): Point {
  return { x: Math.round(point.x + view.pageX), y: Math.round(point.y + view.pageY) };
}

// The boxes of a node, or null for a node with no box: no layout ("Could not compute
// box model.") or an empty border box (spec 17.3, Click, item 5). A node that is gone
// gives stale_ref (spec 17.3, Refs, item 2).
export async function boxModelOf(session: CdpSession, tabId: number, node: NodeRef): Promise<BoxModel | null> {
  let reply: { model?: unknown };
  try {
    reply = await session.send(tabId, "DOM.getBoxModel", { backendNodeId: node.backendNodeId }, node.sessionId);
  } catch (thrown) {
    if (thrown instanceof ToolError && isNotVisible(thrown.error)) return null;
    throw thrown;
  }
  const model = objectOf(reply.model);
  const border = rectOf(model.border);
  const content = rectOf(model.content);
  if (border === null || content === null || border.width <= 0 || border.height <= 0) return null;
  return { border, content };
}

// The border box of a node, or null for no box, as for the `ref` check of wait_for.
export async function boxOf(session: CdpSession, tabId: number, node: NodeRef): Promise<Rect | null> {
  return (await boxModelOf(session, tabId, node))?.border ?? null;
}

// DOM.describeNode of a node, and with `subtree` of all its descendants, through shadow
// roots and frames unless `pierce` is false.
export async function describe(
  session: CdpSession,
  tabId: number,
  node: NodeRef,
  subtree = false,
  pierce = subtree,
): Promise<DomNode> {
  const params = subtree ? { backendNodeId: node.backendNodeId, depth: -1, pierce } : { backendNodeId: node.backendNodeId };
  const { node: described } = await session.send<{ node?: unknown }>(tabId, "DOM.describeNode", params, node.sessionId);
  return objectOf(described) as DomNode;
}

// DOM.describeNode of a node with its children and no deeper node. With no `depth`, Chrome
// gives no children, also to a node whose one child is a text node, and with `depth: 1` it
// gives them; the shadowRoots of a host come with both (verified live 2026-12-02, Chrome
// 158.0.8127.107, #458). The CDP docs give 1 as the default depth.
async function describeWithChildren(session: CdpSession, tabId: number, node: NodeRef): Promise<DomNode> {
  const params = { backendNodeId: node.backendNodeId, depth: 1 };
  const { node: described } = await session.send<{ node?: unknown }>(tabId, "DOM.describeNode", params, node.sessionId);
  return objectOf(described) as DomNode;
}

// The nodes under a described node: children, shadow roots, the documents of frames in
// the same process, pseudo elements, and template content. Not the node itself.
function nodesUnder(root: DomNode): DomNode[] {
  const nodes: DomNode[] = [];
  const stack: unknown[] = [];
  const push = (value: unknown): void => {
    if (Array.isArray(value)) stack.push(...value);
    else if (value !== undefined) stack.push(value);
  };
  const expand = (node: DomNode): void => {
    push(node.children);
    push(node.shadowRoots);
    push(node.contentDocument);
    push(node.pseudoElements);
    push(node.templateContent);
  };
  expand(root);
  for (let next = stack.pop(); next !== undefined; next = stack.pop()) {
    const node = objectOf(next) as DomNode;
    nodes.push(node);
    expand(node);
  }
  return nodes;
}

// A list of described nodes from a reply field, or none.
function nodesIn(value: unknown): DomNode[] {
  return Array.isArray(value) ? value.map((entry) => objectOf(entry) as DomNode) : [];
}

// The user agent shadow roots of a described host, as of a date INPUT (#466).
function userAgentRoots(node: DomNode): DomNode[] {
  return nodesIn(node.shadowRoots).filter((root) => text(root.shadowRootType) === "user-agent");
}

// One walk of a described subtree: the backend node ids under its root, and the nodes
// that each <slot> of it holds, the root included.
function scan(root: DomNode): { ids: Set<number>; slotted: DomNode[] } {
  const ids = new Set<number>();
  const slotted = nodesIn(root.distributedNodes);
  for (const { backendNodeId, distributedNodes } of nodesUnder(root)) {
    if (isNumber(backendNodeId)) ids.add(backendNodeId);
    slotted.push(...nodesIn(distributedNodes));
  }
  return { ids, slotted };
}

// The backend node ids under a described node.
function descendants(root: DomNode): Set<number> {
  return scan(root).ids;
}

function isText(node: DomNode): boolean {
  return text(node.nodeName) === "#text";
}

// DOM.describeNode of a node, or undefined for a node that left the page. A gone frame
// session still fails.
async function describeIfThere(
  session: CdpSession,
  tabId: number,
  node: NodeRef,
  subtree = false,
): Promise<DomNode | undefined> {
  try {
    return await describe(session, tabId, node, subtree);
  } catch (thrown) {
    const gone = thrown instanceof ToolError && thrown.error.code === "stale_ref" && thrown.error.message === STALE_NODE;
    if (gone) return undefined;
    throw thrown;
  }
}

// Every value of an attribute of a described element. `attributes` is a flat list of
// names and values, and an attribute with a namespace and no prefix comes under its
// plain name, so a name can come twice (the record of #175).
export function attributesOf(node: DomNode, name: string): string[] {
  const { attributes } = node;
  if (!Array.isArray(attributes)) return [];
  const values: string[] = [];
  for (let index = 0; index + 1 < attributes.length; index += 2) {
    if (attributes[index] === name) values.push(text(attributes[index + 1]));
  }
  return values;
}

// The first value of an attribute of a described element.
export function attributeOf(node: DomNode, name: string): string | undefined {
  return attributesOf(node, name)[0];
}

// The children of a described node, without shadow roots.
function childrenOf(node: DomNode): DomNode[] {
  return nodesIn(node.children);
}

// The text of the text nodes under a described node.
function textOf(node: DomNode): string {
  return isText(node) ? text(node.nodeValue) : childrenOf(node).map(textOf).join("");
}

// HTML white space collapses to one space, with none at the ends. Other white space, as
// a no-break space, stays.
export function collapse(value: string): string {
  return value.replace(/[\t\n\f\r ]+/g, " ").replace(/^ | $/g, "");
}

// An option of a <select>: its label and its value, as HTMLOptionElement gives them.
export interface SelectOption {
  label: string;
  value: string;
}

// The options of a described <select> in page order, also in an <optgroup>. The label
// is the label attribute, else the text, and the value is the value attribute, else the
// text, each with HTML white space collapsed except a value attribute (the HTML spec,
// from general knowledge).
export function optionsOf(select: DomNode): SelectOption[] {
  const options: SelectOption[] = [];
  for (const child of childrenOf(select)) {
    if (text(child.nodeName).toUpperCase() !== "OPTION") {
      options.push(...optionsOf(child));
      continue;
    }
    const own = (): string => collapse(textOf(child));
    options.push({ label: collapse(attributeOf(child, "label") ?? "") || own(), value: attributeOf(child, "value") ?? own() });
  }
  return options;
}

// The <iframe> nodes of a session in the stored tree, in page order: of its document
// and of each same-process frame in it (#164), where the owner of a frame of another
// site can be.
function iframesIn(tabId: number, sessionId: string | undefined): number[] {
  const units = tableOf(tabId)?.units.filter((entry) => entry.sessionId === sessionId) ?? [];
  return units.flatMap((unit) =>
    unit.nodes
      .filter((node) => text(node.role?.value) === IFRAME_ROLE && isNumber(node.backendDOMNodeId))
      .map((node) => node.backendDOMNodeId!),
  );
}

// The page place of nodes. The owner of each frame is the `Iframe` node of the stored
// tree of its parent session whose DOM.describeNode gives the id of the frame (the CDP
// docs, from general knowledge for a frame from another site). An owner stays for the
// act, and its box is read again at each place, because a scroll moves the frames.
export class Placer {
  private readonly owners = new Map<string, number>();

  constructor(
    private readonly session: CdpSession,
    private readonly tabId: number,
    readonly view: Viewport,
  ) {}

  private async ownerOf(parent: string | undefined, frameId: string): Promise<number> {
    const kept = this.owners.get(frameId);
    if (kept !== undefined) return kept;
    for (const backendNodeId of iframesIn(this.tabId, parent)) {
      // Another <iframe> of the stored tree can have left the page.
      const described = await describeIfThere(this.session, this.tabId, { sessionId: parent, backendNodeId });
      if (described === undefined || text(described.frameId) !== frameId) continue;
      this.owners.set(frameId, backendNodeId);
      return backendNodeId;
    }
    throw new ToolError(staleSessionError()); // The frame of the ref is not on the page.
  }

  // The offset and the visible area of a session, or null when a frame above it has no
  // box. A frame session that the tab no longer has gives stale_ref.
  private async frame(sessionId: string | undefined, depth = 0): Promise<{ offset: Point; area: Rect } | null> {
    if (sessionId === undefined) return { offset: ORIGIN, area: viewRect(this.view) };
    const frame = frameSession(this.tabId, sessionId);
    if (frame === undefined || depth >= MAX_FRAME_DEPTH) throw new ToolError(staleSessionError());
    const parent = await this.frame(frame.parent, depth + 1);
    if (parent === null) return null;
    const owner = await this.ownerOf(frame.parent, frame.frameId);
    const model = await boxModelOf(this.session, this.tabId, { sessionId: frame.parent, backendNodeId: owner });
    if (model === null) return null;
    const { content } = model;
    const offset = { x: parent.offset.x + content.x, y: parent.offset.y + content.y };
    const area = intersect(parent.area, { ...offset, width: content.width, height: content.height });
    return { offset, area };
  }

  // The place of a node, or null when it or a frame above it has no box.
  async place(node: NodeRef): Promise<Place | null> {
    const box = await boxOf(this.session, this.tabId, node);
    if (box === null) return null;
    const frame = await this.frame(node.sessionId);
    if (frame === null) return null;
    const center = centerOf(box);
    return { center: { x: frame.offset.x + center.x, y: frame.offset.y + center.y }, area: frame.area };
  }
}

// One wheel step: at the point of the visible area nearest the center, by the distance
// from the center of that area, at most one viewport on each axis. An axis that is in
// view does not scroll. A frame that is out of view scrolls the top page first.
function wheelStep(place: Place, view: Viewport): { at: Point; deltaX: number; deltaY: number } {
  const open = place.area.width > 0 && place.area.height > 0;
  const area = open ? place.area : viewRect(view);
  const delta = (center: number, start: number, size: number, cap: number): number =>
    center >= start && center < start + size ? 0 : Math.round(clamp(center - (start + size / 2), -cap, cap));
  return {
    at: {
      x: clamp(place.center.x, area.x, area.x + area.width - 1),
      y: clamp(place.center.y, area.y, area.y + area.height - 1),
    },
    deltaX: delta(place.center.x, area.x, area.width, view.width),
    deltaY: delta(place.center.y, area.y, area.height, view.height),
  };
}

// Spec 18, items 8.2 and 8.3: wheel steps toward a node whose center is out of view,
// with its place after each step, then DOM.scrollIntoViewIfNeeded after WHEEL_STEPS.
// `place` is absent when the node has no box, which sends no input, or when its center
// is still out of view. `fallback` is true when the fallback ran, and `moved` when any
// scroll went out.
export async function scrollIntoView(
  session: CdpSession,
  tabId: number,
  node: NodeRef,
  placer: Placer,
): Promise<{ place?: Place; fallback: boolean; moved: boolean }> {
  let place = await placer.place(node);
  if (place === null) return { fallback: false, moved: false };
  let step = 0;
  for (; !inView(place); step++) {
    if (step === WHEEL_STEPS) {
      return { place: await placeAfterFallback(session, tabId, node, placer), fallback: true, moved: true };
    }
    const { at, deltaX, deltaY } = wheelStep(place, placer.view);
    await wheelAt(session, tabId, at, deltaX, deltaY);
    await sleep(WHEEL_PAUSE_MS);
    place = await placer.place(node);
    if (place === null) return { fallback: false, moved: true };
  }
  return { place, fallback: false, moved: step > 0 };
}

// The cover of `covered`: the role and the name from the stored tree, else the node
// name, for a node that came after the last read (spec 17.3, Failure page). The name passes
// through the mask of each reader of the tree, so a node in a masked field reads `***` (spec
// 17.4, Secrets, item 19 (2); #305).
async function coverOf(tabId: number, hit: NodeRef, described: DomNode): Promise<PageCover> {
  const found = nodeOf(tabId, hit.sessionId, hit.backendNodeId);
  if (found === undefined) return { role: text(described.nodeName).toLowerCase(), name: "" };
  const { role, name, fields } = found;
  // A node in no text field shows its name for any mask, so only one in a field reads the mask.
  if (fields === undefined) return { role, name };
  return { role, name: shownName({ name, sessionId: hit.sessionId, fields }, await readMask(tabId)) };
}

// D10: the hit node is the target, a node of its flat tree, or a <label> of it (by
// `for`, or by holding it). The flat tree (the composed tree of the DOM spec, #164) is
// the subtree of the target, and each node that a <slot> there holds with its subtree,
// through a <slot> that a slot holds. The subtree of the target is read once for the
// hit test, and each slotted element once. A host of target text (#458) and a date or
// time INPUT that holds the target in its user agent shadow tree (#466) are no cover either.
class Reach {
  private subtree?: { root: DomNode; ids: Set<number>; slotted: DomNode[] };
  private flat?: { ids: Set<number>; texts: Set<number> };

  constructor(
    private readonly session: CdpSession,
    private readonly tabId: number,
    readonly target: NodeRef,
  ) {}

  private async targetTree(): Promise<{ root: DomNode; ids: Set<number>; slotted: DomNode[] }> {
    if (this.subtree === undefined) {
      const root = await describe(this.session, this.tabId, this.target, true);
      this.subtree = { root, ...scan(root) };
    }
    return this.subtree;
  }

  // `texts` are the text nodes that a <slot> of the flat tree holds. A target with no
  // slot sends no other command. A slotted node that left the page is not in it.
  private async flatTree(): Promise<{ ids: Set<number>; texts: Set<number> }> {
    if (this.flat !== undefined) return this.flat;
    const { ids: own, slotted: first } = await this.targetTree();
    const ids = first.length === 0 ? own : new Set(own);
    const texts = new Set<number>();
    for (let slotted = first; slotted.length > 0; ) {
      const elements: number[] = [];
      for (const node of slotted) {
        const { backendNodeId } = node;
        if (!isNumber(backendNodeId) || ids.has(backendNodeId)) continue;
        ids.add(backendNodeId);
        if (isText(node)) texts.add(backendNodeId);
        else elements.push(backendNodeId);
      }
      const subtrees = await Promise.all(
        elements.map((backendNodeId) => describeIfThere(this.session, this.tabId, { ...this.target, backendNodeId }, true)),
      );
      slotted = [];
      for (const subtree of subtrees) {
        if (subtree === undefined) continue;
        const found = scan(subtree);
        for (const id of found.ids) ids.add(id);
        slotted.push(...found.slotted);
      }
    }
    this.flat = { ids, texts };
    return this.flat;
  }

  async under(hit: NodeRef): Promise<boolean> {
    if (hit.backendNodeId === this.target.backendNodeId) return true;
    return (await this.flatTree()).ids.has(hit.backendNodeId);
  }

  async labels(hit: NodeRef, described: DomNode): Promise<boolean> {
    if (text(described.nodeName).toUpperCase() !== "LABEL") return false;
    const id = attributeOf((await this.targetTree()).root, "id");
    if (id !== undefined && id !== "" && attributeOf(described, "for") === id) return true;
    const label = await describe(this.session, this.tabId, hit, true);
    return descendants(label).has(this.target.backendNodeId);
  }

  // A host whose text nodes a <slot> of the flat tree holds, each of them:
  // DOM.getNodeForLocation gives the parent of a hit text node (Chromium
  // `inspector_dom_agent.cc`, from general knowledge), and the parent of a slotted text
  // node is its host, as for the slot button of m2/shadow.html (the I3 record). A text
  // node that a <slot> outside the target holds can be the hit too, as in a cover of
  // the same shadow root, so a host with one is a cover. The children of the hit come
  // with its DOM.describeNode at depth 1 (describeWithChildren), with no text node of
  // white space only.
  // A target text node (a StaticText ref) is in its own flat tree, so a hit on its parent
  // takes it too (#458). The parent of a target text with no shadow root is taken when it
  // holds other text nodes, because a mouse event of any of them goes to that parent, as
  // one of the target does. A host keeps the rule above, because its text nodes can be in
  // different slots.
  async hostsText(described: DomNode): Promise<boolean> {
    const own = childrenOf(described).filter(isText);
    if (own.length === 0) return false;
    const target = this.target.backendNodeId;
    const holdsTarget = own.some(({ backendNodeId }) => backendNodeId === target);
    if (holdsTarget && nodesIn(described.shadowRoots).length === 0) return true;
    const { texts } = await this.flatTree();
    return own.every(({ backendNodeId }) => backendNodeId === target || (isNumber(backendNodeId) && texts.has(backendNodeId)));
  }

  // A date or time INPUT whose user agent shadow tree holds the target, as the month
  // spinbutton of a date field (#466). DOM.getNodeForLocation with no
  // includeUserAgentShadowDOM gives the host of a hit in a user agent shadow tree
  // (Chromium `inspector_dom_agent.cc`, from general knowledge), so a click at the center
  // of a part hits the INPUT. The user agent root comes with the DOM.describeNode at depth 1
  // of the hit, and the part with the subtree of the hit through its shadow roots (verified
  // live 2026-12-04, the row D2-date-part; spec 17.3, Click, record item 16). Only such a hit
  // sends one more DOM.describeNode. Another INPUT, an open shadow root, and a date INPUT
  // whose tree does not hold the target stay covers. The button "Show date picker" is in the
  // same tree, so its ref is reached too.
  async hostsPart(hit: NodeRef, described: DomNode): Promise<boolean> {
    if (text(described.nodeName).toUpperCase() !== "INPUT") return false;
    if (!attributesOf(described, "type").some((type) => DATE_TIME_TYPES.has(type.toLowerCase()))) return false;
    if (userAgentRoots(described).length === 0) return false;
    const host = await describe(this.session, this.tabId, hit, true);
    return userAgentRoots(host).some((root) => descendants(root).has(this.target.backendNodeId));
  }
}

// The node at a page point (D10, D11, and the I3 and I4 records). A hit on the owner of
// an out-of-process frame repeats the hit test in that frame session, at the point in
// the frame. With a target, the walk ends at the target when Reach takes the hit, in
// the session of the target (under, then labels, hostsText, and hostsPart on the hit at
// depth 1), and any other node gives `covered` with the cover in the failure page, before
// any input. With no target, it gives the node at the point, with the frame that
// DOM.getNodeForLocation names for it. `view` is the top viewport, read when absent.
export async function hitTest(
  session: CdpSession,
  tabId: number,
  page: Point,
  target?: NodeRef,
  view?: Viewport,
): Promise<HitNode> {
  const reach = target === undefined ? undefined : new Reach(session, tabId, target);
  let sessionId: string | undefined;
  let local = page;
  let viewport = view ?? (await viewportOf(session, tabId));
  for (let depth = 0; ; depth++) {
    const { backendNodeId, frameId: hitFrame } = await session.send<{ backendNodeId?: unknown; frameId?: unknown }>(
      tabId,
      "DOM.getNodeForLocation",
      hitPoint(local, viewport),
      sessionId,
    );
    if (!isNumber(backendNodeId)) throw noHit();
    const hit: NodeRef = sessionId === undefined ? { backendNodeId } : { sessionId, backendNodeId };
    const home = reach !== undefined && reach.target.sessionId === sessionId;
    if (home && (await reach.under(hit))) return reach.target;
    const described = await describeWithChildren(session, tabId, hit);
    if (home && ((await reach.labels(hit, described)) || (await reach.hostsText(described)) || (await reach.hostsPart(hit, described)))) {
      return reach.target;
    }
    const frameId = text(described.frameId);
    const child = frameId === "" ? undefined : sessionOfFrame(tabId, frameId);
    const owner = child === undefined || depth >= MAX_FRAME_DEPTH ? null : await boxModelOf(session, tabId, hit);
    if (child === undefined || owner === null) {
      const named = text(hitFrame);
      if (reach === undefined) return named === "" ? hit : { ...hit, frameId: named };
      throw new ToolError(coveredError(), undefined, { untrusted: true, cover: await coverOf(tabId, hit, described) });
    }
    local = { x: local.x - owner.content.x, y: local.y - owner.content.y };
    sessionId = child;
    viewport = await viewportOf(session, tabId, sessionId);
  }
}

// The center of a place is in its visible area.
function inView(place: Place): boolean {
  return inside(place.center, place.area);
}

// The not-visible bad_args of a ref for a Chrome text of an empty box or of no node at a
// point, from any step of `work` (spec 17.3, Click, record item 10).
async function visible<T>(ref: string, work: () => Promise<T>): Promise<T> {
  try {
    return await work();
  } catch (thrown) {
    if (thrown instanceof ToolError && isNotVisible(thrown.error)) throw new ToolError(notVisibleError(ref));
    throw thrown;
  }
}

function scrollFallback(session: CdpSession, tabId: number, node: NodeRef): Promise<unknown> {
  return session.send(tabId, "DOM.scrollIntoViewIfNeeded", { backendNodeId: node.backendNodeId }, node.sessionId);
}

// DOM.scrollIntoViewIfNeeded, then the place of the node WHEEL_PAUSE_MS later, as after
// a wheel step, so that a scroll that Chrome makes later, as of the page above an
// out-of-process frame, shows in the box (spec 17.3, Click, record item 13, from
// reasoning). Undefined when the node has no box or its center is still out of view.
async function placeAfterFallback(
  session: CdpSession,
  tabId: number,
  node: NodeRef,
  placer: Placer,
): Promise<Place | undefined> {
  await scrollFallback(session, tabId, node);
  await sleep(WHEEL_PAUSE_MS);
  const place = await placer.place(node);
  return place !== null && inView(place) ? place : undefined;
}

// A ref target after its scroll into view. `fallback` is true when
// DOM.scrollIntoViewIfNeeded ran after the wheel steps.
interface Shown {
  place: Place;
  placer: Placer;
  moved: boolean;
  fallback: boolean;
}

// The box of a ref target and its scroll into view: an empty box sends no input, and a
// center out of view after the scroll gives the not-visible bad_args (D44). With no
// `scroll`, a center out of view gives `outOfView` at once, and an empty box the
// not-visible bad_args.
async function showRef(
  session: CdpSession,
  tabId: number,
  ref: string,
  node: NodeRef,
  { scroll = true, outOfView = notVisibleError(ref) }: AimOptions,
): Promise<Shown> {
  const placer = new Placer(session, tabId, await viewportOf(session, tabId));
  if (!scroll) {
    const place = await placer.place(node);
    if (place === null) throw new ToolError(notVisibleError(ref));
    if (!inView(place)) throw new ToolError(outOfView);
    return { place, placer, moved: false, fallback: false };
  }
  const { place, moved, fallback } = await scrollIntoView(session, tabId, node, placer);
  if (place === undefined) throw new ToolError(notVisibleError(ref));
  return { place, placer, moved, fallback };
}

// The hit test of the center of a shown ref, with the viewport read before, or none
// after a scroll. It gives the `covered` error of a hit on another node, or undefined
// when the hit test reaches the node.
async function hitShown(session: CdpSession, tabId: number, node: NodeRef, shown: Shown): Promise<ToolError | undefined> {
  try {
    await hitTest(session, tabId, shown.place.center, node, shown.moved ? undefined : shown.placer.view);
    return undefined;
  } catch (thrown) {
    if (thrown instanceof ToolError && thrown.error.code === "covered") return thrown;
    throw thrown;
  }
}

// With `scroll` false, a ref gets no scroll, and a center out of view gives `outOfView`.
export interface AimOptions {
  scroll?: boolean;
  outOfView?: ProtocolError;
}

// A ref target of a mouse action: the box, the scroll into view, the checks of D44, and
// the hit test (spec 17.3, Click, record items 7 and 13). The visible area is not cut by
// a scroll box, so the center of a node that a scroll box clips can be in the viewport
// with another node there, as #box-end of m2/offscreen.html. The commands of the click
// row cannot show a scroll box, so a hit on another node runs DOM.scrollIntoViewIfNeeded
// once, which scrolls each box that clips the node (from general knowledge, not tested
// live), unless it ran after the wheel steps or the ref gets no scroll. Then the checks
// of D44 and the hit test run again: a node under a real cover does not move, and gives
// `covered` again. It gives the page point of the input, and whether a scroll went out.
export function aimRef(
  session: CdpSession,
  tabId: number,
  ref: string,
  node: NodeRef,
  options: AimOptions = {},
): Promise<{ at: Point; moved: boolean }> {
  return visible(ref, async () => {
    const shown = await showRef(session, tabId, ref, node, options);
    const covered = await hitShown(session, tabId, node, shown);
    if (covered === undefined) return { at: shown.place.center, moved: shown.moved };
    if (shown.fallback || options.scroll === false) throw covered;
    const place = await placeAfterFallback(session, tabId, node, shown.placer);
    if (place === undefined) throw new ToolError(notVisibleError(ref));
    await hitTest(session, tabId, place.center, node);
    return { at: place.center, moved: true };
  });
}

// scroll with a ref (spec 18, items 8.2 and 8.3): the box, the scroll, and the
// scroll-box rule of aimRef. A scroll does not act on the node, so a node under a cover
// is not aimed again, and the result is ok. True when DOM.scrollIntoViewIfNeeded ran.
export function scrollRef(session: CdpSession, tabId: number, ref: string, node: NodeRef): Promise<boolean> {
  return visible(ref, async () => {
    const shown = await showRef(session, tabId, ref, node, {});
    if (shown.fallback) return true;
    if ((await hitShown(session, tabId, node, shown)) === undefined) return false;
    await scrollFallback(session, tabId, node);
    return true;
  });
}

// A point target in CSS pixels of the viewport: the viewport check, then the node at
// the point through its frames, for the checks of its frames. `view` is the top viewport,
// read when absent.
export async function aimPoint(session: CdpSession, tabId: number, point: Point, view?: Viewport): Promise<HitNode> {
  view ??= await viewportOf(session, tabId);
  if (!inside(point, viewRect(view))) throw new ToolError(outsideViewportError(view));
  try {
    return await hitTest(session, tabId, point, undefined, view);
  } catch (thrown) {
    if (thrown instanceof ToolError && isNotVisible(thrown.error)) throw new ToolError(outsideViewportError(view));
    throw thrown;
  }
}
