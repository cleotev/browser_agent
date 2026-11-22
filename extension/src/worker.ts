// The service worker entry and the one composition point. Chrome starts the
// worker only for listeners registered in the first turn, so nothing here awaits.

import { handleStorageChange, refreshBadge } from "./badge.js";
import { detachAll, handleDetach, handleEvent, onResetTab, resetTab, stampCall } from "./cdp.js";
import { dropDialogMark, onDialogOpen, onMarkChange } from "./dialog.js";
import {
  endForDialog,
  endForTab,
  forgetActionEnd,
  onCall,
  onClientGone,
  onClientUpdate,
  registerControl,
  registerTool,
  unknownTabError,
} from "./dispatch.js";
import { dropClient, handleTabUpdated, orphanGroups, retitleGroups } from "./group.js";
import { dropTab, forgetLosses } from "./group_lost.js";
import { dropInput } from "./input.js";
import { dropKeys } from "./keys.js";
import { showMarkRow } from "./mark_row.js";
import {
  ALARM_PERIOD_MINUTES,
  RETRY_ALARM,
  alarmTick,
  connect,
  onTeardown,
  startLink,
} from "./native.js";
import { handleNavigationTarget, handleTabCreated } from "./new_tab.js";
import {
  handleBindPrompt,
  handlePanelConnect,
  handlePromptMessage,
  handleWindowRemoved,
  recheckPrompts,
  withdrawClient,
} from "./prompt_router.js";
import { markCallsLost, recordCall } from "./ring.js";
import { handleCommand, handleMenuClick, handleStopMessage, startKillSwitch } from "./stop.js";
import { forgetGroup } from "./store.js";
import { act } from "./tools/act.js";
import { find } from "./tools/find.js";
import { navigate } from "./tools/navigate.js";
import { pageText } from "./tools/pageText.js";
import { readPage } from "./tools/readPage.js";
import { screenshot } from "./tools/screenshot.js";
import { browserStatus } from "./tools/status.js";
import { tabClose, tabList, tabOpen } from "./tools/tabs.js";
import { waitFor } from "./tools/waitFor.js";
import { forgetTree } from "./tree.js";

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
registerTool("wait_for", waitFor);
registerControl("bind_prompt", handleBindPrompt);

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
onClientGone(dropClient);
onClientGone(withdrawClient);
onClientUpdate(retitleGroups);
onDialogOpen(endForDialog);
onMarkChange(showMarkRow);
onResetTab(dropInput);
onResetTab(dropKeys);
chrome.debugger.onDetach.addListener(handleDetach);
chrome.debugger.onEvent.addListener(handleEvent);
// A tab close is a detach path, and the tab keeps no dialog mark (spec 17.3, Reset)
// and no generation or ref number (spec 17.3, Refs, record item 8). An open act of
// the tab ends with unknown_tab at once (UC36).
chrome.tabs.onRemoved.addListener((tabId) => {
  endForTab(tabId, unknownTabError(tabId));
  resetTab(tabId);
  dropDialogMark(tabId);
  forgetActionEnd(tabId);
  forgetTree(tabId);
  dropTab(tabId).catch(console.error);
});
chrome.tabs.onUpdated.addListener(handleTabUpdated);
// A tab that the page of an agent tab opens, and a tab that Chrome puts in an agent group
// with no agent call (spec 17.3, New tabs).
chrome.webNavigation.onCreatedNavigationTarget.addListener(handleNavigationTarget);
chrome.tabs.onCreated.addListener(handleTabCreated);
chrome.tabGroups.onRemoved.addListener((group) => {
  forgetGroup(group.id).catch(console.error);
});
chrome.windows.onRemoved.addListener((windowId) => {
  handleWindowRemoved(windowId).catch(console.error);
});
chrome.runtime.onConnect.addListener(handlePanelConnect);
// One listener: a prompt answer, a profile pick, or a Stop or Resume of the panel. It
// returns nothing, because a sendMessage waits on a listener that returns true.
chrome.runtime.onMessage.addListener((message: unknown) => {
  handlePromptMessage(message);
  handleStopMessage(message);
});
// The other two controls of the kill switch (spec 17.3, Stop, item 1).
chrome.contextMenus.onClicked.addListener(handleMenuClick);
chrome.commands.onCommand.addListener(handleCommand);
chrome.storage.session.onChanged.addListener(handleStorageChange);

// After the link start, because a teardown that changes nothing fires no onChanged,
// and a stale badge can outlive a worker.
startLink().catch(console.error).then(refreshBadge);
recheckPrompts().catch(console.error);
startKillSwitch();
