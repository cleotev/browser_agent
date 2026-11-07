// Bar study worker of the gate harness (test/gate/README.md, Debugger bar). It is
// never shipped. On startup it opens one background tab in a group, as LBA does, and
// attaches the debugger to it. Then it changes the window on a fixed timeline, so
// `scratch barstudy` can read which bar Chrome shows after each change. Each line
// goes to the stub host with the time. The front tab height goes too, on each change,
// because a bar above the page makes the page smaller.
const port = chrome.runtime.connectNative('lba.gate.stub');
const say = (m) => port.postMessage({ m, t: Date.now() });
chrome.debugger.onDetach.addListener((source, reason) => say('detach:' + reason));

async function front() {
  const [tab] = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
  return tab;
}

let lastHeight = '';
async function watchHeight() {
  const tab = await front();
  const height = tab ? `tab=${tab.id} height=${tab.height}` : 'tab=none';
  if (height !== lastHeight) say('front ' + height);
  lastHeight = height;
}

// Seconds after the attach. Each step is what a person can do while the agent works.
const steps = [
  [15, 'navigate the front tab', async (agent) => {
    const tab = await front();
    if (tab && tab.id !== agent) await chrome.tabs.update(tab.id, { url: 'about:blank' });
  }],
  [30, 'open a new tab in front', () => chrome.tabs.create({ url: 'about:blank', active: true })],
  [45, 'bring the agent tab to the front', (agent) => chrome.tabs.update(agent, { active: true })],
];

async function run() {
  setInterval(() => watchHeight().catch((e) => say('front error ' + e)), 250);
  const tab = await chrome.tabs.create({ url: 'about:blank', active: false });
  const group = await chrome.tabs.group({ tabIds: tab.id });
  await chrome.tabGroups.update(group, { title: 'agent · barstudy' });
  await chrome.debugger.attach({ tabId: tab.id }, '1.3');
  say('attached tab=' + tab.id);
  for (const [seconds, name, act] of steps) {
    setTimeout(() => {
      act(tab.id).then(() => say('step ' + name), (e) => say(`step ${name} error ${e}`));
    }, seconds * 1000);
  }
}

// One run for each worker. A live run of #72 had a worker that started and never got
// runtime.onStartup, as one run of #62 had, so a timer starts the run too. The load
// of the setup run fires runtime.onInstalled with the reason install, and that run
// must not attach.
let begun = null;
let installed = false;
function begin(by) {
  if (begun === null) {
    say('startup by ' + by);
    begun = run().catch((e) => say('run error ' + e));
  }
}
// Only the load of the setup run is an install. A later start that Chrome reports as
// an update must still get the timer.
chrome.runtime.onInstalled.addListener((d) => { if (d.reason === 'install') installed = true; });
chrome.runtime.onStartup.addListener(() => begin('onStartup'));
setTimeout(() => { if (!installed) begin('timer'); }, 2000);
