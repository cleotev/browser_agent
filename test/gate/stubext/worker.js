// Self-test worker of the gate harness (spec 17.1, "Gate runs"). It connects to the
// stub host, attaches the debugger to one tab when Chrome starts, and writes what it
// sees to the host, so `scratch preflight` can read the result from the port log.
const port = chrome.runtime.connectNative('lba.gate.stub');
const say = (m) => port.postMessage({ m });
chrome.debugger.onDetach.addListener((source, reason) => say('detach:' + reason));

async function run() {
  const tab = await chrome.tabs.create({ url: 'data:text/html,gate' });
  await chrome.debugger.attach({ tabId: tab.id }, '1.3');
  say('attached');
}

// One run for each worker. On Chrome 157.0.8103.79 the worker started and got no
// runtime.onStartup in 2 of 4 self-tests (#165), as run 3 of the bar study did on
// Chrome 156, so a timer starts the run too, as in test/gate/barstudy/worker.js. Only
// the load of the setup run is an install, and that run must not attach. A start that
// Chrome reports as an update still gets the timer.
let begun = false;
let installed = false;
function begin(by) {
  if (begun) return;
  begun = true;
  say('startup by ' + by);
  run().catch((e) => say('run error ' + e));
}
chrome.runtime.onInstalled.addListener((d) => { if (d.reason === 'install') installed = true; });
chrome.runtime.onStartup.addListener(() => begin('onStartup'));
setTimeout(() => { if (!installed) begin('timer'); }, 2000);
