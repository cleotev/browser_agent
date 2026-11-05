// Self-test worker of the gate harness (spec 17.1, "Gate runs"). It connects to
// the stub host, attaches the debugger to one tab on startup, and writes what it
// sees to the host, so `scratch preflight` can read the result from the port log.
const port = chrome.runtime.connectNative('lba.gate.stub');
const say = (m) => port.postMessage({ m });
chrome.debugger.onDetach.addListener((source, reason) => say('detach:' + reason));
chrome.runtime.onStartup.addListener(async () => {
  say('startup');
  const tab = await chrome.tabs.create({ url: 'data:text/html,gate' });
  await chrome.debugger.attach({ tabId: tab.id }, '1.3');
  say('attached');
});
