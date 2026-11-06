// A small DOM for page tests. It has no parser, and innerHTML throws, so markup in
// a value can only ever be text here. The name has no .test suffix, so the test
// glob skips this file.

type Listener = (event: { target: FakeElement }) => void;
type Child = FakeElement | string;

export class FakeElement {
  tag: string;
  className = "";
  scrollTop = 0;
  nodes: Child[] = [];
  #listeners = new Map<string, Listener[]>();

  constructor(tag: string) {
    this.tag = tag;
  }

  get textContent(): string {
    return this.nodes.map((node) => (typeof node === "string" ? node : node.textContent)).join("");
  }

  set textContent(text: string) {
    this.nodes = text === "" ? [] : [String(text)];
  }

  set innerHTML(_: string) {
    throw new Error("innerHTML is not allowed");
  }

  set outerHTML(_: string) {
    throw new Error("outerHTML is not allowed");
  }

  append(...nodes: Child[]) {
    this.nodes.push(...nodes);
  }

  replaceChildren(...nodes: Child[]) {
    this.nodes = nodes;
  }

  addEventListener(type: string, listener: Listener) {
    this.#listeners.set(type, [...(this.#listeners.get(type) ?? []), listener]);
  }

  click() {
    for (const listener of this.#listeners.get("click") ?? []) listener({ target: this });
  }
}

export class FakeDocument {
  body = new FakeElement("body");

  createElement(tag: string) {
    return new FakeElement(tag);
  }
}

function elements(root: FakeElement): FakeElement[] {
  const below = root.nodes.filter((node) => typeof node !== "string");
  return [root, ...below.flatMap(elements)];
}

export function find(root: FakeElement, tag: string, text: string) {
  return elements(root).find((element) => element.tag === tag && element.textContent === text);
}

export function findAll(root: FakeElement, tag: string) {
  return elements(root).filter((element) => element.tag === tag);
}

// Each piece of text in page order.
export function textsOf(root: FakeElement): string[] {
  return root.nodes.flatMap((node) => (typeof node === "string" ? [node] : textsOf(node)));
}

export function allTags(root: FakeElement): string[] {
  return elements(root).map((element) => element.tag);
}
