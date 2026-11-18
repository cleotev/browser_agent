// A fake layout of the documents of one tab for the act tests (#131): the boxes, the
// scroll offset, and the hit map of each session, DOM.describeNode, and the wheel. The
// name has no .test suffix, so the test glob skips this file. Boxes are in document
// coordinates, and a later node paints over an earlier one. The Chrome texts of the
// failures are those of cdp_errors.ts.

import type { FakeChrome } from "./fake_chrome.ts";
import { chromeFailure } from "./support.ts";

export type Box = [x: number, y: number, width: number, height: number];

export type FakeNode = {
  backend: number;
  box?: Box | null; // null: no layout. Absent: no box and no hit.
  content?: Box; // The content box, else the box.
  name?: string; // The node name, "DIV" by default.
  attrs?: Record<string, string>;
  attrList?: string[]; // The flat attribute list in place of attrs, for a list that names one attribute twice.
  text?: string; // The nodeValue of a text node (name "#text").
  kids?: number[]; // Child backend ids, for describeNode with depth -1.
  frameId?: string; // A frame owner.
};

export type FakeDoc = {
  width: number; // The viewport, in CSS pixels.
  height: number;
  scrollX?: number;
  scrollY?: number;
  docWidth?: number; // The scroll limits, the viewport by default.
  docHeight?: number;
  nodes: FakeNode[];
};

export type PageOptions = {
  wheel?: boolean; // False: a wheel event scrolls nothing.
  dpr?: number;
  onMouse?: (params: any) => void;
};

const SESSION = (sessionId?: string) => sessionId ?? "top";

function quad([x, y, width, height]: Box): number[] {
  return [x, y, x + width, y, x + width, y + height, x, y + height];
}

// fakePage answers the DOM, Page, and Input commands of act for each document, by
// session id and "top". The objects are read at each call, so a test can change them.
export function fakePage(chrome: FakeChrome, docs: Record<string, FakeDoc>, options: PageOptions = {}) {
  const docOf = (sessionId?: string) => {
    const doc = docs[SESSION(sessionId)];
    if (doc === undefined) throw new Error(`no fake document for ${SESSION(sessionId)}`);
    return doc;
  };
  const nodeOf = (doc: FakeDoc, backend: number) => {
    const node = doc.nodes.find((entry) => entry.backend === backend);
    if (node === undefined) throw chromeFailure("No node found for given backend id", "json");
    return node;
  };
  const view = (doc: FakeDoc, [x, y, width, height]: Box): Box => [x - (doc.scrollX ?? 0), y - (doc.scrollY ?? 0), width, height];
  const scrollTo = (doc: FakeDoc, x: number, y: number) => {
    doc.scrollX = Math.max(0, Math.min(x, (doc.docWidth ?? doc.width) - doc.width));
    doc.scrollY = Math.max(0, Math.min(y, (doc.docHeight ?? doc.height) - doc.height));
  };
  const describe = (doc: FakeDoc, node: FakeNode, depth: number): object => ({
    backendNodeId: node.backend,
    nodeName: node.name ?? "DIV",
    ...(node.text === undefined ? {} : { nodeValue: node.text }),
    attributes: node.attrList ?? Object.entries(node.attrs ?? {}).flat(),
    ...(node.frameId === undefined ? {} : { frameId: node.frameId }),
    ...(depth === 0 || node.kids === undefined
      ? {}
      : { children: node.kids.map((kid) => describe(doc, nodeOf(doc, kid), depth - 1)) }),
  });
  const results = chrome.debugger.results;

  results.set("DOM.getBoxModel", ({ sessionId }: any, { backendNodeId }: any) => {
    const doc = docOf(sessionId);
    const node = nodeOf(doc, backendNodeId);
    if (!node.box) throw chromeFailure("Could not compute box model.", "json");
    const border = view(doc, node.box);
    const content = view(doc, node.content ?? node.box);
    return { model: { content: quad(content), padding: quad(border), border: quad(border), margin: quad(border), width: border[2], height: border[3] } };
  });

  results.set("DOM.getNodeForLocation", ({ sessionId }: any, { x, y }: any) => {
    const doc = docOf(sessionId);
    const hit = doc.nodes.findLast(
      ({ box }) => box && x >= box[0] && x < box[0] + box[2] && y >= box[1] && y < box[1] + box[3],
    );
    if (hit === undefined) throw chromeFailure("No node found at given location", "json");
    return { backendNodeId: hit.backend, frameId: "FRAME" };
  });

  results.set("DOM.describeNode", ({ sessionId }: any, { backendNodeId, depth = 0 }: any) => {
    const doc = docOf(sessionId);
    return { node: describe(doc, nodeOf(doc, backendNodeId), depth) };
  });

  // The node must be in the document of the session (#133: a frame node gets its focus
  // in the frame session).
  results.set("DOM.focus", ({ sessionId }: any, { backendNodeId }: any) => {
    nodeOf(docOf(sessionId), backendNodeId);
    return {};
  });

  results.set("DOM.scrollIntoViewIfNeeded", ({ sessionId }: any, { backendNodeId }: any) => {
    const doc = docOf(sessionId);
    const { box } = nodeOf(doc, backendNodeId);
    if (box) scrollTo(doc, box[0] + box[2] / 2 - doc.width / 2, box[1] + box[3] / 2 - doc.height / 2);
    return {};
  });

  results.set("Page.getLayoutMetrics", ({ sessionId }: any) => {
    const doc = docOf(sessionId);
    const viewport = { pageX: doc.scrollX ?? 0, pageY: doc.scrollY ?? 0, clientWidth: doc.width, clientHeight: doc.height };
    return {
      cssLayoutViewport: viewport,
      cssVisualViewport: viewport,
      visualViewport: { clientWidth: doc.width * (options.dpr ?? 2) },
    };
  });

  results.set("Page.captureScreenshot", () => ({ data: "iVBORw0KGgo=" }));

  results.set("Input.dispatchMouseEvent", (_target: any, params: any) => {
    options.onMouse?.(params);
    if (params.type === "mouseWheel" && options.wheel !== false) {
      const top = docOf();
      scrollTo(top, (top.scrollX ?? 0) + params.deltaX, (top.scrollY ?? 0) + params.deltaY);
    }
    return {};
  });
}
