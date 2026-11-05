// The service worker entry and the one composition point. Chrome starts the
// worker only for listeners registered in the first turn, so nothing here awaits.

import { detachAll, handleDetach, stampCall } from "./cdp.js";
import { onCall, registerTool } from "./dispatch.js";
import {
  ALARM_PERIOD_MINUTES,
  RETRY_ALARM,
  alarmTick,
  connect,
  onTeardown,
  startLink,
} from "./native.js";
import { browserStatus } from "./tools/status.js";

registerTool("browser_status", browserStatus);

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
onTeardown(detachAll);
chrome.debugger.onDetach.addListener(handleDetach);

startLink().catch(console.error);
