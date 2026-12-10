// The service worker entry and the one composition point. Chrome starts the
// worker only for listeners registered in the first turn, so nothing here awaits.

import { handleStorageChange, refreshBadge } from "./badge.js";
import { handleNavigationError, handleSetsChange, syncRules } from "./block_rules.js";
import { handleCategoryMessage, refreshCategories } from "./categories.js";
import {
  detachAll,
  handleDetach,
  handleEvent,
  onDownloadWillBegin,
  onFrameSession,
  onNetworkEvent,
  onResetTab,
  resetTab,
  sendRaw,
  stampCall,
} from "./cdp.js";
import { runChecks } from "./checks/pipeline.js";
import { PROTECTED_KIND } from "./checks/protected.js";
import { SITE_KIND } from "./checks/site.js";
import { dropDialogMark, onDialogOpen, onMarkChange } from "./dialog.js";
import {
  endForDialog,
  endForTab,
  forgetActionEnd,
  onCall,
  onClientGone,
  onClientUpdate,
  onDaemonHello,
  registerCallEnd,
  registerChecks,
  registerControl,
  registerRelease,
  registerTool,
  unknownTabError,
} from "./dispatch.js";
import {
  DOWNLOAD_KIND,
  downloadsGone,
  dropClientLog,
  forgetDownloads,
  handleDownloadChanged,
  handleDownloadCreated,
  moveDownloads,
  noteWillBegin,
} from "./downloads.js";
import { dropClient, handleTabUpdated, orphanGroups, retitleGroups } from "./group.js";
import { dropTab, forgetLosses, onTabDropped } from "./group_lost.js";
import {
  dropTabHandover,
  endClientHandovers,
  handleHandoverMessage,
  moveHandoverTab,
  teardownHandovers,
} from "./handover.js";
import { dropInput, releaseTab } from "./input.js";
import { dropKeys } from "./keys.js";
import { dropAllLists, dropClientLists, onBlocksChange, onListsChange, setClientLists } from "./lists.js";
import { showMarkRow } from "./mark_row.js";
import {
  ALARM_PERIOD_MINUTES,
  RETRY_ALARM,
  alarmTick,
  connect,
  handleHostMessage,
  onTeardown,
  startLink,
} from "./native.js";
import { dropNetwork, dropNetworkTab, enableInFrame, networkGone, noteNetwork, teardownNetwork } from "./network.js";
import { handleNavigationTarget, handleTabCreated } from "./new_tab.js";
import { handlePageScriptsMessage } from "./page_scripts.js";
import { handleSiteMessage } from "./perm_store.js";
import {
  closeWindowIfDone,
  dropTabWaiters,
  handleBindPrompt,
  handlePanelConnect,
  handlePromptMessage,
  handleWindowRemoved,
  moveWaiters,
  recheckPrompts,
  routerStep,
  teardownPrompts,
  withdrawClient,
} from "./prompt_router.js";
import { registerKind } from "./prompts.js";
import { dropRecording, frameAtEnd, moveRecording, recordingsGone, teardownRecordings } from "./recording.js";
import { handleReplaced, onTabReplaced } from "./replace.js";
import { markCallsLost, recordCall } from "./ring.js";
import { keepSticky } from "./rules.js";
import { endMasks } from "./secrets.js";
import { handleCommand, handleMenuClick, handleStopMessage, startKillSwitch } from "./stop.js";
import { forgetGroup } from "./store.js";
import { handleModeMessage, handleSetTabMode, teardownModes } from "./tab_mode.js";
import { dropSafety, handleCommitted, teardownSafety } from "./tab_safety.js";
import { act } from "./tools/act.js";
import { clipboard } from "./tools/clipboard.js";
import { consoleRead } from "./tools/consoleRead.js";
import { downloadsList } from "./tools/downloadsList.js";
import { evalJs } from "./tools/evalJs.js";
import { fileUpload } from "./tools/fileUpload.js";
import { find } from "./tools/find.js";
import { formFill } from "./tools/formFill.js";
import { handOver } from "./tools/handOver.js";
import { navigate } from "./tools/navigate.js";
import { networkRead } from "./tools/networkRead.js";
import { pageText } from "./tools/pageText.js";
import { readPage } from "./tools/readPage.js";
import { recordGif } from "./tools/recordGif.js";
import { screenshot } from "./tools/screenshot.js";
import { secretSite } from "./tools/secretSite.js";
import { browserStatus } from "./tools/status.js";
import { TAB_ADD_KIND, tabAdd } from "./tools/tabAdd.js";
import { tabClose, tabList, tabOpen } from "./tools/tabs.js";
import { waitFor } from "./tools/waitFor.js";
import { forgetTree, onTreeStored } from "./tree.js";

registerTool("browser_status", browserStatus);
registerTool("tab_open", tabOpen);
registerTool("tab_close", tabClose);
registerTool("tab_list", tabList);
registerTool("navigate", navigate);
registerTool("page_text", pageText);
registerTool("screenshot", screenshot);
registerTool("read_page", readPage);
registerTool("find", find);
registerTool("act", act);
registerTool("form_fill", formFill);
registerTool("file_upload", fileUpload);
registerTool("record_gif", recordGif);
registerTool("network_read", networkRead);
registerTool("console_read", consoleRead);
registerTool("clipboard", clipboard);
registerTool("downloads_list", downloadsList);
registerTool("eval_js", evalJs);
registerTool("wait_for", waitFor);
registerTool("hand_over", handOver);
registerTool("tab_add", tabAdd);
// The inner first step of type_secret (spec 17.4, Secrets), in no tool list.
registerTool("secret_site", secretSite);
registerControl("bind_prompt", handleBindPrompt);
// The mode of the injection detector of the daemon (spec 17.4, Injection, modes, categories).
registerControl("set_tab_mode", handleSetTabMode);
registerChecks(runChecks);
// The frame of a recording at the end of each call on its tab (spec 17.5, record_gif; D26).
registerCallEnd(frameAtEnd);
// The release of a cancel (spec 17.5, Cancel of a call), as the release of Stop. allSettled takes
// a refused send.
registerRelease((tabId) => void Promise.allSettled(releaseTab(tabId, sendRaw)));
registerKind("site", SITE_KIND);
registerKind("protected", PROTECTED_KIND);
registerKind("download", DOWNLOAD_KIND);
registerKind("tab_add", TAB_ADD_KIND);
// The sticky ids of each stored tree (spec 17.4, Protected actions, item 7), and the end of a
// masked node that is empty or gone (spec 17.4, Secrets, item 11).
onTreeStored(keepSticky);
onTreeStored(endMasks);

const wake = (): void => {
  connect().catch(console.error);
};
chrome.runtime.onInstalled.addListener(wake);
chrome.runtime.onStartup.addListener(wake);
chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === RETRY_ALARM) alarmTick().catch(console.error);
});

chrome.alarms
  .create(RETRY_ALARM, { periodInMinutes: ALARM_PERIOD_MINUTES })
  .catch(console.error);
chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true }).catch(console.error);

onCall(stampCall);
onCall(recordCall);
onTeardown(detachAll);
onTeardown(markCallsLost);
onTeardown(orphanGroups);
onTeardown(forgetLosses);
onTeardown(teardownSafety);
onTeardown(teardownPrompts);
// After teardownSafety and teardownPrompts, so its window check reads what they left.
onTeardown(teardownHandovers);
// After teardownSafety too: a set_tab_mode on the router chain at the teardown leaves no mode.
onTeardown(teardownModes);
// The block lists (spec 17.4, Policy files and block lists): each client is gone until its
// next hello, so its lists go. The rules are written again from the sets, which the teardown
// empties, and from the lists, so the stale rules of a stopped worker go.
onTeardown(dropAllLists);
onTeardown(syncRules);
// The signals of a download name the tabs of the old sets (spec 17.4, Downloads). The held
// downloads and their prompts stay (A22, A31).
onTeardown(forgetDownloads);
// A teardown ends each recording with no file, for both reasons (spec 17.5, record_gif, item 5;
// AM63).
onTeardown(teardownRecordings);
// A teardown ends each network list, for both reasons (spec 17.5, network_read, item 6; AM47).
onTeardown(teardownNetwork);
onDaemonHello(({ client, lists }) => setClientLists(client, lists));
onBlocksChange(syncRules);
// The block entries of the blocked categories and category_state follow each change of the
// lists (a hello, a client_gone, a teardown).
onListsChange(refreshCategories);
onClientGone(dropClient);
onClientGone(withdrawClient);
onClientGone(endClientHandovers);
onClientGone(dropClientLists);
// After withdrawClient: a download prompt of the client stays for the person, with `exited`.
onClientGone(downloadsGone);
// The download_log list of the client id goes (spec 17.5, downloads_list, item 2). A port loss
// keeps it, and addGone drops the list of a dropped exit (AM62).
onClientGone(dropClientLog);
// After dropClient, which takes the tab set first: the recordings of the client id go, by the id.
onClientGone(recordingsGone);
// The network lists of the client id end. Its Network.disable goes out in the turn of the event,
// before the detach of dropClient, which comes after its store read (AM11, AM32).
onClientGone(networkGone);
// A tab that leaves its set ends its waiters, its handover, its recording, and its network list,
// and a replaced tab moves the first three and the notification (plan R17, AM47).
onTabDropped(dropTabWaiters);
onTabDropped(dropTabHandover);
onTabDropped(dropRecording);
onTabDropped(dropNetworkTab);
onTabReplaced(moveWaiters);
onTabReplaced(moveHandoverTab);
onTabReplaced(moveDownloads);
onTabReplaced(moveRecording);
onClientUpdate(retitleGroups);
onDialogOpen(endForDialog);
onMarkChange(showMarkRow);
onResetTab(dropInput);
onResetTab(dropKeys);
// Each unlink ends the network list of the tab, with no command: the detach ends the domain.
onResetTab(dropNetwork);
chrome.debugger.onDetach.addListener(handleDetach);
chrome.debugger.onEvent.addListener(handleEvent);
// A download of an agent tab is held and asked about, and one of a user tab is not touched
// (spec 17.4, Downloads). Page.downloadWillBegin of an attached tab is its default signal.
onDownloadWillBegin(noteWillBegin);
// The list of network_read takes the Network events of a tab with a list, and turns Network on
// in each frame session that attaches while the tab has one (spec 17.5, network_read; INV J5).
onNetworkEvent(noteNetwork);
onFrameSession(enableInFrame);
chrome.downloads.onCreated.addListener(handleDownloadCreated);
// The local path that comes after onCreated names the file in its open prompt (#321).
chrome.downloads.onChanged.addListener(handleDownloadChanged);
// The memory state that a closed or a replaced tab keeps no longer: no frame session,
// input, or dialog state (resetTab and the dialog mark, spec 17.3, Reset), no generation
// or ref number (spec 17.3, Refs, record item 8), and no action end.
const forgetTab = (tabId: number): void => {
  resetTab(tabId);
  dropDialogMark(tabId);
  forgetActionEnd(tabId);
  forgetTree(tabId);
};
// A tab close is a detach path. An open act of the tab ends with unknown_tab at once
// (UC36). The tab_safety entry goes too (spec 17.4, Teardown and failure), and then the window
// closes when it shows nothing more, also for the injection alert of a tab that left its agent
// set (R17), whose close runs no hook of onTabDropped (#262).
chrome.tabs.onRemoved.addListener((tabId) => {
  endForTab(tabId, unknownTabError(tabId));
  forgetTab(tabId);
  dropSafety(tabId).catch(console.error);
  routerStep(closeWindowIfDone).catch(console.error);
  dropTab(tabId).catch(console.error);
});
// A replaced tab (D78, A16): its ids move, and the old id keeps no memory state, as at a
// close. No dropTab, so no group_lost goes out. No endForTab: the old id keeps its link
// until Chrome detaches the debugger of the old page, and handleDetach ends an open act
// then (from general knowledge, not tested live). The next call on the new id attaches again.
chrome.tabs.onReplaced.addListener((added, removed) => {
  handleReplaced(added, removed).catch(console.error);
  forgetTab(removed);
});
chrome.tabs.onUpdated.addListener(handleTabUpdated);
// A tab that the page of an agent tab opens, and a tab that Chrome puts in an agent group
// with no agent call (spec 17.3, New tabs).
chrome.webNavigation.onCreatedNavigationTarget.addListener(handleNavigationTarget);
// A new document in the top frame of a tab ends its per-document safety state (spec 17.4,
// Teardown and failure; plan R7 (4)).
chrome.webNavigation.onCommitted.addListener(handleCommitted);
// A load of an agent tab that a block rule stopped (spec 17.4, Policy files and block lists,
// item 9): the open call of the tab ends with site_blocked.
chrome.webNavigation.onErrorOccurred.addListener(handleNavigationError);
chrome.tabs.onCreated.addListener(handleTabCreated);
chrome.tabGroups.onRemoved.addListener((group) => {
  forgetGroup(group.id).catch(console.error);
});
chrome.windows.onRemoved.addListener((windowId) => {
  handleWindowRemoved(windowId).catch(console.error);
});
chrome.runtime.onConnect.addListener(handlePanelConnect);
// One listener: a prompt answer, a profile pick, a Remove of a saved site, a Stop or
// Resume of the panel, a Done or a Clear of an alert, an Allow or an Ask again of a
// category, a Turn on or Turn off of Page scripts, or a Try again of the block "LBA
// program" (#486). It returns nothing, because a sendMessage waits on a listener that
// returns true.
chrome.runtime.onMessage.addListener((message: unknown) => {
  handlePromptMessage(message);
  handleSiteMessage(message);
  handleStopMessage(message);
  handleHandoverMessage(message);
  handleModeMessage(message);
  handleCategoryMessage(message);
  handlePageScriptsMessage(message);
  handleHostMessage(message);
});
// The other two controls of the kill switch (spec 17.3, Stop, item 1).
chrome.contextMenus.onClicked.addListener(handleMenuClick);
chrome.commands.onCommand.addListener(handleCommand);
// One listener: the badge, and the block rules of the agent tab sets.
chrome.storage.session.onChanged.addListener((changes: Record<string, unknown>) => {
  handleStorageChange(changes);
  handleSetsChange(changes);
});

// After the link start, because a teardown that changes nothing fires no onChanged,
// and a stale badge can outlive a worker.
startLink().catch(console.error).then(refreshBadge);
recheckPrompts().catch(console.error);
startKillSwitch();
// category_state at each start, from the setting and the lists, which are empty until a hello.
refreshCategories().catch(console.error);
