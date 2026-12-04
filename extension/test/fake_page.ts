// A fake layout of the documents of one tab for the act tests (#131): the boxes, the
// scroll offset, and the hit map of each session, scroll boxes (#180), DOM.describeNode
// with shadow roots and slots (#164), the wheel, and DOMSnapshot.captureSnapshot
// (#255). The name has no .test suffix, so
// the test glob skips this file. Boxes are in document coordinates, and a later node
// paints over an earlier one. The Chrome texts of the failures are those of
// cdp_errors.ts.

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
  kids?: number[]; // Child backend ids, for describeNode with a depth.
  shadow?: number; // The backend id of the shadow root of a host (a node named "#document-fragment").
  rootType?: string; // The shadowRootType of a shadow root node ("user-agent", "open"); absent by default.
  slotted?: number[]; // The backend ids that a SLOT holds (`distributedNodes`).
  frameId?: string; // A frame owner.
  inFrame?: string; // The frame that DOM.getNodeForLocation names for the node, FRAME by default.
  // The backend of the scroll box that clips the node: the scrollTop of that box moves
  // the node up, and a hit needs a point in the box too.
  scroller?: number;
  scrollTop?: number; // The scroll offset of a scroll box.
  inputValue?: string; // The value of a field, which the snapshot reply holds as Chrome's does.
};

export type FakeDoc = {
  width: number; // The viewport, in CSS pixels.
  height: number;
  scrollX?: number;
  scrollY?: number;
  docWidth?: number; // The scroll limits, the viewport by default.
  docHeight?: number;
  nodes: FakeNode[];
  url?: string; // The documentURL of the snapshot, "" by default.
  base?: string; // The baseURL of the snapshot, the url by default.
  frameId?: string; // The frameId of the snapshot document.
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
  // A box of a node moved by the scroll of its scroll box, in document coordinates.
  const scrolled = (doc: FakeDoc, node: FakeNode, [x, y, width, height]: Box): Box => {
    const top = node.scroller === undefined ? 0 : (nodeOf(doc, node.scroller).scrollTop ?? 0);
    return [x, y - top, width, height];
  };
  const contains = ([x, y, width, height]: Box, px: number, py: number) => px >= x && px < x + width && py >= y && py < y + height;
  const holds = ([x, y, width, height]: Box, [ix, iy, iw, ih]: Box) => ix >= x && iy >= y && ix + iw <= x + width && iy + ih <= y + height;
  const middle = ([, y, , height]: Box) => y + height / 2;
  const scrollTo = (doc: FakeDoc, x: number, y: number) => {
    doc.scrollX = Math.max(0, Math.min(x, (doc.docWidth ?? doc.width) - doc.width));
    doc.scrollY = Math.max(0, Math.min(y, (doc.docHeight ?? doc.height) - doc.height));
  };
  const nameOf = (node: FakeNode) => node.name ?? "DIV";
  const attrsOf = (node: FakeNode) => node.attrList ?? Object.entries(node.attrs ?? {}).flat();
  const backendNode = (node: FakeNode) => ({ backendNodeId: node.backend, nodeName: nameOf(node) });
  // The children to `depth`, as Chrome gives them: none with no depth (verified live, #458,
  // where the CDP docs say 1), -1 for all. A shadow root comes at each depth, with its
  // children to the depth below.
  const describe = (doc: FakeDoc, node: FakeNode, depth: number): object => ({
    ...backendNode(node),
    ...(node.text === undefined ? {} : { nodeValue: node.text }),
    ...(node.rootType === undefined ? {} : { shadowRootType: node.rootType }),
    attributes: attrsOf(node),
    ...(node.frameId === undefined ? {} : { frameId: node.frameId }),
    ...(node.slotted === undefined ? {} : { distributedNodes: node.slotted.map((id) => backendNode(nodeOf(doc, id))) }),
    ...(depth === 0 || node.kids === undefined
      ? {}
      : { children: node.kids.map((kid) => describe(doc, nodeOf(doc, kid), depth - 1)) }),
    ...(node.shadow === undefined ? {} : { shadowRoots: [describe(doc, nodeOf(doc, node.shadow), depth === 0 ? 0 : depth - 1)] }),
  });
  const results = chrome.debugger.results;

  results.set("DOM.getBoxModel", ({ sessionId }: any, { backendNodeId }: any) => {
    const doc = docOf(sessionId);
    const node = nodeOf(doc, backendNodeId);
    if (!node.box) throw chromeFailure("Could not compute box model.", "json");
    const border = view(doc, scrolled(doc, node, node.box));
    const content = view(doc, scrolled(doc, node, node.content ?? node.box));
    return { model: { content: quad(content), padding: quad(border), border: quad(border), margin: quad(border), width: border[2], height: border[3] } };
  });

  results.set("DOM.getNodeForLocation", ({ sessionId }: any, { x, y }: any) => {
    const doc = docOf(sessionId);
    const hit = doc.nodes.findLast(
      (node) =>
        node.box &&
        contains(scrolled(doc, node, node.box), x, y) &&
        (node.scroller === undefined || contains(nodeOf(doc, node.scroller).box!, x, y)),
    );
    if (hit === undefined) throw chromeFailure("No node found at given location", "json");
    return { backendNodeId: hit.backend, frameId: hit.inFrame ?? "FRAME" };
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

  // The largest scrollTop of a scroll box: how far the lowest node that it clips ends
  // below the bottom of the box.
  const maxScrollTop = (doc: FakeDoc, scroller: FakeNode): number => {
    const [, top, , height] = scroller.box!;
    const bottoms = doc.nodes.filter((node) => node.scroller === scroller.backend && node.box).map(({ box }) => box![1] + box![3]);
    return Math.max(0, ...bottoms.map((bottom) => bottom - top - height));
  };

  // If needed: a node that its scroll box does not hold goes to the middle of the box, as
  // far as the box scrolls, then a node that the viewport does not hold goes to its
  // center. Chrome aligns a node that is partly in view to the nearest edge instead; the
  // fake does not have that case.
  results.set("DOM.scrollIntoViewIfNeeded", ({ sessionId }: any, { backendNodeId }: any) => {
    const doc = docOf(sessionId);
    const node = nodeOf(doc, backendNodeId);
    if (!node.box) return {};
    if (node.scroller !== undefined) {
      const scroller = nodeOf(doc, node.scroller);
      const inBox = scrolled(doc, node, node.box);
      if (!holds(scroller.box!, inBox)) {
        const wanted = (scroller.scrollTop ?? 0) + middle(inBox) - middle(scroller.box!);
        scroller.scrollTop = Math.max(0, Math.min(wanted, maxScrollTop(doc, scroller)));
      }
    }
    const box = scrolled(doc, node, node.box);
    if (!holds([0, 0, doc.width, doc.height], view(doc, box))) {
      scrollTo(doc, box[0] + box[2] / 2 - doc.width / 2, box[1] + box[3] / 2 - doc.height / 2);
    }
    return {};
  });

  // One document of the session, as Chrome gives it with `computedStyles: []` (the J6 record of
  // #244): a document node, then each node in page order, a kid and a shadow root after its
  // parent, with the parent links, the node names, the attributes, the backend node ids, and the
  // value of a field in `inputValue`. A node that no node holds is a child of the document. Each
  // text is an index into `strings`.
  results.set("DOMSnapshot.captureSnapshot", ({ sessionId }: any) => {
    const doc = docOf(sessionId);
    const strings: string[] = [];
    const at = (value: string) => {
      const index = strings.indexOf(value);
      return index >= 0 ? index : strings.push(value) - 1;
    };
    const nodes = {
      parentIndex: [] as number[],
      nodeType: [] as number[],
      nodeName: [] as number[],
      nodeValue: [] as number[],
      backendNodeId: [] as number[],
      attributes: [] as number[][],
      inputValue: { index: [] as number[], value: [] as number[] },
    };
    const add = (parent: number, type: number, name: string, backend: number, attributes: string[], node?: FakeNode) => {
      const index = nodes.backendNodeId.length;
      nodes.parentIndex.push(parent);
      nodes.nodeType.push(type);
      nodes.nodeName.push(at(name));
      nodes.nodeValue.push(node?.text === undefined ? -1 : at(node.text));
      nodes.backendNodeId.push(backend);
      nodes.attributes.push(attributes.map(at));
      if (node?.inputValue !== undefined) {
        nodes.inputValue.index.push(index);
        nodes.inputValue.value.push(at(node.inputValue));
      }
      return index;
    };
    const held = new Set(doc.nodes.flatMap((node) => [...(node.kids ?? []), ...(node.shadow === undefined ? [] : [node.shadow])]));
    const visit = (node: FakeNode, parent: number) => {
      const name = nameOf(node);
      const type = name === "#text" ? 3 : name === "#document-fragment" ? 11 : 1;
      const index = add(parent, type, name, node.backend, attrsOf(node), node);
      if (node.shadow !== undefined) visit(nodeOf(doc, node.shadow), index);
      for (const kid of node.kids ?? []) visit(nodeOf(doc, kid), index);
    };
    const root = add(-1, 9, "#document", 1, []);
    for (const node of doc.nodes) if (!held.has(node.backend)) visit(node, root);
    const url = doc.url ?? "";
    return {
      documents: [{ documentURL: at(url), baseURL: at(doc.base ?? url), frameId: at(doc.frameId ?? ""), nodes, layout: {}, textBoxes: {} }],
      strings,
    };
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
