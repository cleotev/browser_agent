// The one tree reader (spec 17.3, Refs, Frames, and Results). read_page, find, and the
// quiet wait read the AX tree here, and act resolves its refs here. A ref is a scope
// (the frame session and the loader id of its document) and a backend node id, as a
// Puppeteer handle is, and a check of the scope fails with stale_ref, never with
// another node. The table lives on the state of the link, so resetTab drops it.

import type { CdpSession } from "./cdp.js";
import { detachedError, staleRefError, staleSessionError } from "./cdp_errors.js";
import { advance, runHook, text, ToolError } from "./dispatch.js";
import type { ItemState } from "./proto.js";
import { ITEM_STATES } from "./proto.js";
import type { TabState } from "./tab_state.js";
import { keepTree, loaderIn, stateOf } from "./tab_state.js";

export { staleRefError };

export const TREE_METHOD = "Accessibility.getFullAXTree";
export const REF_LIMIT = 999_999; // The ref pattern of the schema: ^e[1-9][0-9]{0,5}$.
const VALUE_LIMIT = 200; // Code points (spec 17.3, Results, item 1).
const CANVAS_ITEMS = 5; // A canvas page has fewer interactive items (D31).

// The roles of filter interactive (spec 17.3, Refs, item 6, D43). `Date` is in the
// Chrome 156 capture of test/fixtures/ax_contenteditable.json. `DateTime`, `InputTime`,
// and `ColorWell` are from general knowledge, unverified, and #C8 checks them in G1.
const INTERACTIVE = new Set<string>([
  "button",
  "link",
  "textbox",
  "searchbox",
  "checkbox",
  "radio",
  "switch",
  "combobox",
  "listbox",
  "option",
  "slider",
  "spinbutton",
  "menuitem",
  "menuitemcheckbox",
  "menuitemradio",
  "tab",
  "treeitem",
  "heading",
  "Date",
  "DateTime",
  "InputTime",
  "ColorWell",
]);

// The roles whose `value` is the item value (spec 17.3, Results, item 1).
const VALUE_ROLES = new Set<string>(["textbox", "searchbox", "combobox", "spinbutton", "slider"]);

export type Filter = "interactive" | "all";

// The read-back mask of a tab (spec 17.4, Secrets, items 10 to 12; A9), which secrets.ts builds
// from tab_safety for each reader of the tree. `node` names a masked node by its session and its
// backend node id. `all` masks each text field of the tab, after a history move (plan R7 (4)).
// A masked node shows MASK in place of its value, and each node under it shows MASK in place of
// its name, because the text inside a field is the name of a text node under the field.
export interface ReadMask {
  node(sessionId: string | undefined, backendNodeId: number): boolean;
  all: boolean;
}

export const NO_MASK: ReadMask = { node: () => false, all: false };
export const MASK = "***";

// One read of Accessibility.getFullAXTree: the top session with no fields, a frame
// session, or a same-process frame (#164), which has a `frameId` that is not the root
// of its session and reads with the `frameId` parameter in that session.
export interface ReadUnit {
  sessionId?: string;
  frameId?: string;
}

export interface AXValue {
  type?: string;
  value?: unknown;
}

// `fields` is no part of the protocol: only a node of a stored unit (slim) has it, for the mask
// of a name that is no row (#305).
export interface AXNode {
  nodeId: string;
  ignored?: boolean;
  role?: AXValue;
  name?: AXValue;
  value?: AXValue;
  properties?: unknown;
  parentId?: string;
  childIds?: string[];
  backendDOMNodeId?: number;
  fields?: readonly number[];
}

// `frame` is the "fN" tag of a frame unit, and `loaderId` the loader id of its document
// before its read.
export interface UnitTree extends ReadUnit {
  frame?: string;
  loaderId?: string;
  nodes: readonly AXNode[];
}

// One kept node. `interactive`, `url`, and `fields` stay in the extension: `url` is for the
// link_click match of #137, and `fields` holds the backend node ids of the text fields above
// the node in its unit, nearest last, for the mask (#259).
export interface Row {
  ref: string;
  role: string;
  name: string;
  interactive: boolean;
  backendNodeId: number;
  sessionId?: string;
  frameId?: string;
  frame?: string;
  loaderId?: string;
  state: readonly ItemState[];
  value?: string;
  url?: string;
  fields?: readonly number[];
}

// The nodes of one read, before the walk, with their count and hash. The quiet wait
// compares only these, so it walks only the read that it stores.
export interface NodesRead {
  state: TabState | undefined; // The link that the read belongs to.
  events: number; // The frame event count before the read.
  url: string;
  count: number;
  hash: number; // hashOf of the units: the roles, names, values, and states (#521).
  units: readonly UnitTree[];
}

export interface TreeRead extends NodesRead {
  kept: readonly Omit<Row, "ref">[];
  canvas: boolean;
}

// The stored tree. Its units keep only what nodeOf reads.
export interface RefTable extends Omit<TreeRead, "state" | "kept"> {
  generation: number;
  rows: readonly Row[];
  byRef: ReadonlyMap<string, Row>;
}

export interface PageItem {
  ref: string;
  role: string;
  name: string;
  value?: string;
  state?: ItemState[];
  frame?: string;
}

export interface PageMatch {
  ref: string;
  role: string;
  name: string;
  frame?: string;
}

export type RefTarget = Omit<Row, "interactive" | "loaderId" | "value" | "url" | "fields">;

// For each tab while the worker runs: the last generation, the last ref number, and
// the frame tags. A reset keeps them, so an old ref or cursor never matches a later
// table and a frame keeps its tag while it exists, and a tab close drops them (spec
// 17.3, Refs, items 5 and record item 8).
const generations = new Map<number, number>();
const lastRefs = new Map<number, number>();
const frameTags = new Map<number, Map<string, string>>();
const storedHooks: ((tabId: number, table: RefTable) => void | Promise<void>)[] = [];

// The value of a property, by name. `properties` is optional in the protocol, and a
// list of another type counts as none.
function propertyOf(node: AXNode, name: string): unknown {
  const { properties } = node;
  if (!Array.isArray(properties)) return undefined;
  return properties.find((property) => property?.name === name)?.value?.value;
}

// `true` and "true" only, so `checked: "mixed"` is no state.
export function hasState(node: AXNode, state: ItemState): boolean {
  const value = propertyOf(node, state);
  return value === true || value === "true";
}

// wait_for reads the state of one node of a read with it.
export function statesOf(node: AXNode): ItemState[] {
  return ITEM_STATES.filter((state) => hasState(node, state));
}

// Only a field role has a value. A spinbutton gives a number.
function fieldValue(node: AXNode, role: string): string {
  if (!VALUE_ROLES.has(role)) return "";
  const value = node.value?.value;
  if (typeof value === "string") return value;
  return typeof value === "number" && Number.isFinite(value) ? String(value) : "";
}

function rootOf(nodes: readonly AXNode[]): AXNode | undefined {
  return nodes.find((node) => node.parentId === undefined);
}

// The name and the value of the nearest ancestor that has one.
interface Carrier {
  name: string;
  value: string;
}

// A native text field keeps its content in StaticText children (checked 2026-11-04).
// `spinbutton` is here because `<input type=number>` is a text control (from source,
// not tested live). `isEditable` does not replace this list, because G2 measured no
// `editable` on `<select>` (2026-11-05). A Date is not a field and has no `editable`,
// and it gives only its two `/` separators as text (checked 2026-11-06).
const FIELD_ROLES = new Set<unknown>(["textbox", "searchbox", "combobox", "spinbutton"]);
// Chrome sends `editable` as `richtext` on a contenteditable, and as `plaintext` on a text
// control and on `contenteditable="plaintext-only"` (checked 2026-11-06). A read-only node
// has no entry. This lists the values that mean "not editable" and not the tokens, so a
// new token counts as editable and cannot leak.
const NOT_EDITABLE = new Set<unknown>([false, "false"]);

// The parts of a node that the field rule reads.
type FieldNode = { role?: { value?: unknown }; properties?: unknown };

// A node with no `properties` is not editable, because the protocol makes the list
// optional. A list of another type counts as editable, because nothing shows what it holds.
// A malformed entry is ignored, so a real entry after it still counts.
function isEditable({ properties }: FieldNode): boolean {
  if (properties === undefined) return false;
  if (!Array.isArray(properties)) return true;
  return properties.some((property) => property?.name === "editable" && !NOT_EDITABLE.has(property.value?.value));
}

// A node that can hold typed text: a native text field, or a node of an editable region, such
// as a contenteditable <div>, which Chrome gives the role `generic` (the Chrome 156 capture in
// test/fixtures/ax_contenteditable.json). The read-back mask reads `***` for the names under a
// masked one (#259). This is the rule by which page_text skips a field, and tools/pageText.ts
// keeps its own copy of FIELD_ROLES, NOT_EDITABLE, and isEditable, because the G2 prelude of
// test/investigate/README.md pins the text of that walk (TestInvestigateSnippetWalk).
export function isTextField(node: FieldNode): boolean {
  return FIELD_ROLES.has(node.role?.value) || isEditable(node);
}

// A role whose row shows the value of the field (the empty rule of a masked node, #259).
export function holdsValue(role: string): boolean {
  return VALUE_ROLES.has(role);
}

// The text fields above each node of a unit, nearest last, by its parent ids: the rule of the
// `fields` of a row (walk), for a node that is no row, as the cover of `covered` or the target of
// a prompt (#305). The root of a unit is no field, so a page in design mode is not all under one,
// and a malformed tree with a parent loop ends at the loop. The list that the children of a node
// take is kept, so each node of the unit costs one step.
export function fieldsOf(nodes: readonly AXNode[]): (node: AXNode) => readonly number[] {
  const byId = new Map(nodes.map((node) => [node.nodeId, node]));
  const below = new Map<string, readonly number[]>();
  // The list of the children of a node: the list of the node, with the node when it is a field.
  // Most asks find the list of the parent known, so they allocate nothing.
  const listBelow = (node: AXNode): readonly number[] => {
    const listed = below.get(node.nodeId);
    if (listed !== undefined) return listed;
    // The node and its parents up to the first with a known list, or up to the root.
    const chain: AXNode[] = [];
    const seen = new Set<string>();
    let list: readonly number[] = [];
    for (let at: AXNode | undefined = node; at !== undefined && !seen.has(at.nodeId); at = byId.get(at.parentId ?? "")) {
      const known = below.get(at.nodeId);
      if (known !== undefined) {
        list = known;
        break;
      }
      seen.add(at.nodeId);
      chain.push(at);
    }
    for (const at of chain.reverse()) {
      const backend = at.backendDOMNodeId;
      if (at.parentId !== undefined && typeof backend === "number" && isTextField(at)) list = [...list, backend];
      below.set(at.nodeId, list);
    }
    return list;
  };
  return (node) => {
    const parent = byId.get(node.parentId ?? "");
    return parent === undefined ? [] : listBelow(parent);
  };
}

function isKept(node: AXNode, role: string, name: string, carrier: Carrier | undefined): boolean {
  if (node.ignored || typeof node.backendDOMNodeId !== "number") return false;
  if (INTERACTIVE.has(role)) return true;
  const own = name.trim();
  if (own === "") return false;
  return carrier === undefined || !(carrier.name.includes(own) || carrier.value.includes(own));
}

// The kept rule of spec 17.3, Refs, record item 7 is `isKept` and `carries`: Chrome
// copies the text of a button, a link, or a heading into its name, so that text is
// left out. The walk is the one of page_text: `nodes` is not in page order, so the
// child ids give it, on an explicit stack, into ignored nodes and past missing
// children. `seen` keeps a malformed tree from looping. It stops at the cap. Each entry
// carries the text fields above it (`fields`), which a child shares until a field adds itself.
function walk(unit: UnitTree, kept: Omit<Row, "ref">[]): void {
  const { nodes, ...place } = unit; // A unit has no key with an undefined value.
  const root = rootOf(nodes);
  if (root === undefined) return;
  const byId = new Map(nodes.map((node) => [node.nodeId, node]));
  const seen = new Set<string>();
  const stack: { node: AXNode; carrier?: Carrier; fields: readonly number[] }[] = [{ node: root, fields: [] }];
  for (let entry = stack.pop(); entry !== undefined && kept.length < REF_LIMIT; entry = stack.pop()) {
    const { node, carrier, fields } = entry;
    if (seen.has(node.nodeId)) continue;
    seen.add(node.nodeId);
    const role = text(node.role?.value);
    const name = text(node.name?.value);
    const value = fieldValue(node, role);
    const isRoot = node === root;
    if (!isRoot && isKept(node, role, name, carrier)) {
      const url = propertyOf(node, "url");
      kept.push({
        role,
        name,
        interactive: INTERACTIVE.has(role),
        backendNodeId: node.backendDOMNodeId!,
        ...place,
        state: statesOf(node),
        ...(value === "" ? {} : { value: cutValue(value) }),
        ...(typeof url === "string" ? { url } : {}),
        ...(fields.length === 0 ? {} : { fields }),
      });
    }
    const carries = !isRoot && !node.ignored && (name.trim() !== "" || value !== "");
    const next = carries ? { name, value } : carrier;
    const backend = node.backendDOMNodeId;
    const below = !isRoot && typeof backend === "number" && isTextField(node) ? [...fields, backend] : fields;
    const childIds = node.childIds ?? [];
    for (let index = childIds.length - 1; index >= 0; index--) {
      const child = byId.get(childIds[index]);
      if (child !== undefined) stack.push({ node: child, carrier: next, fields: below });
    }
  }
}

// A session reads its own root with no parameters (I3), and a same-process frame reads
// with its `frameId` in the session of its process (#164), with no `enable`, as for
// page_text (spec 18.1). A reply with no `nodes` list is empty. The target reader of #256
// reads the names of a late node here, so this module stays the one sender of TREE_METHOD.
export async function nodesOf(
  session: CdpSession,
  tabId: number,
  sessionId?: string,
  params?: { frameId: string },
): Promise<readonly AXNode[]> {
  const { nodes } = await session.send<{ nodes?: unknown }>(tabId, TREE_METHOD, params, sessionId);
  return Array.isArray(nodes) ? nodes : [];
}

// A frame that a read covers besides the top document. `local` marks a same-process
// frame, which reads with its `frameId`.
interface FrameOfTab extends ReadUnit {
  frameId: string;
  local: boolean;
}

// The frames of a read besides the top document: each frame session, then each
// same-process frame (#164). That is a frame of the frame map with a parent that is not
// the root of a frame session, so a frame session wins when both name a frame. The
// frames of a frame session leave the map with it (cdp.ts). Page.frameNavigated puts a
// frame in the map, so a frame with no navigation since the attach of its session is
// not read, a known limit (spec 17.3, Frames, record of #164).
function framesOf(state: TabState): FrameOfTab[] {
  const roots = new Set([...state.sessions.values()].map(({ frameId }) => frameId));
  const frames: FrameOfTab[] = [...state.sessions].map(([sessionId, { frameId }]) => ({ sessionId, frameId, local: false }));
  for (const [frameId, { parentId, sessionId }] of state.frames) {
    if (parentId === undefined || roots.has(frameId)) continue;
    frames.push({ ...(sessionId === undefined ? {} : { sessionId }), frameId, local: true });
  }
  return frames;
}

type PlannedFrame = FrameOfTab & { frame: string; loaderId?: string };

// The frames, each with its tag and its loader id before the read. A new frame takes
// the next tag. Insertion order is first sight, and the sort by tag matters for a
// frame that moved to a new session and for a same-process frame seen before a frame
// session.
function frameUnits(tabId: number, state: TabState): PlannedFrame[] {
  const tags = frameTags.get(tabId) ?? new Map<string, string>();
  frameTags.set(tabId, tags);
  const planned = framesOf(state).map((place) => {
    let frame = tags.get(place.frameId);
    if (frame === undefined) {
      frame = `f${tags.size + 1}`;
      tags.set(place.frameId, frame);
    }
    const loaderId = loaderIn(state, place.frameId);
    return { ...place, frame, ...(loaderId === undefined ? {} : { loaderId }) };
  });
  const tagNumber = ({ frame }: PlannedFrame): number => Number(frame.slice(1));
  return planned.sort((a, b) => tagNumber(a) - tagNumber(b));
}

// A frame session that is gone at its read is left out: the send gives stale_ref for
// it, also when the frame goes during the command (spec 17.3, Reset). A same-process
// frame is left out also when Chrome refuses its read (cdp_error), because the frame
// map can hold a frame that left the page or its process meanwhile, and that must not
// fail the read. Chrome's text for it ("Frame with the given frameId is not found.") is
// from general knowledge, not tested live, so no row of cdp_errors.ts maps it. A detach
// of the whole tab still fails the call, through the top read or the fence of
// commitTree. Any other failure fails the call.
async function readFrame(
  session: CdpSession,
  tabId: number,
  { local, ...unit }: PlannedFrame,
): Promise<UnitTree | undefined> {
  try {
    return { ...unit, nodes: await nodesOf(session, tabId, unit.sessionId, local ? { frameId: unit.frameId } : undefined) };
  } catch (thrown) {
    const code = thrown instanceof ToolError ? thrown.error.code : undefined;
    if (code === "stale_ref" || (local && frameRefused(thrown))) return undefined;
    throw thrown;
  }
}

// Chrome refused the tree read of a same-process frame (cdp_error), which a read leaves out
// (readFrame). The target reader of #256 then reads no names in that frame.
export function frameRefused(thrown: unknown): boolean {
  return thrown instanceof ToolError && thrown.error.code === "cdp_error";
}

function readFrames(session: CdpSession, tabId: number, state: TabState): Promise<(UnitTree | undefined)[]> {
  return Promise.all(frameUnits(tabId, state).map((frame) => readFrame(session, tabId, frame)));
}

// The states of the hash: each state of ITEM_STATES but `focused`, because a click moves the
// focus and the tree shows it (spec 17.3, Quiet wait, decision of 2026-12-04).
const HASH_STATES = ITEM_STATES.filter((state) => state !== "focused");
const FNV_OFFSET = 0x811c9dc5;
const FNV_PRIME = 0x01000193;

// A field of a node as text for the hash: a string as is, a finite number or a boolean in its
// String form, and else "".
function hashText(value: unknown): string {
  if (typeof value === "string") return value;
  return typeof value === "boolean" || (typeof value === "number" && Number.isFinite(value)) ? String(value) : "";
}

// One unit into a 32-bit FNV-1a hash.
function mix(hash: number, unit: number): number {
  return Math.imul(hash ^ unit, FNV_PRIME);
}

// The code units of a text and then a 0 unit, so "ab" + "c" and "a" + "bc" differ.
function mixText(hash: number, value: unknown): number {
  const part = hashText(value);
  for (let index = 0; index < part.length; index++) hash = mix(hash, part.charCodeAt(index));
  return mix(hash, 0);
}

// One bit for each state of HASH_STATES that the node has.
function stateBits(node: AXNode): number {
  let bits = 0;
  for (let index = 0; index < HASH_STATES.length; index++) if (hasState(node, HASH_STATES[index])) bits |= 1 << index;
  return bits;
}

// The hash of a read (spec 17.3, Quiet wait, decision of 2026-12-04): a 32-bit FNV-1a over the
// role, the name, and the value of each node that is not ignored, in the order of the units and
// of each reply, and one unit with its state bits. It reads only the replies, so it sends
// nothing. The number stays in the memory of the worker, so no result or log has it.
function hashOf(units: readonly UnitTree[]): number {
  let hash = FNV_OFFSET;
  for (const { nodes } of units) {
    for (const node of nodes) {
      if (node.ignored) continue;
      hash = mixText(hash, node.role?.value);
      hash = mixText(hash, node.name?.value);
      hash = mixText(hash, node.value?.value);
      hash = mix(hash, stateBits(node));
    }
  }
  return hash >>> 0;
}

// One read of the top document, of every frame session, and of every same-process
// frame (spec 17.3, Refs, record item 10). With a link, all of them read at once. With
// none, the top read makes the link (as in screenshot), and the frames read after it.
// The frame event count, the top loader id, and with a link the frame loader ids are
// taken before the sends, so a navigation during the read leans toward stale_ref.
export async function readNodes(session: CdpSession, tabId: number): Promise<NodesRead> {
  const before = stateOf(tabId);
  const events = before?.frameEvents ?? 0;
  const topLoader = before === undefined ? undefined : loaderIn(before);
  const topRead = nodesOf(session, tabId);
  if (before === undefined) await topRead;
  const state = stateOf(tabId); // With a link, this is `before`, in the same turn.
  const frameReads: Promise<(UnitTree | undefined)[]> =
    state === undefined ? Promise.resolve([]) : readFrames(session, tabId, state);
  const [topNodes, reads] = await Promise.all([topRead, frameReads]);
  const top: UnitTree = { ...(topLoader === undefined ? {} : { loaderId: topLoader }), nodes: topNodes };
  const units = [top, ...reads.filter((unit) => unit !== undefined)];
  const topRoot = rootOf(topNodes);
  const url = topRoot === undefined ? undefined : propertyOf(topRoot, "url");
  return {
    state,
    events,
    url: typeof url === "string" ? url : "",
    count: units.reduce((sum, unit) => sum + unit.nodes.length, 0),
    hash: hashOf(units),
    units,
  };
}

// The walk of a read: its kept nodes and the canvas flag.
export function keptOf(read: NodesRead): TreeRead {
  const kept: Omit<Row, "ref">[] = [];
  for (const unit of read.units) walk(unit, kept);
  let interactive = 0;
  for (const row of kept) if (row.interactive) interactive++;
  // Most pages have 5 or more interactive items, so few reads scan for a canvas.
  const canvas =
    interactive < CANVAS_ITEMS &&
    read.units.some((unit) => unit.nodes.some((node) => !node.ignored && text(node.role?.value) === "Canvas"));
  return { ...read, kept, canvas };
}

export async function readTree(session: CdpSession, tabId: number): Promise<TreeRead> {
  return keptOf(await readNodes(session, tabId));
}

// The first ref number of a new numbering: the next free one, or 0 to start again at
// e1 when the numbering would pass e999999, a known limit (spec 17.3, Refs, record
// item 8).
export function refBase(last: number, count: number): number {
  return last + count > REF_LIMIT ? 0 : last;
}

function sameUnit(a: UnitTree, b: UnitTree): boolean {
  return a.sessionId === b.sessionId && a.frameId === b.frameId && a.loaderId === b.loaderId;
}

function sameNode(a: Omit<Row, "ref">, b: Omit<Row, "ref">): boolean {
  return a.sessionId === b.sessionId && a.frameId === b.frameId && a.backendNodeId === b.backendNodeId;
}

// The stored table when the generation stays (spec 17.3, Refs, record item 9): the
// same URL and node count, the same loader id for each document, and the same
// session, frame, and backend node id for each kept node, in order. Its refs then
// name the same nodes by construction.
function staying(old: RefTable | undefined, read: TreeRead): RefTable | undefined {
  if (old === undefined || old.url !== read.url || old.count !== read.count) return undefined;
  if (old.units.length !== read.units.length || old.rows.length !== read.kept.length) return undefined;
  const same =
    old.units.every((unit, index) => sameUnit(unit, read.units[index])) &&
    old.rows.every((row, index) => sameNode(row, read.kept[index]));
  return same ? old : undefined;
}

// A stored unit keeps only what nodeOf and the CAPTCHA check read, so a big page does not
// keep its whole AX reply alive for the life of the link. The check skips an ignored node,
// as the J9 record of #244 did (captcha_match.ts). A node under a text field keeps the list of
// fieldsOf, which the mask of a name reads (#305), because the unit keeps no parent ids.
function slim({ nodes, ...place }: UnitTree): UnitTree {
  const above = fieldsOf(nodes);
  const kept = nodes.flatMap((node) => {
    const { nodeId, backendDOMNodeId, role, name, ignored } = node;
    if (backendDOMNodeId === undefined) return [];
    const fields = above(node);
    return [{ nodeId, backendDOMNodeId, role, name, ...(ignored === true ? { ignored } : {}), ...(fields.length === 0 ? {} : { fields }) }];
  });
  return { ...place, nodes: kept };
}

// The read becomes the stored tree of its link, in the turn of the call, and only
// that link takes it (the fence of keepShot). A new generation numbers its rows from
// the next free number, so a ref number is used once for each tab while the worker
// runs. The counters move only after the write. `force` raises the generation also
// for the same tree, as the quiet wait does when the page changed (spec 17.3, Quiet
// wait). The calls that commit a tree run checkCaptcha (captcha.ts) before their answer:
// an act with page_changed, the load of a navigate or a tab_open, read_page, find when it
// reads, and wait_for with a tree `until` (spec 17.4, Hand over and CAPTCHA, item 6; #468).
// A new tool that commits a tree checks too.
export function commitTree(tabId: number, read: TreeRead, force = false): RefTable {
  const old = force ? undefined : staying(read.state?.tree, read);
  const base = old === undefined ? refBase(lastRefs.get(tabId) ?? 0, read.kept.length) : 0;
  const generation = old?.generation ?? generationOf(tabId) + 1;
  const rows: Row[] = read.kept.map((row, index) => ({ ref: old?.rows[index].ref ?? `e${base + index + 1}`, ...row }));
  const { state, kept, units, ...rest } = read;
  const table: RefTable = {
    ...rest,
    units: units.map(slim),
    generation,
    rows,
    byRef: new Map(rows.map((row) => [row.ref, row])),
  };
  if (!keepTree(tabId, state, table)) throw new ToolError(detachedError(tabId));
  if (old === undefined) {
    generations.set(tabId, generation);
    lastRefs.set(tabId, base + rows.length);
  }
  for (const hook of storedHooks) runHook((stored: RefTable) => hook(tabId, stored), table);
  return table;
}

// A hook that runs at the end of each commitTree, in its turn, with the stored tree: the
// sticky ids of #255 (keepSticky of rules.ts), which go on the store chain, so a check that
// follows reads them. A failure of a hook is logged and does not fail the read.
export function onTreeStored(hook: (tabId: number, table: RefTable) => void | Promise<void>): void {
  storedHooks.push(hook);
}

// The stored tree of the current link.
export function tableOf(tabId: number): RefTable | undefined {
  return stateOf(tabId)?.tree;
}

// The frames of the read are the ones that the tab has now. An OOPIF that attached or
// detached, or a same-process frame that left the page (Page.frameDetached), since the
// read counts as no frame event, and the stored tree would miss its items or hold
// stale ones. A frame that the read left out reads again.
function sameFrames(state: TabState, table: RefTable): boolean {
  const key = ({ sessionId, frameId }: { sessionId?: string; frameId?: string }): string => `${sessionId ?? ""} ${frameId}`;
  const read = new Set(table.units.flatMap((unit) => (unit.frameId === undefined ? [] : [key(unit)])));
  const now = framesOf(state);
  return read.size === now.length && now.every((frame) => read.has(key(frame)));
}

// The stored tree, if no frame event came and no frame came or went since its read.
export function freshTable(tabId: number): RefTable | undefined {
  const state = stateOf(tabId);
  const table = state?.tree;
  if (state === undefined || table === undefined) return undefined;
  return table.events === state.frameEvents && sameFrames(state, table) ? table : undefined;
}

// The value of a row as a reader shows it: MASK for a masked node, and for each row with a
// value under `all`.
function shownValue(row: Row, mask: ReadMask): string | undefined {
  if (row.value === undefined) return undefined;
  return mask.all || mask.node(row.sessionId, row.backendNodeId) ? MASK : row.value;
}

// The name of a row, or of a node of a name source, as a reader shows it: MASK under a masked
// node, and under each text field with `all`. The masked node keeps its own name, the label of
// the field. `fields` is the list of the row or of the source (#305), and `sessionId` the session
// of the node.
export function shownName(
  { name, sessionId, fields = [] }: { name: string; sessionId?: string; fields?: readonly number[] },
  mask: ReadMask,
): string {
  if (fields.length === 0) return name;
  return mask.all || fields.some((id) => mask.node(sessionId, id)) ? MASK : name;
}

// filter interactive shows the rows of item 6 with the refs of filter all, so its refs
// can have gaps (spec 16). The mask holds for each item (spec 17.4, Secrets, item 10).
export function pageItems(
  table: RefTable,
  filter: Filter,
  offset: number,
  max: number,
  mask: ReadMask,
): { items: PageItem[]; moreCursor?: string } {
  const rows = filter === "all" ? table.rows : table.rows.filter((row) => row.interactive);
  const items = rows.slice(offset, offset + max).map((row) => {
    const { ref, role, state, frame } = row;
    const value = shownValue(row, mask);
    return {
      ref,
      role,
      name: shownName(row, mask),
      ...(value === undefined ? {} : { value }),
      ...(state.length === 0 ? {} : { state: [...state] }),
      ...(frame === undefined ? {} : { frame }),
    };
  });
  const end = offset + max;
  return end < rows.length ? { items, moreCursor: `g${table.generation}:${end}` } : { items };
}

// A part of the name, in page order. toLowerCase is the whole case rule. It stops at
// `max`, so a find on a big stored tree reads only as far as it needs. A name under a masked
// node reads MASK, so the typed text gives no match (A9).
export function findMatches(table: RefTable, query: string, max: number, mask: ReadMask): PageMatch[] {
  const needle = query.toLowerCase();
  const matches: PageMatch[] = [];
  for (const row of table.rows) {
    if (matches.length === max) break;
    const { ref, role, frame } = row;
    const name = shownName(row, mask);
    if (name.toLowerCase().includes(needle)) matches.push({ ref, role, name, ...(frame === undefined ? {} : { frame }) });
  }
  return matches;
}

// The test of a node of one read unit: it is under a masked node, or under any text field with
// `all`, by its parent ids, for a check that reads every node (wait_for with `text`, A9). It
// walks up only for a node that it is asked about, and maps the unit at the first ask. The root
// of a document is no field, so a page in design mode is not all under one. A malformed tree
// with a parent loop ends at the length of the unit.
export function underMask(unit: Pick<UnitTree, "sessionId" | "nodes">, mask: ReadMask): (node: AXNode) => boolean {
  if (mask === NO_MASK) return () => false;
  const masks = (node: AXNode): boolean => {
    const backend = node.backendDOMNodeId;
    if (node.parentId === undefined || typeof backend !== "number") return false;
    return mask.node(unit.sessionId, backend) || (mask.all && isTextField(node));
  };
  let byId: Map<string, AXNode> | undefined;
  return (node) => {
    byId ??= new Map(unit.nodes.map((entry) => [entry.nodeId, entry]));
    let parent = byId.get(node.parentId ?? "");
    for (let steps = 0; parent !== undefined && steps < unit.nodes.length; steps++) {
      if (masks(parent)) return true;
      parent = byId.get(parent.parentId ?? "");
    }
    return false;
  };
}

// The session and the frame of a row are still the ones that it was read in. A frame
// that left the frame map is gone, also a same-process frame of the top session.
function inPlace(state: TabState, row: Pick<Row, "sessionId" | "frameId">): boolean {
  if (row.sessionId !== undefined && !state.sessions.has(row.sessionId)) return false;
  if (row.frameId === undefined) return true;
  const frame = state.frames.get(row.frameId);
  return frame !== undefined && frame.sessionId === row.sessionId;
}

// The frame of a ref is still in place, for a wait that reads the tree again.
export function framePresent(tabId: number, target: Pick<Row, "sessionId" | "frameId">): boolean {
  const state = stateOf(tabId);
  return state !== undefined && inPlace(state, target);
}

// A ref of the stored tree of the current link, or stale_ref (spec 17.3, Refs, item 2).
// A ref of an older generation is never in the table, and a new loader id means a new
// document, whose backend node ids can repeat. Synchronous, so the caller acts on the
// answer in the same turn.
export function resolveRef(tabId: number, ref: string): RefTarget {
  const state = stateOf(tabId);
  const row = state?.tree?.byRef.get(ref);
  if (state === undefined || row === undefined) throw new ToolError(staleRefError());
  if (!inPlace(state, row)) throw new ToolError(staleSessionError());
  if (row.loaderId !== loaderIn(state, row.frameId)) throw new ToolError(staleRefError());
  const { interactive, loaderId, value, url, fields, ...target } = row; // A row has no undefined key.
  return target;
}

// The role and the name of a node of a tree, and the text fields above it (fieldsOf), absent for
// none, for the mask of a name that a reader shows (shownName, #305).
export type NodeName = { role: string; name: string; fields?: readonly number[] };

// Where the target reader takes the names of the rules from (#256): by the session of a node
// and its backend node id, the stored tree, or a read of the page now.
export type NameSource = (sessionId: string | undefined, backendNodeId: number) => NodeName | undefined;

function nameOf(node: AXNode): NodeName {
  return { role: text(node.role?.value), name: text(node.name?.value) };
}

// The role and the name of a node of the stored tree, kept or not, by its session and its
// backend node id, from the units that `keep` takes.
function nodeIn(
  tabId: number,
  sessionId: string | undefined,
  backendNodeId: number,
  keep: (state: TabState, unit: UnitTree) => boolean,
): NodeName | undefined {
  const state = stateOf(tabId);
  if (state === undefined) return undefined;
  return namesIn((state.tree?.units ?? []).filter((unit) => keep(state, unit)))(sessionId, backendNodeId);
}

// Any node of the stored tree: the cover of #131.
export function nodeOf(tabId: number, sessionId: string | undefined, backendNodeId: number): NodeName | undefined {
  return nodeIn(tabId, sessionId, backendNodeId, () => true);
}

// A node of a current document in its place only: a new loader id means a new document, whose
// backend node ids can repeat (as in rowOf). The target reader of #255 reads a name here, so a
// name of an older document never asks or passes for a node of the page.
export function currentNode(tabId: number, sessionId: string | undefined, backendNodeId: number): NodeName | undefined {
  return nodeIn(tabId, sessionId, backendNodeId, (state, unit) => inPlace(state, unit) && unit.loaderId === loaderIn(state, unit.frameId));
}

// The names of the units of a read, by session and backend node id. A read of the page now (#256:
// the walk of a key with no target, or the read of the document of a late node) needs no loader
// check, and nodeIn passes the stored units that its check keeps. A stored node holds its fields
// (slim), and a node of a read of the page now finds them by its parent ids, at the first ask in
// its unit.
export function namesIn(units: readonly Pick<UnitTree, "sessionId" | "nodes">[]): NameSource {
  const lists = new Map<Pick<UnitTree, "nodes">, (node: AXNode) => readonly number[]>();
  const above = (unit: Pick<UnitTree, "nodes">, node: AXNode): readonly number[] => {
    if (node.fields !== undefined || node.parentId === undefined) return node.fields ?? [];
    let list = lists.get(unit);
    if (list === undefined) lists.set(unit, (list = fieldsOf(unit.nodes)));
    return list(node);
  };
  return (sessionId, backendNodeId) => {
    for (const unit of units) {
      if (unit.sessionId !== sessionId) continue;
      const node = unit.nodes.find((entry) => entry.backendDOMNodeId === backendNodeId);
      if (node === undefined) continue;
      const fields = above(unit, node);
      return { ...nameOf(node), ...(fields.length === 0 ? {} : { fields }) };
    }
    return undefined;
  };
}

// The row of a node of the stored tree, by its session and its backend node id, if the
// row is of the current document: a new loader id means a new document, whose backend
// node ids can repeat (as in resolveRef).
export function rowOf(tabId: number, sessionId: string | undefined, backendNodeId: number): Row | undefined {
  const state = stateOf(tabId);
  const row = state?.tree?.rows.find((entry) => entry.backendNodeId === backendNodeId && entry.sessionId === sessionId);
  if (state === undefined || row === undefined) return undefined;
  return inPlace(state, row) && row.loaderId === loaderIn(state, row.frameId) ? row : undefined;
}

// The value of a row: at most VALUE_LIMIT code points.
export function cutValue(value: string): string {
  return value.slice(0, advance(value, 0, VALUE_LIMIT));
}

// A value of a row can be cut: it has VALUE_LIMIT code points. A string has at least as
// many UTF-16 units as code points, so the length check comes first.
export function mayBeCut(value: string): boolean {
  return value.length >= VALUE_LIMIT && [...value].length >= VALUE_LIMIT;
}

// 0 before the first read of the tab.
export function generationOf(tabId: number): number {
  return generations.get(tabId) ?? 0;
}

// The end of a handover by the person (#254; spec 17.4, Hand over and CAPTCHA, item 5):
// generation + 1 with no read, and the stored tree of the link goes, so a ref of before
// the handover returns stale_ref. The last ref number stays, so no ref number is used
// twice.
export function bumpGeneration(tabId: number): void {
  generations.set(tabId, generationOf(tabId) + 1);
  const state = stateOf(tabId);
  if (state !== undefined) delete state.tree;
}

// A closed tab keeps no counter and no frame tag.
export function forgetTree(tabId: number): void {
  generations.delete(tabId);
  lastRefs.delete(tabId);
  frameTags.delete(tabId);
}
