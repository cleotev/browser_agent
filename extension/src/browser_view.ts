// The block "This browser" of the side panel (spec 17.3, Profile pick; UI states B1
// to B9, B9 from spec 17.6, D29). The read-only states repaint only when their content
// changes, and the form keeps its own state, so a repaint of stored state never rebuilds
// a field that the person edits. All page and client strings go through textContent or a
// text node.

import { guideLink } from "./program_view.js";
import { block, button, buttonRow, RECORD_NOTE, termRow, textElement } from "./view_parts.js";
import type { Profile } from "./proto.js";
import type { BindPickMessage, Clients } from "./store.js";
import { labelOk } from "./store.js";

const TITLE = "This browser";
const PICK_TITLE = "Pick the profile of this browser";
const PROFILE = "Profile";
const LABEL = "Label";
const NOT_RECORDED = "not recorded";
const CHANGE = "Change";
const PICK = "Pick a profile";
const HELP = "1 to 40 characters.";
const SAVE = "Save";
const CANCEL = "Cancel";
const LABEL_ERROR = "The label must have 1 to 40 characters.";
const SAVING = "Saving…";
const SAVE_FAILED = "No client saved the pick. Try again.";
const NO_DAEMON = "Start an MCP client, then pick again.";
const NO_LIST = "LBA could not read the profile list.";
// State B9: macOS refused the read of Local State (spec 17.6, S19, D29; #497).
const NO_ACCESS = "macOS does not let LBA read the profile list of Chrome.";
const NO_ACCESS_STEP = "Give Full Disk Access to the app that starts your MCP client, for example Terminal:";
const NO_ACCESS_PATH = "System Settings > Privacy & Security > Full Disk Access";
const NO_ACCESS_HELP = "Then quit that app, open it again, start the MCP client again, and pick again.";

// The panel owns the wait for the hello of a pick, because Chrome can stop the
// worker and its timers (UI states B6 and B7).
export const SAVE_WAIT_MS = 5_000;

const PROFILE_GROUP = "lba-profile";
const LABEL_ID = "lba-label";

export interface ProfilePick {
  profile_directory: string;
  label: string;
}

export interface BrowserView {
  connected: boolean; // At least one client is not gone.
  // The record of each live paired client, in key order. The first is the current one.
  records: ProfilePick[];
  profiles: Profile[]; // The union by directory over live clients.
  // A live client has profiles_error "no_access": macOS refused its read of Local State
  // (spec 17.6, S19).
  profilesRefused: boolean;
}

const samePick = (a: ProfilePick, b: ProfilePick): boolean =>
  a.profile_directory === b.profile_directory && a.label === b.label;

// All daemons read one pairing file, so hellos that disagree last only until each
// daemon that took a pick has sent its new hello. Until then the first live paired
// client in key order wins. The first name of a directory wins in the list. live
// holds the ids that liveIds in store.ts gives.
export function selectBrowser(clients: Clients, live: string[]): BrowserView {
  const records: ProfilePick[] = [];
  const names = new Map<string, string>();
  let profilesRefused = false;
  for (const id of live.toSorted()) {
    const { paired, label, profile_directory, profiles = [], profiles_error } = clients[id];
    if (paired && typeof label === "string" && typeof profile_directory === "string") {
      records.push({ profile_directory, label });
    }
    for (const { directory, name } of profiles) {
      if (!names.has(directory)) names.set(directory, name);
    }
    if (profiles_error === "no_access") profilesRefused = true;
  }
  const directories = [...names.keys()].sort();
  return {
    connected: live.length > 0,
    records,
    profiles: directories.map((directory) => ({ directory, name: names.get(directory) ?? "" })),
    profilesRefused,
  };
}

// An empty display name gives the directory alone, with no dash.
function profileText({ directory, name }: Profile): string {
  return name === "" ? directory : `${directory} — ${name}`;
}

interface StatusContent {
  connected: boolean;
  record: ProfilePick | null;
}

// B1 with a record, B2 with none, B5 with no live client.
function statusBlock(doc: Document, content: StatusContent, open: () => void): HTMLElement {
  const { connected, record } = content;
  const title = textElement(doc, "h2", TITLE);
  const rows = doc.createElement("dl");
  if (connected && record !== null) {
    rows.append(termRow(doc, PROFILE, record.profile_directory), termRow(doc, LABEL, record.label));
    return block(doc, title, rows, buttonRow(doc, button(doc, CHANGE, open)));
  }
  rows.append(termRow(doc, PROFILE, NOT_RECORDED));
  const pick = button(doc, PICK, open);
  pick.disabled = !connected;
  const note = connected ? [] : [textElement(doc, "p", NO_DAEMON)];
  return block(doc, title, rows, ...note, buttonRow(doc, pick));
}

// B8 with no list, or B9 when macOS refused the read (spec 17.6, D29): the reason, the step
// with the settings path, the help line, then Cancel and the link to the fault guide.
function noListBlock(doc: Document, refused: boolean, cancel: () => void): HTMLElement {
  const title = textElement(doc, "h2", PICK_TITLE);
  const leave = button(doc, CANCEL, cancel);
  if (!refused) return block(doc, title, textElement(doc, "p", NO_LIST), buttonRow(doc, leave));
  return block(
    doc,
    title,
    textElement(doc, "p", NO_ACCESS, "error"),
    textElement(doc, "p", NO_ACCESS_STEP),
    textElement(doc, "p", NO_ACCESS_PATH, "path"),
    textElement(doc, "p", NO_ACCESS_HELP, "help"),
    buttonRow(doc, leave, guideLink(doc, "b9")),
  );
}

type Phase = "edit" | "saving" | "failed";

interface Form {
  dir: string | null;
  label: string;
  touched: boolean; // The label field had an input event since the form opened.
  phase: Phase;
  pick: ProfilePick | null; // The pick of the running or failed save. An edit clears it.
  timer: ReturnType<typeof setTimeout> | undefined;
  radios: HTMLInputElement[];
  input: HTMLInputElement;
  save: HTMLButtonElement;
  cancel: HTMLButtonElement;
  live: HTMLElement;
  message: string; // The text in the live container, "" for none.
}

// Save needs a checked profile, a label of 1 to 40 code points, and no running save.
// The B4 error shows only after an edit of the label, so a form from B2 opens with no
// error. The live message changes only when its text does, so a screen reader does
// not read it again on each key.
function sync(doc: Document, form: Form): void {
  const fieldError = form.touched && !labelOk(form.label);
  const saving = form.phase === "saving";
  form.input.setAttribute("aria-invalid", fieldError ? "true" : "false");
  form.save.disabled = saving || form.dir === null || !labelOk(form.label);
  for (const control of [...form.radios, form.input, form.cancel]) control.disabled = saving;
  let [text, className] = ["", ""];
  if (fieldError) [text, className] = [LABEL_ERROR, "error"];
  else if (saving) text = SAVING;
  else if (form.phase === "failed") [text, className] = [SAVE_FAILED, "error"];
  if (text === form.message) return;
  form.message = text;
  form.live.replaceChildren(...(text === "" ? [] : [textElement(doc, "p", text, className)]));
}

// The radio group of the form, one radio for each profile of list. The radio of dir
// is checked. onPick gets the directory of a radio that the person checks.
function profileFieldset(
  doc: Document,
  list: Profile[],
  dir: string | null,
  onPick: (directory: string) => void,
): { fieldset: HTMLFieldSetElement; radios: HTMLInputElement[] } {
  const fieldset = doc.createElement("fieldset");
  fieldset.append(textElement(doc, "legend", PROFILE));
  const radios = list.map((profile) => {
    const radio = doc.createElement("input");
    radio.type = "radio";
    radio.name = PROFILE_GROUP;
    radio.checked = profile.directory === dir;
    radio.addEventListener("change", () => onPick(profile.directory));
    const choice = doc.createElement("label");
    choice.append(radio, profileText(profile)); // A string becomes a text node.
    fieldset.append(choice);
    return radio;
  });
  return { fieldset, radios };
}

export function browserPainter(doc: Document, area: HTMLElement): (view: BrowserView) => void {
  let latest: BrowserView = { connected: false, records: [], profiles: [], profilesRefused: false };
  let atStatus = true; // B1, B2, or B5 shows, not B8, B9, or the form.
  let shown: string | undefined; // The content of the status block on show.
  let form: Form | null = null;

  const current = (): ProfilePick | null => latest.records[0] ?? null;

  function paintStatus(): void {
    const content: StatusContent = { connected: latest.connected, record: current() };
    const next = JSON.stringify(content);
    if (next === shown) return;
    shown = next;
    area.replaceChildren(statusBlock(doc, content, open));
  }

  // Back to B1, B2, or B5. A form in progress and its wait go.
  function leave(): void {
    if (form !== null) clearTimeout(form.timer);
    form = null;
    atStatus = true;
    shown = undefined;
    paintStatus();
  }

  // B8 and B9 come only from this click, and stay until Cancel or B5. A list wins over
  // the key: with a union that is not empty the form opens.
  function open(): void {
    if (latest.profiles.length === 0) showNoList();
    else showForm(current());
  }

  function showNoList(): void {
    atStatus = false;
    area.replaceChildren(noListBlock(doc, latest.profilesRefused, leave));
  }

  // The form keeps the list that it opened with. From B2 the record is null, so no
  // radio is checked and the label is empty.
  function showForm(record: ProfilePick | null): void {
    const list = latest.profiles;
    const known = list.find(({ directory }) => directory === record?.profile_directory);
    const dir = known?.directory ?? null;
    const input = doc.createElement("input");
    input.type = "text";
    input.id = LABEL_ID;
    input.value = record?.label ?? "";
    const opened: Form = {
      dir,
      label: input.value,
      touched: false,
      phase: "edit",
      pick: null,
      timer: undefined,
      radios: [],
      input,
      save: button(doc, SAVE, () => save(opened)),
      cancel: button(doc, CANCEL, leave),
      live: doc.createElement("div"),
      message: "",
    };
    // An edit ends a failure and starts a new pick, so a late hello of the old pick
    // no longer counts.
    const edited = (): void => {
      if (opened.phase === "failed") {
        opened.phase = "edit";
        opened.pick = null;
      }
      sync(doc, opened);
    };
    const { fieldset, radios } = profileFieldset(doc, list, dir, (directory) => {
      opened.dir = directory;
      edited();
    });
    opened.radios = radios;
    input.addEventListener("input", () => {
      opened.label = input.value;
      opened.touched = true;
      edited();
    });
    const fieldLabel = textElement(doc, "label", LABEL, "field");
    fieldLabel.htmlFor = LABEL_ID;
    opened.live.setAttribute("aria-live", "polite");
    area.replaceChildren(
      block(
        doc,
        textElement(doc, "h2", PICK_TITLE),
        fieldset,
        fieldLabel,
        input,
        textElement(doc, "p", HELP, "help"),
        textElement(doc, "p", RECORD_NOTE),
        opened.live,
        buttonRow(doc, opened.save, opened.cancel),
      ),
    );
    form = opened;
    atStatus = false;
    sync(doc, opened);
  }

  // A pick equal to the current record gets no new hello, so it shows B1 at once and
  // sends nothing (D49). Else B6 until a hello brings the pick, and B7 after the wait.
  // Save is disabled during a wait, and a failed wait has fired, so no timer runs here.
  function save(opened: Form): void {
    if (opened.dir === null) return; // Save is disabled with no profile.
    const pick: ProfilePick = { profile_directory: opened.dir, label: opened.label };
    const record = current();
    if (record !== null && samePick(record, pick)) {
      leave();
      return;
    }
    const message: BindPickMessage = { type: "bind_pick", ...pick };
    chrome.runtime.sendMessage(message).catch(console.error);
    opened.pick = pick;
    opened.phase = "saving";
    opened.timer = setTimeout(() => {
      opened.phase = "failed";
      sync(doc, opened);
    }, SAVE_WAIT_MS);
    sync(doc, opened);
  }

  return (view) => {
    latest = view;
    if (!atStatus && !view.connected) {
      leave(); // B5 from any state.
      return;
    }
    // A late hello after B7 still saves: the daemon lock waits up to 5 seconds too.
    const pick = form?.pick ?? null;
    if (pick !== null && view.records.some((record) => samePick(record, pick))) {
      leave(); // B6 or B7 to B1.
      return;
    }
    if (atStatus) paintStatus();
  };
}
