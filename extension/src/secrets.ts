// Secrets in the extension (spec 17.4, Secrets; plan D48 to D55, A7 to A9, R7, R12): the site
// keys of secret_site and of the check of type_secret, the attempt count, the read-back mask of
// each reader of the tree, the end rules of a masked node, and the eval_js refusal while a tab of
// the client holds a secret (#544, #548). The value of a secret goes only into the Input commands
// of type_secret and of form_fill: takeSecret and takeFieldSecrets take it out of the args before
// any other step, and no store, prompt, grant, log line, error, or response holds it.

import { tabGone } from "./cdp_errors.js";
import { siteOfFrame, topSite } from "./checks/site.js";
import type { ToolCall } from "./dispatch.js";
import { ToolError, objectOf } from "./dispatch.js";
import type { NodeRef } from "./locate.js";
import type { ProtocolError } from "./proto.js";
import { siteKey } from "./site_key.js";
import type { MaskedNode, NodeKey, TabSafety } from "./store.js";
import { STORAGE_KEYS, changeSession, getTabs, safetyWithDefaults } from "./store.js";
import type { FieldKind } from "./tab_safety.js";
import { masksAll, safetyEntries, safetyOf, sameKey, unmaskWhere } from "./tab_safety.js";
import { nodeKey } from "./target.js";
import type { ReadMask, RefTable } from "./tree.js";
import { NO_MASK, freshTable, holdsValue } from "./tree.js";

// The texts of spec 17.4, Error codes, and of ruling R7 (1).
export function secretSiteMismatch(): ProtocolError {
  return {
    code: "secret_site_mismatch",
    message: "The user has this secret for another site, not for this page.",
    fix: "Do not type it here. Tell the user. If this site is right, the user must add an entry for it.",
    source: "builtin",
  };
}

function secretAttemptsError(): ProtocolError {
  return {
    code: "secret_attempts",
    message: "Two password fills were made on this site in this browser session.",
    fix: "Stop. Ask the user to sign in.",
    source: "builtin",
  };
}

function secretVisibleError(): ProtocolError {
  return {
    code: "secret_visible",
    message: "A secret is visible on this page.",
    fix: "Use `read_page`. A screenshot works again after the page changes.",
    source: "builtin",
  };
}

// The copy or the cut chord of act key on a secret (#419; plan 7.1, D34), as the fixture
// response_error_secret_visible_chord.json has it.
function copySecretError(): ProtocolError {
  return { ...secretVisibleError(), fix: "Do not copy a secret. Use act with action type_secret to enter it." };
}

export function passwordKeyError(): ProtocolError {
  return {
    code: "bad_args",
    message: "A password key goes only into a password field.",
    fix: "Call `act` with `action: type_secret` on the `ref` of the password field.",
    source: "builtin",
  };
}

// Only the daemon adds `secret` (D48), so an act type_secret with none came from no daemon.
export function noSecretError(): ProtocolError {
  return {
    code: "bad_args",
    message: "The request has no secret.",
    fix: "Call `act` with `action: type_secret` through lba, which adds the secret.",
    source: "builtin",
  };
}

export interface Secret {
  site: string;
  value: string;
}

// Step 1 of type_secret (plan 5.1): `secret` leaves the args before any other step of the
// handler, so no prompt record, log, or error can read it. The daemon sends a site and a value
// that is not empty (#258); null means a request with no such secret.
export function takeSecret(call: ToolCall): Secret | null {
  return takeFrom(call.args);
}

// `secret` of the holder, which leaves it: a site and a value that is not empty, else null.
function takeFrom(holder: Record<string, unknown>): Secret | null {
  const { site, value } = objectOf(holder.secret);
  delete holder.secret;
  return typeof site === "string" && typeof value === "string" && value !== "" ? { site, value } : null;
}

// The secrets of the fields of a form_fill (spec 17.5, form_fill, item 7; AM50): each `secret`
// leaves `call.args.fields` at the start of the handler, before any other step, so no prompt
// record, log, or error of the call can read it. The map is by `index`. A field whose secret has
// no site or an empty value, or that has no integer index, has no entry, and the handler gives
// it the error of a request with no secret.
export function takeFieldSecrets(call: ToolCall): Map<number, Secret> {
  const taken = new Map<number, Secret>();
  for (const item of Array.isArray(call.args.fields) ? call.args.fields : []) {
    const field = objectOf(item);
    const secret = takeFrom(field);
    if (secret !== null && Number.isInteger(field.index)) taken.set(field.index as number, secret);
  }
  return taken;
}

// A key name of the secrets file that holds "password", in any case (R7 (1)).
export function isPasswordKey(field: string): boolean {
  return field.toLowerCase().includes("password");
}

// The site keys of the top page and of the frame of a target (spec 17.4, Secrets, item 2): the
// top site of the site check (topSite), and the site of the frame by the rule of D22, which is
// the top site for a node of the top document and for a frame with no network URL. A top page
// with no site key, as about:blank, gives null.
export async function sitesOf(tabId: number, frameId: string | undefined): Promise<{ top: string; frame: string } | null> {
  const top = await topSite(tabId);
  if (top === null) return null;
  return { top, frame: frameId === undefined ? top : (siteOfFrame(tabId, frameId) ?? top) };
}

// Both site keys again against the site of the secret (A7): another top site, another frame site,
// or a page that left the site between the two steps gives secret_site_mismatch before any
// command, and nothing is typed.
export async function checkSites(tabId: number, frameId: string | undefined, secret: Secret): Promise<void> {
  const sites = await sitesOf(tabId, frameId);
  if (sites?.top !== secret.site || sites.frame !== secret.site) throw new ToolError(secretSiteMismatch());
}

const FILLS = 2; // The third password fill of a site is refused (D51).

// One password fill of a site (D51, A8), right before the first key, in one step of the store
// chain, so two clients cannot both take the last one. A site with FILLS fills refuses with
// secret_attempts and writes nothing. The count is for all clients and ends when Chrome quits.
export async function takeAttempt(site: string): Promise<void> {
  let refused = false;
  await changeSession(STORAGE_KEYS.secretAttempts, (stored) => {
    const count = stored?.[site] ?? 0;
    refused = count >= FILLS;
    return refused ? stored : { ...stored, [site]: count + 1 };
  });
  if (refused) throw new ToolError(secretAttemptsError());
}

// The mask of a tab from its entry (spec 17.4, Secrets, items 10 and 12): its masked nodes, by
// the key of #255 (nodeKey), and `all` after a history move of a tab that got a type_secret (R7
// (4)). A tab with neither gets NO_MASK, so a reader does no work. The protected check builds it
// from the entry that it reads anyway (#305).
export function maskOf(tabId: number, entry: TabSafety): ReadMask {
  const all = masksAll(entry);
  const { masked } = entry;
  if (masked.length === 0 && !all) return NO_MASK;
  return { all, node: (sessionId, backendNodeId) => masked.some((key) => isKey(tabId, key, sessionId, backendNodeId)) };
}

// The mask for one read, from one read of the entry.
export async function readMask(tabId: number): Promise<ReadMask> {
  return maskOf(tabId, await safetyOf(tabId));
}

// The masked record of a node, or undefined for a node with none. The mask of a history move (R7
// (4)) is no record, so it gives none. Its `password` says that the node was a password field (#309).
export async function maskedRecord(tabId: number, node: NodeRef): Promise<MaskedNode | undefined> {
  return (await safetyOf(tabId)).masked.find((key) => isKey(tabId, key, node.sessionId, node.backendNodeId));
}

// The error of checkScript, as schema/fixtures/valid/response_error_secret_visible_eval_js.json
// has it (AM57).
function scriptSecretError(): ProtocolError {
  return { ...secretVisibleError(), fix: "A page script works again after the page changes." };
}

// A tab whose document can hold a secret now (spec 17.5, eval_js, item 4): a mask holds (maskOf: a
// masked node, or R7 (4)), or the document got a type_secret (secret_in_page, #544), whose value can
// stay in the page after its masked node ended. The mask also covers the moment between the record
// and the flag of secretFill.
function holdsSecret(tabId: number, entry: TabSafety): boolean {
  return entry.secret_in_page === true || maskOf(tabId, entry) !== NO_MASK;
}

// eval_js while a secret can be in its reach (spec 17.5, eval_js, item 4; AM44, AM57, AM80; #544,
// #548). A script can read a secret and return it in a form that the mask does not match. It reaches
// its own document, and each document of its origin that Chrome links to its page: the opener
// through window.opener, and a popup through the handle that window.open returned. So the check
// refuses when the called tab holds a secret, and when another tab of the set of the client holds
// one on the top site of the called tab. A popup that an agent click opens joins the set of the
// client of that click (spec 17.3, New tabs), so a login popup and its opener are tabs of one
// client, and a type_secret of one client refuses no script of another. A called tab whose top URL
// has no site key (about:blank, blob:, no committed URL) counts as on the site of each holding tab,
// because its document can have the origin of the page that opened or made it. A holding tab with
// no site key matches no called tab with a site, because type_secret types only where the top site
// is the site of the secret (checkSites). The calls of two tabs run at the same time (tabChains),
// so a type_secret on another tab can end between the two checks of the handler: each check reads
// the entries, the set, and the tabs again and keeps no copy. It reads the tabs only when another
// tab of the set holds a secret. It skips a tab that is gone at the read ("No tab with id"), whose
// entry and set place go at onRemoved; any other failure of that read refuses (the safe side).
export async function checkScript(client: string, tabId: number): Promise<void> {
  const [entries, tabs] = await Promise.all([safetyEntries(), getTabs(client)]);
  const holds = (id: number) => holdsSecret(id, safetyWithDefaults(entries[id]));
  if (holds(tabId)) throw new ToolError(scriptSecretError());
  const others = tabs.filter((id) => id !== tabId && holds(id));
  if (others.length === 0) return;
  const [site, reads] = await Promise.all([topSite(tabId), Promise.allSettled(others.map((id) => chrome.tabs.get(id)))]);
  const reaches = (read: PromiseSettledResult<chrome.tabs.Tab>) =>
    read.status === "fulfilled" ? site === null || siteKey(read.value.url ?? "") === site : !tabGone(read.reason);
  if (reads.some(reaches)) throw new ToolError(scriptSecretError());
}

// A screenshot while a mask holds (a masked node, or R7 (4)) returns secret_visible, before any
// command (spec 17.4, Secrets, items 10 and 12). A hidden field shows nothing, so secret_in_page
// alone does not refuse an image (#544).
export async function checkShot(tabId: number): Promise<void> {
  if ((await readMask(tabId)) !== NO_MASK) throw new ToolError(secretVisibleError());
}

// The nodes of a copy or a cut chord, and `focusMayMove`: the focus at the key may be on a node
// that is not in `nodes`: the hit node of a point, whose click can move the focus, as a <label>
// into its field; the ref of an <iframe>, whose DOM.focus moves it into the frame; or a chord with
// no target whose walk found no focused node.
export interface CopyNodes {
  nodes: readonly NodeRef[];
  focusMayMove?: boolean;
}

// An INPUT or a TEXTAREA, whose copy holds only its own value (store.ts, MaskedNode). A record
// with no kind counts as `other`.
const plainField = (kind: FieldKind | undefined): boolean => kind === "input" || kind === "textarea";

// The copy check of a copy or a cut chord, before its first key event and before DOM.focus (#419;
// spec 17.5, clipboard and the chords, item 4; plan D34, AM45). It throws secret_visible on a tab
// after a history move (R7 (4)), when a node of the chord has a masked record, and when the tab has
// a masked node that is no plain field (plainField), unless each node of the chord is a plain field
// (`kindOf`). With `focusMayMove` each record counts as no plain field, so a chord with no node
// refuses on any record. `kindOf` runs only for that last rule, node by node, so a tab with no such
// record sends no command. It reads the entry of the tab once.
export async function refuseSecretCopy(
  tabId: number,
  { nodes, focusMayMove = false }: CopyNodes,
  kindOf: (node: NodeRef) => Promise<FieldKind>,
): Promise<void> {
  const entry = await safetyOf(tabId);
  const mask = maskOf(tabId, entry);
  if (mask.all) throw new ToolError(copySecretError());
  if (mask === NO_MASK) return;
  if (nodes.some((node) => mask.node(node.sessionId, node.backendNodeId))) throw new ToolError(copySecretError());
  if (!focusMayMove && entry.masked.every(({ field }) => plainField(field))) return;
  if (nodes.length === 0) throw new ToolError(copySecretError());
  for (const node of nodes) {
    if (!plainField(await kindOf(node))) throw new ToolError(copySecretError());
  }
}

// The node of a session and a backend node id has the key: nodeKey of the two is the key. The id
// comes first, so most nodes cost no key.
function isKey(tabId: number, key: NodeKey, sessionId: string | undefined, backendNodeId: number): boolean {
  return key.node === backendNodeId && sameKey(nodeKey(tabId, sessionId, backendNodeId), key);
}

// The field is empty: the row of the node has a field role and no value (D52).
function emptied(tabId: number, table: RefTable, key: NodeKey): boolean {
  return table.rows.some((row) => isKey(tabId, key, row.sessionId, row.backendNodeId) && holdsValue(row.role) && row.value === undefined);
}

// The node is gone (R7 (3)): the read holds a unit of the session of the key, and no unit of
// that session holds its id. A unit is of that session when its session and the id of the key
// give the key. A read of another session, or with no unit of it, ends nothing.
function gone(tabId: number, table: RefTable, key: NodeKey): boolean {
  const units = table.units.filter((unit) => isKey(tabId, key, unit.sessionId, key.node));
  return units.length > 0 && !units.some((unit) => unit.nodes.some((node) => node.backendDOMNodeId === key.node));
}

// The end of a masked node at a stored tree (D52, plan R7 (3)), in one step of tab_safety: the
// field is empty, or the node is gone, as for a login form that a one-page app took out with no
// navigation, or the document of a frame that reloaded. Only a fresh table ends a record: a read
// that left out a frame (spec 17.3, Frames, the record of #164) or met a frame event can miss
// the node, and a read that failed stores nothing. The test reads the nodes of the read, before
// the filter of pageItems, so a field that is only not interactive now is still there. worker.ts
// registers it with onTreeStored, beside keepSticky.
export function endMasks(tabId: number, table: RefTable): Promise<void> | void {
  if (freshTable(tabId) !== table) return;
  return unmaskWhere(tabId, (key) => emptied(tabId, table, key) || gone(tabId, table, key));
}
