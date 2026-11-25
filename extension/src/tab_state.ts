// The CDP state of each attached tab, in worker memory. A new link makes the state,
// and resetTab drops it, so the next attach starts clean (spec 17.3, Reset). A leaf
// module: cdp.ts writes it, and the tool handlers read it. The exceptions are the
// shot, which screenshot writes through keepShot, and the stored tree, which tree.ts
// writes through keepTree.

import type { RefTable } from "./tree.js"; // Type only, so no cycle at run time.

// A frame session from Target.attachedToTarget (spec 17.3, Frames). `on` holds the
// commands that are on in that session, and the send of cdp.ts reads it, so no
// enable goes twice (18.1, rule 3). `parent` is the frame session that reported it,
// absent when the top session reported it. The url is in the frame map. `frameId` is
// the target id, which is the id of the frame of an OOPIF.
export interface FrameSession {
  on: Set<string>;
  parent?: string;
  frameId: string;
}

// One frame of the tab. `sessionId` is absent for a frame of the top session.
// `loaderId` comes only from Page.frameNavigated.
export interface FrameInfo {
  url: string;
  loaderId?: string;
  parentId?: string;
  sessionId?: string;
}

// The last screenshot of the tab, for the point rule of D42 (spec 17.3, Tool inputs,
// field rule 2). `scale` is s, the image pixels for each CSS pixel, and `width` and
// `height` are the image size. `loaderId` is the top document's at the screenshot.
export interface Shot {
  scale: number;
  width: number;
  height: number;
  loaderId?: string;
}

export interface TabState {
  client: string; // The client whose call made the link.
  on: Set<string>; // The commands that are on in the top session.
  sessions: Map<string, FrameSession>;
  frames: Map<string, FrameInfo>;
  frameEvents: number;
  // The frame of the last Page.frameNavigated of the top session with no parent. The
  // newest one counts, because an old entry of a top frame can stay in the frame map.
  topFrameId?: string;
  // The Date.now() at that Page.frameNavigated: the commit of the top document, as the
  // worker saw it (input.ts, inputReady).
  topCommittedAt?: number;
  shot?: Shot;
  tree?: RefTable; // The stored tree of this link (spec 17.3, Refs).
}

const states = new Map<number, TabState>();

export function createState(tabId: number, client: string): TabState {
  const state: TabState = {
    client,
    on: new Set(),
    sessions: new Map(),
    frames: new Map(),
    frameEvents: 0,
  };
  states.set(tabId, state);
  return state;
}

export function stateOf(tabId: number): TabState | undefined {
  return states.get(tabId);
}

export function dropState(tabId: number): void {
  states.delete(tabId);
}

export function frameSession(tabId: number, sessionId: string): FrameSession | undefined {
  return states.get(tabId)?.sessions.get(sessionId);
}

// The frame session of an out-of-process frame, by its frame id (the target id): the
// session whose root is that frame.
export function sessionOfFrame(tabId: number, frameId: string): string | undefined {
  for (const [sessionId, frame] of states.get(tabId)?.sessions ?? []) {
    if (frame.frameId === frameId) return sessionId;
  }
  return undefined;
}

// The tab has a frame session, as each frame of another site has (the I3 record).
export function hasFrameSessions(tabId: number): boolean {
  return (states.get(tabId)?.sessions.size ?? 0) > 0;
}

// The commands that are on in the top session, or in a frame session.
export function enabledIn(tabId: number, sessionId?: string): Set<string> | undefined {
  const state = states.get(tabId);
  return sessionId === undefined ? state?.on : state?.sessions.get(sessionId)?.on;
}

export function frameOf(tabId: number, frameId: string): FrameInfo | undefined {
  return states.get(tabId)?.frames.get(frameId);
}

// The loader id of a frame, or of the top document with no `frameId`. It is absent
// until a Page.frameNavigated of that frame since the attach, and the attach starts a
// new state, so absent still names one document.
export function loaderIn(state: TabState, frameId?: string): string | undefined {
  const id = frameId ?? state.topFrameId;
  return id === undefined ? undefined : state.frames.get(id)?.loaderId;
}

// The time of the commit of the top document since the attach, or undefined for a document
// that committed before it.
export function topCommittedAt(tabId: number): number | undefined {
  return states.get(tabId)?.topCommittedAt;
}

export function topLoaderId(tabId: number): string | undefined {
  const state = states.get(tabId);
  return state === undefined ? undefined : loaderIn(state);
}

// The shot goes only to the state of the link that took it. A tab that lost that link
// during the call keeps nothing, also when a newer link has a new state.
export function keepShot(tabId: number, state: TabState | undefined, shot: Shot): void {
  if (state !== undefined && states.get(tabId) === state) state.shot = shot;
}

// The same rule for the stored tree. False means that the link is gone.
export function keepTree(tabId: number, state: TabState | undefined, tree: RefTable): boolean {
  if (state === undefined || states.get(tabId) !== state) return false;
  state.tree = tree;
  return true;
}

// The last screenshot of the tab, only while its document is the top document.
export function shotOf(tabId: number): Shot | undefined {
  const shot = states.get(tabId)?.shot;
  return shot !== undefined && shot.loaderId === topLoaderId(tabId) ? shot : undefined;
}

// The count of Page.frameNavigated, Page.frameStartedLoading, and Page.loadEventFired
// from every session of the tab. A reset starts it again at 0, so a reader compares
// two reads for a difference.
export function frameEventCount(tabId: number): number {
  return states.get(tabId)?.frameEvents ?? 0;
}
