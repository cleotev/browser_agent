// A small DOM for page tests. It has no parser, and innerHTML throws, so markup in
// a value can only ever be text here. The name has no .test suffix, so the test
// glob skips this file.

type Listener = (event: { target: FakeElement }) => void;
type Child = FakeElement | string;

export class FakeElement {
  tag: string;
  namespaceURI: string | null = null; // Set for an element of createElementNS, as an SVG icon.
  className = "";
  scrollTop = 0;
  nodes: Child[] = [];
  // The form control fields that the pages set as properties.
  value = "";
  checked = false;
  disabled = false;
  type = "";
  name = "";
  id = "";
  htmlFor = "";
  ownerDocument: FakeDocument;
  #listeners = new Map<string, Listener[]>();
  #attributes = new Map<string, string>();

  // Not a parameter property: node strips types only, and has no transform for one.
  constructor(tag: string, ownerDocument: FakeDocument) {
    this.tag = tag;
    this.ownerDocument = ownerDocument;
  }

  setAttribute(name: string, value: string) {
    this.#attributes.set(name, String(value));
  }

  getAttribute(name: string): string | null {
    return this.#attributes.get(name) ?? null;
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

  // Runs the listeners of one event type.
  fire(type: string) {
    for (const listener of this.#listeners.get(type) ?? []) listener({ target: this });
  }

  // As in Chrome: a disabled control takes no click, a label passes its click on to
  // its control, and a radio checks itself and unchecks the others of its name
  // before the click listeners run, then fires input and change if it changed. The
  // radio group and the htmlFor target come from the attached tree only, so an
  // element that a repaint dropped is never found.
  click() {
    if (this.disabled) return;
    if (this.tag === "input" && this.type === "radio") {
      const changed = !this.checked;
      for (const other of elements(this.ownerDocument.body)) {
        if (other !== this && other.type === "radio" && other.name === this.name) other.checked = false;
      }
      this.checked = true;
      this.fire("click");
      if (changed) {
        this.fire("input");
        this.fire("change");
      }
      return;
    }
    this.fire("click");
    if (this.tag === "label") this.#control()?.click();
  }

  #control(): FakeElement | undefined {
    if (this.htmlFor !== "") return elements(this.ownerDocument.body).find(({ id }) => id === this.htmlFor);
    return elements(this).find(({ tag }) => tag === "input");
  }
}

export class FakeDocument {
  body = new FakeElement("body", this);

  createElement(tag: string) {
    return new FakeElement(tag, this);
  }

  createElementNS(namespaceURI: string, tag: string) {
    const element = new FakeElement(tag, this);
    element.namespaceURI = namespaceURI;
    return element;
  }
}

// What a person's typing does: a new value, then one input event. A disabled field
// takes no typing.
export function typeInto(input: FakeElement, value: string) {
  if (input.disabled) return;
  input.value = value;
  input.fire("input");
}

// root and every element below it, in page order.
export function elements(root: FakeElement): FakeElement[] {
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

// Each child of root as "tag", or "tag.class".
export function shape(root: FakeElement): string[] {
  return root.nodes.map((node) => {
    const { tag, className } = node as FakeElement;
    return className === "" ? tag : `${tag}.${className}`;
  });
}

export function allTags(root: FakeElement): string[] {
  return elements(root).map((element) => element.tag);
}
