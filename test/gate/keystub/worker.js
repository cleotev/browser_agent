// Worker of the key stub of the gate (UC40, #146). scratch setup waits for a worker, and
// the stub needs nothing else: its manifest claims the suggested key of stop-agent of
// LBA, so an LBA set up after it gets no key. The listener does nothing.
chrome.commands.onCommand.addListener(() => {});
