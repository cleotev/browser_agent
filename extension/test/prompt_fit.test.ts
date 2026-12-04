// The fit of the prompt window (spec 17.4, Prompt page, item 7; #332). The furniture is the
// one of the record of #332: a title bar of 32 px and a debugger infobar of 56 px. The page
// runs on the fake clock, so `settle` passes the wait of a check, and each fake chrome call
// takes one real turn, so a flush ends a fit.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { fitPromptWindow } from "../dist/prompt_fit.js";
import { FIT_SETTLE_MS, fitBounds, fitDue } from "../dist/prompt_size.js";
import { bootPage, type FakeChrome, fakeChrome, flush, holdFirst, tick } from "./fake_chrome.ts";
import { FakeDocument, FakePopup, type PopupSize } from "./fake_dom.ts";

const POPUP = 300;
const TITLE_BAR = 32;
const INFOBAR = 56;
const FURNITURE = TITLE_BAR + INFOBAR;
// The heights of the body in the record of #332, the content of the page: a protected prompt
// with a reason, a site prompt, a tab picker with two tabs, and an injection alert above a
// protected prompt.
const PROTECTED = 311;
const SITE = 321;
const PICKER = 333;
const ALERT = 483;
// The window of the record opened at 30 by 320 (its top and height).
const OPEN = { top: 30, height: 320 };
const VIEW = OPEN.height - FURNITURE;
const AREA = { top: 30, height: 1000 };

// The prompt window POPUP as it opened in the record, with `fields` over it, and its page,
// which fits it to the inner box of the scroll part and the answer area (#464). The popup of
// the page follows each update of the window, as in Chrome: the new outer height with the
// same furniture, then the resize event.
function openFit(t: TestContext, fields: object = {}) {
  const { chrome } = bootPage(t, fakeChrome(), true);
  chrome.windows.addPopup(POPUP, fields);
  const doc = new FakeDocument();
  const [inner, answer] = [doc.createElement("div"), doc.createElement("div")];
  const fit = { chrome, popup: new FakePopup(), body: doc.body, inner, answer };
  const update = chrome.windows.update;
  chrome.windows.update = async (windowId: number, properties: { height?: number; top?: number }) => {
    const updated = await update(windowId, properties);
    const { popup } = fit;
    if (properties.height !== undefined) {
      const furniture = popup.outerHeight - popup.innerHeight;
      popup.resized({ outerHeight: properties.height, innerHeight: properties.height - furniture });
    }
    return updated;
  };
  fitPromptWindow(fit.popup, { inner, answer });
  return fit;
}

type Fit = ReturnType<typeof openFit>;

const settle = (t: TestContext) => tick({ t }, FIT_SETTLE_MS);

// The content gets the height `content`, as a prompt splits it: the 24 px padding of the
// body, an answer area of 41 px (one row of buttons, with the border and the padding of the
// area), and the inner box.
function setContent({ inner, answer }: Fit, content: number) {
  answer.boxHeight = Math.min(41, content - 24);
  inner.boxHeight = content - 24 - answer.boxHeight;
}

// The content gets a new height, and the check after it ends.
async function layout(t: TestContext, fit: Fit, content: number) {
  setContent(fit, content);
  fit.popup.bodyResized();
  await settle(t);
}

const sent = (chrome: FakeChrome) => chrome.windows.updates.map(({ properties }) => properties);

// The person or Chrome changes the window: its entry in the fake chrome and the view of its
// page change together.
function changeWindow({ chrome, popup }: Fit, fields: object, size: PopupSize) {
  Object.assign(chrome.windows.entry(POPUP), fields);
  popup.resized(size);
}

// --- The rules

test("fitBounds gives the body height plus the window furniture: 311, 321, 333 and 483 px with 88 px give 399, 409, 421 and 571", () => {
  const fits = [PROTECTED, SITE, PICKER, ALERT].map((content) => fitBounds(content, VIEW, OPEN, AREA));
  assert.deepEqual(fits, [{ height: 399 }, { height: 409 }, { height: 421 }, { height: 571 }]);
  // With no infobar the furniture is the title bar alone.
  assert.deepEqual(fitBounds(PROTECTED, OPEN.height - TITLE_BAR, OPEN, AREA), { height: 343 });
});

test("fitBounds keeps 320 as the least height, also when it shrinks, and gives null for no change", () => {
  assert.equal(fitBounds(24, VIEW, OPEN, AREA), null); // The empty body.
  assert.equal(fitBounds(VIEW, VIEW, OPEN, AREA), null); // It needs 320 exactly.
  assert.deepEqual(fitBounds(VIEW + 1, VIEW, OPEN, AREA), { height: 321 });
  assert.deepEqual(fitBounds(150, ALERT, { top: 30, height: 571 }, AREA), { height: 320 });
  assert.equal(fitBounds(PROTECTED, PROTECTED, { top: 30, height: 399 }, AREA), null);
});

test("fitBounds stops at the work area and moves the window up only so far that its bottom stays in the area", () => {
  const area = { top: 30, height: 600 };
  const low = { top: 300, height: 320 };
  assert.deepEqual(fitBounds(ALERT, VIEW, low, area), { height: 571, top: 59 });
  assert.deepEqual(fitBounds(900, VIEW, low, area), { height: 600, top: 30 });
  // Its bottom is on the edge of the area.
  assert.equal(fitBounds(ALERT, ALERT, { top: 59, height: 571 }, area), null);
  // A window at the top of the area grows down and keeps its top.
  assert.deepEqual(fitBounds(ALERT, VIEW, OPEN, area), { height: 571 });
  // An area lower than 320 wins over the least height.
  assert.deepEqual(fitBounds(ALERT, VIEW, OPEN, { top: 30, height: 300 }), { height: 300 });
});

test("fitDue is true at the first measure, at a new body height at the same width, and at new furniture, and false at a resize by the person", () => {
  const at = (content: number, width = 420, furniture = FURNITURE) => ({ content, width, furniture });
  const rows: [ReturnType<typeof at> | null, ReturnType<typeof at>, boolean, string][] = [
    [null, at(PROTECTED), true, "the first measure"],
    [at(PROTECTED), at(PROTECTED), false, "a fit of our own, or a resize by the person"],
    [at(PROTECTED), at(ALERT), true, "a new body at the same width"],
    [at(PROTECTED), at(340, 360), false, "a new wrap after a width of the person"],
    [at(PROTECTED, 420, TITLE_BAR), at(PROTECTED), true, "the infobar comes"],
    [at(PROTECTED), at(PROTECTED, 420, TITLE_BAR), true, "the infobar goes"],
    [at(PROTECTED), at(PROTECTED, 360), false, "a new width alone"],
  ];
  for (const [last, now, due, name] of rows) assert.equal(fitDue(last, now), due, name);
});

// --- The page

test("the page grows its window to the body after the first paint, with one update of the height and no width", async (t) => {
  const fit = openFit(t);
  await layout(t, fit, 24); // The first measure, before the paint.
  assert.deepEqual(fit.chrome.windows.updates, []);
  await layout(t, fit, PROTECTED);
  await settle(t); // The resize of the fit itself.
  assert.deepEqual(fit.chrome.windows.updates, [{ windowId: POPUP, properties: { height: 399 } }]);
});

test("a burst of body changes in the settle time gives one update with the last height, and a change during a fit gives one more fit after it", async (t) => {
  const fit = openFit(t);
  for (const height of [PROTECTED, SITE, PICKER]) {
    setContent(fit, height);
    fit.popup.bodyResized();
    t.mock.timers.tick(FIT_SETTLE_MS - 1);
    await flush();
  }
  assert.deepEqual(sent(fit.chrome), []);
  t.mock.timers.tick(1);
  await flush();
  assert.deepEqual(sent(fit.chrome), [{ height: 421 }]);

  const gate = holdFirst(fit.chrome.windows, "getCurrent");
  await layout(t, fit, ALERT); // This fit waits in getCurrent.
  await layout(t, fit, SITE);
  await layout(t, fit, PROTECTED);
  gate.resolve();
  await flush();
  await settle(t);
  assert.deepEqual(sent(fit.chrome), [{ height: 421 }, { height: 571 }, { height: 399 }]);
});

// #464: the body of an open window has the height of the view, so the fit reads the inner box
// and the answer area. With the heights of the record of #332 it gives the windows of before,
// and neither the resize of a fit nor a report with the same heights starts a fit.
test("UC31 the fit measures the inner box and the answer area, not the body: 311, 321, 333, and 483 give 399, 409, 421, and 571, and the resize of each fit and a report with the same heights start no second fit", async (t) => {
  const fit = openFit(t);
  for (const content of [PROTECTED, SITE, PICKER, ALERT]) {
    fit.body.boxHeight = fit.popup.innerHeight; // The body has the height of the view.
    await layout(t, fit, content);
    await settle(t); // The resize of the fit.
    fit.popup.bodyResized(); // A report with the same heights.
    await settle(t);
  }
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }, { height: 409 }, { height: 421 }, { height: 571 }]);
});

// The sum is rounded up, not each part: 247 and 41 would give 312.
test("UC31 the fit adds the heights of the two parts, rounds up, and adds the 24 px padding of the body", async (t) => {
  const fit = openFit(t);
  fit.inner.boxHeight = 246.4;
  fit.answer.boxHeight = 40.2;
  fit.popup.bodyResized();
  await settle(t);
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }]);
});

test("the debugger infobar that comes after the open makes the window 56 px taller, and the infobar that goes makes it 56 px shorter", async (t) => {
  const fit = openFit(t);
  fit.popup.innerHeight = OPEN.height - TITLE_BAR; // No infobar at the open.
  await layout(t, fit, PROTECTED);
  // The view loses or gets the infobar, and the window keeps its height.
  fit.popup.resized({ innerHeight: fit.popup.innerHeight - INFOBAR });
  await settle(t);
  fit.popup.resized({ innerHeight: fit.popup.innerHeight + INFOBAR });
  await settle(t);
  assert.deepEqual(sent(fit.chrome), [{ height: 343 }, { height: 399 }, { height: 343 }]);
});

test("a resize by the person gets no fit, and the next new body at the same width fits again", async (t) => {
  const fit = openFit(t);
  await layout(t, fit, PROTECTED);
  // A resize by the person changes the window and its view by one amount.
  changeWindow(fit, { height: 499 }, { outerHeight: 499, innerHeight: 411 });
  await settle(t);
  // A narrower window wraps the body to a new height.
  changeWindow(fit, {}, { innerWidth: 360 });
  await layout(t, fit, 340);
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }]);
  await layout(t, fit, ALERT);
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }, { height: 571 }]);
});

test("a window that the person maximized or made full screen, and a page that is not in a popup window, get no fit", async (t) => {
  const fit = openFit(t);
  const kept = { type: "popup", state: "normal" };
  for (const window of [{ state: "maximized" }, { state: "fullscreen" }, { state: "locked-fullscreen" }, { type: "normal" }]) {
    Object.assign(fit.chrome.windows.entry(POPUP), kept, window);
    await layout(t, fit, PROTECTED);
  }
  assert.deepEqual(sent(fit.chrome), []);
  // The same page in a popup window in the state normal fits.
  Object.assign(fit.chrome.windows.entry(POPUP), kept);
  await layout(t, fit, PROTECTED);
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }]);
});

test("a new body in a maximized window fits when the person restores the window, and a restore with the same body keeps the size", async (t) => {
  const fit = openFit(t);
  await layout(t, fit, PROTECTED);
  const maximize = () => changeWindow(fit, { state: "maximized" }, { innerWidth: 1200, outerHeight: 1000, innerHeight: 912 });
  maximize();
  await layout(t, fit, 200); // The new body wraps at the maximized width.
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }]);
  // The restore gives the bounds of before, and the new body wraps at 420 again.
  changeWindow(fit, { state: "normal" }, { innerWidth: 420, outerHeight: 399, innerHeight: 311 });
  await layout(t, fit, ALERT);
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }, { height: 571 }]);

  // The same body before and after a maximize gets no fit at the restore.
  maximize();
  await layout(t, fit, 300);
  changeWindow(fit, { state: "normal" }, { innerWidth: 420, outerHeight: 571, innerHeight: 483 });
  await layout(t, fit, ALERT);
  assert.equal(sent(fit.chrome).length, 2);
});

test("a fit that Chrome refused is due again at the next trigger", async (t) => {
  const fit = openFit(t);
  fit.chrome.windows.failNext("update", "Invalid value for bounds.");
  await layout(t, fit, PROTECTED);
  assert.deepEqual(fit.chrome.windows.entry(POPUP), { id: POPUP, type: "popup", focused: true, state: "normal", ...OPEN });
  fit.popup.resized({});
  await settle(t);
  assert.deepEqual(sent(fit.chrome), [{ height: 399 }, { height: 399 }]);
  assert.equal(fit.chrome.windows.entry(POPUP).height, 399);
});

// That the answer area stays in view in such a window comes from the stylesheet (pages.test.ts)
// and from the rows D1-long-window and D1-zoom-window (#464): the fake has no layout.
test("a content taller than the work area gets the height of the area, and the window moves up to its top", async (t) => {
  const fit = openFit(t, { top: 300 });
  fit.popup.screen = { availTop: 40, availHeight: 700 };
  await layout(t, fit, 900);
  assert.deepEqual(sent(fit.chrome), [{ height: 700, top: 40 }]);
  // A screen with no availTop has its area from 0.
  fit.popup.screen = { availHeight: 700 };
  await layout(t, fit, 950);
  assert.deepEqual(sent(fit.chrome).at(-1), { height: 700, top: 0 });
});
