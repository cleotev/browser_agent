// tab_add (spec 6, item 6.1, and 17.4, tab_add; D72 to D75, A2, A15, A27): the one way for a
// tab of the person to join the agent set, and only the person picks the tab. The first send
// asks with the tab picker, a prompt of kind `tab_add` whose record lists the tabs on offer,
// and it sends no CDP command. The pick is a grant of the call that holds the tab id (A2).
// The second send attaches the debugger to the picked tab, then joins the tab to the set of
// the client and to the group of the client in the window of the tab. The request has no
// tab_id, so dispatch runs it off the tab chains, and of the checks only Stop applies (D19).
// The join reads no tree (ruling R13), and it gives no site permission: the first page tool
// on the tab asks (D75).

import { syncRules } from "../block_rules.js";
import { attachFor, detachTab } from "../cdp.js";
import { stripFailure } from "../cdp_errors.js";
import { need } from "../checks/pipeline.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, unknownTabError } from "../dispatch.js";
import { endGrants } from "../grants.js";
import { hostOf, joinGroup } from "../group.js";
import type { ProtocolError } from "../proto.js";
import type { Ask, KindRules, PromptRecord } from "../prompts.js";
import { getTabSets } from "../store.js";
import { loadedPage } from "../tab_read.js";

const KIND = "tab_add";

// One row of the picker, the form that renderTabPicker of #250 reads from `show.tabs`.
interface ShownTab {
  tab_id: number;
  title: string;
  host: string;
}

// Chrome allows no debugger on the pages of the Chrome Web Store (spec 6, item 6.4). The two
// hosts are from general knowledge, not tested live (A15).
const STORE_HOST = "chromewebstore.google.com";
const OLD_STORE_HOST = "chrome.google.com";
const OLD_STORE_PATH = "/webstore";

function onStore({ hostname, pathname }: URL): boolean {
  if (hostname === STORE_HOST) return true;
  return hostname === OLD_STORE_HOST && (pathname === OLD_STORE_PATH || pathname.startsWith(`${OLD_STORE_PATH}/`));
}

// A tab on offer has an http or https URL that is not on a Chrome Web Store host, and it is in
// no agent set of any client. The query leaves out the pinned tabs and the tabs of a window
// that is not normal, as a popup or the prompt window (A15).
function offers(tab: chrome.tabs.Tab, agentTabs: ReadonlySet<number>): boolean {
  if (tab.id === undefined || agentTabs.has(tab.id) || !URL.canParse(tab.url ?? "")) return false;
  const url = new URL(tab.url as string);
  return (url.protocol === "http:" || url.protocol === "https:") && !onStore(url);
}

// The tabs on offer now, in the order of the windows and of the tab strip, as Chrome gives
// them (from general knowledge, not tested live). The list cannot know each tab that Chrome
// cannot attach, as a tab with DevTools open: the attach at the join covers these.
async function offeredTabs(): Promise<chrome.tabs.Tab[]> {
  let tabs: chrome.tabs.Tab[];
  try {
    tabs = await chrome.tabs.query({ windowType: "normal", pinned: false });
  } catch (thrown) {
    throw new ToolError(stripFailure(thrown, "the tab list"));
  }
  const agentTabs = new Set(Object.values(await getTabSets()).flat());
  return tabs.filter((tab) => offers(tab, agentTabs));
}

// The key part is the client, so a second tab_add of the client joins the open picker. The
// record holds the title and the host of each tab for the view, and the prompt on the wire
// holds none of them (D73).
function pickerAsk(client: string, tabs: readonly chrome.tabs.Tab[]): Ask {
  const shown: ShownTab[] = tabs.map((tab) => ({
    tab_id: tab.id as number,
    title: tab.title ?? "",
    host: hostOf(tab.url as string),
  }));
  return { kind: KIND, part: client, rules: [KIND], source: "builtin", show: { tabs: shown } };
}

// D74, with the texts of spec 17.4, Error codes.
function declinedError(): ProtocolError {
  return {
    code: "declined",
    message: "The user picked no tab.",
    fix: "Ask the user before you call `tab_add` again.",
    source: "user",
  };
}

function offered({ show }: PromptRecord, pick: number | undefined): boolean {
  return ((show.tabs as ShownTab[] | undefined) ?? []).some(({ tab_id }) => tab_id === pick);
}

// The answer rules of the kind (plan 5.1): each allow is a grant that holds the pick (A2), and
// the pick of a tab that the record did not offer is a decline.
export const TAB_ADD_KIND: KindRules = {
  declined: declinedError,
  grants: () => true,
  settle: (record, outcome) =>
    outcome.answer === "allow" && !offered(record, outcome.pick) ? { answer: "decline" } : outcome,
};

// The tab of the pick. At the first send `need` throws the prompt of the picker. A pick that
// is no longer on offer, because its tab closed or is pinned, on another scheme or a store
// host, or in an agent set now, ends its grant, and the call asks again with the list of now
// (plan 5.2, Grant). The grant leaves the call too, so the next ask reads a new one.
async function pickedTab(call: ToolCall): Promise<chrome.tabs.Tab> {
  for (;;) {
    const tabs = await offeredTabs();
    await need(call, { ask: pickerAsk(call.client, tabs) });
    const grant = call.grants?.find(({ kind }) => kind === KIND);
    const tab = tabs.find(({ id }) => id === grant?.pick);
    if (tab !== undefined) return tab;
    call.grants = call.grants?.filter((one) => one !== grant);
    if (grant !== undefined) await endGrants([grant]);
  }
}

// The attach comes before the join (A15, A27), and its commands go into the list of the call.
// A failed attach throws its error, as not_attachable, and nothing joins. joinGroup and not
// joinTab of tabs.ts, which closes a tab whose join failed: this tab belongs to the person. A
// failed join, or a client that went gone during it (false), leaves the tab open and in no
// set, and the debugger goes from it again. The block rules are written again with the tab
// before the response, as after a tab_open (spec 17.4, Policy files and block lists).
export const tabAdd: ToolHandler = async (call) => {
  const { client } = call;
  const tab = await pickedTab(call);
  const tabId = tab.id as number;
  await attachFor(call, tabId);
  let joined = false;
  try {
    joined = await joinGroup(client, tabId, tab.windowId);
  } finally {
    if (!joined) await detachTab(tabId);
  }
  if (!joined) throw new ToolError(unknownTabError(tabId));
  await syncRules();
  return { result: { tab_id: tabId, page: await loadedPage(client, tabId), result: {} }, cdp: [...call.cdp] };
};
