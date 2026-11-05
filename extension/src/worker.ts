// The service worker entry and the one composition point. Chrome starts the
// worker only for listeners registered in the first turn, so nothing here awaits.

import { registerTool } from "./dispatch.js";
import { ALARM_PERIOD_MINUTES, RETRY_ALARM, alarmTick, connect, startLink } from "./native.js";
import { ensureBrowserId } from "./store.js";
import { browserStatus } from "./tools/status.js";

registerTool("browser_status", browserStatus);

chrome.runtime.onInstalled.addListener(() => {
  ensureBrowserId().catch(console.error);
  connect().catch(console.error);
});
chrome.runtime.onStartup.addListener(() => {
  connect().catch(console.error);
});
chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === RETRY_ALARM) alarmTick().catch(console.error);
});

chrome.alarms
  .create(RETRY_ALARM, { periodInMinutes: ALARM_PERIOD_MINUTES })
  .catch(console.error);
chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true }).catch(console.error);

startLink().catch(console.error);
