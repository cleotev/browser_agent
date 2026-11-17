// The CDP state of each attached tab, in worker memory. A new link makes the state,
// and resetTab drops it, so the next attach starts clean (spec 17.3, Reset). A leaf
// module: cdp.ts writes it, and the tool handlers read it.

// A frame session from Target.attachedToTarget (spec 17.3, Frames). `on` holds the
// commands that are on in that session, and the send of cdp.ts reads it, so no
// enable goes twice (18.1, rule 3). `parent` is the frame session that reported it,
// absent when the top session reported it. The url is in the frame map.
export interface FrameSession {
  on: Set<string>;
  parent?: string;
}

// One frame of the tab. `sessionId` is absent for a frame of the top session.
// `loaderId` comes only from Page.frameNavigated.
export interface FrameInfo {
  url: string;
  loaderId?: string;
  parentId?: string;
  sessionId?: string;
}

export interface TabState {
  client: string; // The client whose call made the link.
  on: Set<string>; // The commands that are on in the top session.
  sessions: Map<string, FrameSession>;
  frames: Map<string, FrameInfo>;
  frameEvents: number;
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

// The commands that are on in the top session, or in a frame session.
export function enabledIn(tabId: number, sessionId?: string): Set<string> | undefined {
  const state = states.get(tabId);
  return sessionId === undefined ? state?.on : state?.sessions.get(sessionId)?.on;
}

export function frameOf(tabId: number, frameId: string): FrameInfo | undefined {
  return states.get(tabId)?.frames.get(frameId);
}

// The count of Page.frameNavigated, Page.frameStartedLoading, and Page.loadEventFired
// from every session of the tab. A reset starts it again at 0, so a reader compares
// two reads for a difference.
export function frameEventCount(tabId: number): number {
  return states.get(tabId)?.frameEvents ?? 0;
}
