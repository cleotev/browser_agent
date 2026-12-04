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
  boxHeight = 0; // The height that getBoundingClientRect gives. The fake has no layout.
  #listeners = new Map<string, Listener[]>();
  #attributes = new Map<string, string>();
  // Private, so deepEqual does not walk up the tree and loop.
  #parent: FakeElement | null = null;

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

  getBoundingClientRect() {
    return { height: this.boxHeight };
  }

  get textContent(): string {
    return this.nodes.map((node) => (typeof node === "string" ? node : node.textContent)).join("");
  }

  set textContent(text: string) {
    this.#release();
    this.nodes = text === "" ? [] : [String(text)];
  }

  get parentNode(): FakeElement | null {
    return this.#parent;
  }

  get lastElementChild(): FakeElement | null {
    return (this.nodes.findLast((node) => typeof node !== "string") as FakeElement | undefined) ?? null;
  }

  set innerHTML(_: string) {
    throw new Error("innerHTML is not allowed");
  }

  set outerHTML(_: string) {
    throw new Error("outerHTML is not allowed");
  }

  append(...nodes: Child[]) {
    this.#adopt(nodes);
    this.nodes.push(...nodes);
  }

  replaceChildren(...nodes: Child[]) {
    this.#release();
    this.#adopt(nodes);
    this.nodes = nodes;
  }

  // As in Chrome, an element is in one place only: each element of `nodes` leaves the
  // children of its parent, also of this element, so an append moves it to the end.
  #adopt(nodes: Child[]) {
    for (const node of nodes) {
      if (typeof node === "string") continue;
      const parent = node.#parent;
      if (parent !== null) parent.nodes = parent.nodes.filter((child) => child !== node);
      node.#parent = this;
    }
  }

  // The children leave this element.
  #release() {
    for (const node of this.nodes) if (typeof node !== "string") node.#parent = null;
  }

  // A bare tag name only: the fake has no selector parser.
  querySelectorAll(selector: string): FakeElement[] {
    if (!/^[a-z][a-z0-9]*$/.test(selector)) throw new Error(`querySelectorAll takes a tag name, not ${selector}`);
    return elements(this).slice(1).filter(({ tag }) => tag === selector);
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

type Report = () => void;
export type PopupSize = { outerHeight?: number; innerHeight?: number; innerWidth?: number };

// The window of a page in the prompt window, for the fit of #332. It starts as the window of
// the record of #332: 420 by 320, with 32 px of title bar and 56 px of debugger infobar.
// Unlike Chrome's, its ResizeObserver reports only when a test calls bodyResized, not when
// it starts to observe, so a test sets the heights of the parts first (#464).
export class FakePopup {
  innerWidth = 420;
  innerHeight = 232;
  outerHeight = 320;
  screen: { availTop?: number; availHeight: number } = { availTop: 30, availHeight: 1000 };
  observed: FakeElement[] = []; // The targets of observe, in order.
  ResizeObserver: new (report: Report) => { observe(target: FakeElement): void };
  #reports: Report[] = [];
  #resizes: Report[] = [];

  constructor() {
    const reports = this.#reports;
    const observed = this.observed;
    this.ResizeObserver = class {
      #report: Report;

      constructor(report: Report) {
        this.#report = report;
      }

      observe(target: FakeElement) {
        observed.push(target);
        reports.push(this.#report);
      }
    };
  }

  addEventListener(type: string, listener: Report) {
    if (type === "resize") this.#resizes.push(listener);
  }

  // A new layout of the page: each observer reports.
  bodyResized() {
    for (const report of this.#reports) report();
  }

  // New sizes of the view or of the window, then the resize event.
  resized(size: PopupSize) {
    Object.assign(this, size);
    for (const listener of this.#resizes) listener();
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
