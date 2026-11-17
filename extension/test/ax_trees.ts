// Builders of AX trees for the read tests (#129). The name has no .test suffix, so the
// test glob skips this file. The form follows the Chrome 156 capture in
// fixtures/ax_contenteditable.json: an ARIA role has the type `role` and a Chrome role
// (a capital first letter) the type `internalRole`, each node has a backend node id,
// and the root is a RootWebArea with a `url` property. `nodes` comes out breadth-first,
// as Blink emits it (from source, not tested live), so it is not in page order.

import type { FakeChrome } from "./fake_chrome.ts";

export const TREE = "Accessibility.getFullAXTree";
export const PAGE_URL = "http://127.0.0.1:8765/m2/click.html";
export const FRAME_URL = "http://localhost:8766/m2/frame.html";

export type Prop = { name: string; value: { type: string; value: unknown } };

export type Shape = {
  role: string;
  name?: string;
  value?: unknown;
  valueType?: string; // The type of `value`, else from its JS type.
  backend?: number | null; // Absent: the node id as a number. null: no backend node id.
  ignored?: boolean;
  props?: Prop[];
  kids?: Shape[];
};

export type AxReply = { nodes?: unknown };

// A reply of one session: a shape, a whole reply, or a function of the params that
// gives either one or a promise of it.
export type SessionTree = Shape | AxReply | ((params: unknown) => Shape | AxReply | Promise<Shape | AxReply>);

function typeOf(value: unknown): string {
  if (typeof value === "boolean") return "booleanOrUndefined";
  return typeof value === "number" ? "number" : "string";
}

export function node(role: string, opts: Omit<Shape, "role"> = {}): Shape {
  return { role, ...opts };
}

export function buttons(...names: string[]): Shape[] {
  return names.map((name) => node("button", { name }));
}

// A property, as `prop("checked", "mixed", "tristate")`. The type defaults to the
// one of the capture for a boolean, a number, or a string.
export function prop(name: string, value: unknown, type?: string): Prop {
  return { name, value: { type: type ?? typeOf(value), value } };
}

export function rootAt(url: string, ...kids: Shape[]): Shape {
  return { role: "RootWebArea", name: "LBA page", props: [prop("url", url)], kids };
}

// The root of the top document, at PAGE_URL.
export function root(...kids: Shape[]): Shape {
  return rootAt(PAGE_URL, ...kids);
}

function axNode(shape: Shape, nodeId: string, parentId: string | undefined, childIds: string[]) {
  const { role, name, value, valueType, backend, ignored = false, props } = shape;
  return {
    nodeId,
    ignored,
    role: { type: /^[A-Z]/.test(role) ? "internalRole" : "role", value: role },
    ...(name === undefined ? {} : { name: { type: "computedString", value: name } }),
    ...(value === undefined ? {} : { value: { type: valueType ?? typeOf(value), value } }),
    ...(props === undefined ? {} : { properties: props }),
    ...(parentId === undefined ? {} : { parentId }),
    childIds,
    ...(backend === null ? {} : { backendDOMNodeId: backend ?? Number(nodeId) }),
  };
}

// The node ids are "1", "2", ... in breadth-first order. The queue keeps a deep shape
// off the call stack.
export function treeOf(top: Shape): { nodes: ReturnType<typeof axNode>[] } {
  const nodes: ReturnType<typeof axNode>[] = [];
  const queue: { shape: Shape; nodeId: string; parentId?: string }[] = [{ shape: top, nodeId: "1" }];
  let count = 1;
  for (const { shape, nodeId, parentId } of queue) {
    const kids = (shape.kids ?? []).map((kid) => ({ shape: kid, nodeId: String(++count), parentId: nodeId }));
    queue.push(...kids);
    nodes.push(axNode(shape, nodeId, parentId, kids.map((kid) => kid.nodeId)));
  }
  return { nodes };
}

function replyOf(tree: Shape | AxReply | undefined): AxReply {
  if (tree === undefined) return { nodes: [] };
  return "role" in tree ? treeOf(tree as Shape) : tree;
}

// The tree of each session for Accessibility.getFullAXTree, by session id, and "top"
// for the top session. A session with no entry reads an empty tree. The object is read
// at each call, so a test can change an entry between reads.
export function setTrees(chrome: FakeChrome, trees: Record<string, SessionTree>): void {
  chrome.debugger.results.set(TREE, async (target: { sessionId?: string }, params: unknown) => {
    const tree = trees[target.sessionId ?? "top"];
    return replyOf(typeof tree === "function" ? await tree(params) : tree);
  });
}
