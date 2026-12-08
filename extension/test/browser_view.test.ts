// The block "This browser" of the side panel: UI states B1 to B8 of spec 17.3
// (Profile pick) and B9 of spec 17.6 (D29), and the panel half of the UC30 chain.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  ASK_CATEGORIES,
  B2,
  B5,
  bindPicks,
  bootPicker,
  BROWSER,
  CLIENT,
  clientGone,
  daemonHello,
  type Env,
  flush,
  openPanel,
  PAGE_SCRIPTS_OFF,
  panelWith,
  readFixture,
  tick,
} from "./fake_chrome.ts";
import {
  allTags,
  elements,
  type FakeDocument,
  type FakeElement,
  find,
  findAll,
  shape,
  textsOf,
  typeInto,
} from "./fake_dom.ts";

const PROFILES = [
  { directory: "Default", name: "Person 1" },
  { directory: "Profile 1", name: "Work" },
  { directory: "Profile 2", name: "Test" },
];
const FAMILY = "👨‍👩‍👧"; // 5 code points, 8 UTF-16 units.

const B1 = ["This browser", "Profile", "Profile 1", "Label", "Work", "Change"];
const B8 = ["Pick the profile of this browser", "LBA could not read the profile list.", "Cancel"];
// State B9 of spec 17.6 (D29; #497), word for word and in the order of the design spec.
const B9 = [
  "Pick the profile of this browser",
  "macOS does not let LBA read the profile list of Chrome.",
  "Give Full Disk Access to the app that starts your MCP client, for example Terminal:",
  "System Settings > Privacy & Security > Full Disk Access",
  "Then quit that app, open it again, start the MCP client again, and pick again.",
  "Cancel",
  "Open the fault guide",
];
const B9_GUIDE =
  "https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md#macos-does-not-let-lba-read-the-profile-list";
const FORM = [
  "Pick the profile of this browser",
  "Profile",
  "Default — Person 1",
  "Profile 1 — Work",
  "Profile 2 — Test",
  "Label",
  "1 to 40 characters.",
  "This records a name. It does not start or stop the agent.",
];
const LABEL_ERROR = "The label must have 1 to 40 characters.";
const SAVING = "Saving…";
const SAVE_FAILED = "No client saved the pick. Try again.";
const SAVE_WAIT_MS = 5_000;

// The form texts, with the live message (if any) before the buttons.
const form = (message?: string) => [
  ...FORM,
  ...(message === undefined ? [] : [message]),
  "Save",
  "Cancel",
];

const clientWith = (extra: object = {}) => ({
  client_name: "hermes",
  client_path: "/bin/hermes",
  label: null,
  profile_directory: null,
  paired: false,
  profiles: PROFILES,
  ...extra,
});
const pairedWith = (label: string, profile_directory: string, extra: object = {}) =>
  clientWith({ label, profile_directory, paired: true, ...extra });

const PAIRED = { clients: { [CLIENT]: pairedWith("Work", "Profile 1") } };
const UNPAIRED = { clients: { [CLIENT]: clientWith() } };

// The block is the section whose first child is a heading.
function blockOf(doc: FakeDocument): FakeElement {
  const block = findAll(doc.body, "section").find(({ nodes: [first] }) => {
    return typeof first !== "string" && first?.tag === "h2";
  });
  assert.ok(block, "no block with a heading");
  return block;
}

const shown = (doc: FakeDocument) => textsOf(blockOf(doc));
const inputsOf = (doc: FakeDocument) => findAll(blockOf(doc), "input");
const radiosOf = (doc: FakeDocument) => inputsOf(doc).filter(({ type }) => type === "radio");
const checked = (doc: FakeDocument) => radiosOf(doc).map((radio) => radio.checked);

function fieldOf(doc: FakeDocument): FakeElement {
  const field = inputsOf(doc).find(({ type }) => type === "text");
  assert.ok(field, "no text field");
  return field;
}

function buttonOf(doc: FakeDocument, text: string): FakeElement {
  const button = find(blockOf(doc), "button", text);
  assert.ok(button, `no button ${text}`);
  return button;
}

function liveOf(doc: FakeDocument): FakeElement {
  const live = findAll(blockOf(doc), "div").find((div) => div.getAttribute("aria-live") === "polite");
  assert.ok(live, "no live container");
  return live;
}

function rowOf(doc: FakeDocument, text: string): FakeElement {
  const row = find(blockOf(doc), "label", text);
  assert.ok(row, `no radio row ${text}`);
  return row;
}

async function press(element: FakeElement) {
  element.click();
  await flush();
}

async function typed(doc: FakeDocument, value: string) {
  typeInto(fieldOf(doc), value);
  await flush();
}

// What a person does in B3 from B2: a profile, a label, then Save.
async function pickAndSave(doc: FakeDocument, row: string, label: string) {
  await press(buttonOf(doc, "Pick a profile"));
  await press(rowOf(doc, row));
  await typed(doc, label);
  await press(buttonOf(doc, "Save"));
}

// B9: the texts, the parts in order, Cancel then the link to the part of the fault guide in
// a new tab, and no field.
function assertB9(doc: FakeDocument) {
  const shownBlock = blockOf(doc);
  assert.deepEqual(textsOf(shownBlock), B9);
  assert.deepEqual(shape(shownBlock), ["h2", "p.error", "p", "p.path", "p.help", "div.buttons"]);
  const row = shownBlock.nodes.at(-1) as FakeElement;
  assert.deepEqual(shape(row), ["button", "a"]);
  const link = row.nodes[1] as FakeElement;
  assert.deepEqual(
    ["href", "target", "rel"].map((name) => link.getAttribute(name)),
    [B9_GUIDE, "_blank", "noopener noreferrer"],
  );
  assert.deepEqual(inputsOf(doc), []);
}

function wantDisabled(doc: FakeDocument, disabled: boolean) {
  const controls = [...radiosOf(doc), fieldOf(doc), buttonOf(doc, "Save"), buttonOf(doc, "Cancel")];
  assert.deepEqual(
    controls.map((control) => control.disabled),
    controls.map(() => disabled),
  );
}

async function later(t: TestContext, ms: number) {
  t.mock.timers.tick(ms);
  await flush();
}

async function hello(env: Env, extra: object) {
  env.port.deliver({ ...daemonHello(), profiles: PROFILES, ...extra });
  await flush();
}

test("B1 a paired live client shows its profile and label", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  assert.deepEqual(shown(doc), B1);
  assert.equal(buttonOf(doc, "Change").disabled, false);
});

test("B2 a live client with no record shows not recorded", async (t) => {
  const { doc } = await panelWith(t, UNPAIRED);
  assert.deepEqual(shown(doc), B2);
  assert.equal(buttonOf(doc, "Pick a profile").disabled, false);
});

test("B3 Change opens the form with the current profile and label", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));

  assert.deepEqual(shown(doc), form());
  assert.deepEqual(checked(doc), [false, true, false]);
  assert.deepEqual(
    radiosOf(doc).map(({ name }) => name),
    ["lba-profile", "lba-profile", "lba-profile"],
  );
  assert.equal(fieldOf(doc).value, "Work");
  assert.equal(fieldOf(doc).id, "lba-label");
  assert.equal(find(blockOf(doc), "label", "Label")?.htmlFor, "lba-label");
  assert.equal(fieldOf(doc).getAttribute("maxlength"), null);
  assert.equal(buttonOf(doc, "Save").disabled, false);
  assert.equal(fieldOf(doc).getAttribute("aria-invalid"), "false");
  assert.deepEqual(liveOf(doc).nodes, []);
  assert.equal(find(blockOf(doc), "p", "1 to 40 characters.")?.className, "help");

  const lives = elements(blockOf(doc)).filter((element) => element.getAttribute("aria-live") !== null);
  assert.equal(lives.length, 1, "one live container holds every message");
  assert.equal(lives[0], liveOf(doc));
});

test("B3 Pick a profile opens the form with nothing chosen, no error, and Save disabled", async (t) => {
  const { doc } = await panelWith(t, UNPAIRED);
  await press(buttonOf(doc, "Pick a profile"));

  assert.deepEqual(shown(doc), form());
  assert.deepEqual(checked(doc), [false, false, false]);
  assert.equal(fieldOf(doc).value, "");
  assert.equal(buttonOf(doc, "Save").disabled, true);
  assert.equal(fieldOf(doc).getAttribute("aria-invalid"), "false");

  await press(rowOf(doc, "Profile 2 — Test"));
  assert.equal(buttonOf(doc, "Save").disabled, true, "a label is still needed");
  await typed(doc, "Test");
  assert.equal(buttonOf(doc, "Save").disabled, false);
  assert.deepEqual(shown(doc), form());
});

test("B4 an empty label shows the error, marks the field, and disables Save", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));

  await typed(doc, "");
  assert.deepEqual(shown(doc), form(LABEL_ERROR));
  assert.equal(find(liveOf(doc), "p", LABEL_ERROR)?.className, "error");
  assert.equal(fieldOf(doc).getAttribute("aria-invalid"), "true");
  assert.equal(buttonOf(doc, "Save").disabled, true);

  await typed(doc, "x");
  assert.deepEqual(shown(doc), form());
  assert.equal(fieldOf(doc).getAttribute("aria-invalid"), "false");
  assert.equal(buttonOf(doc, "Save").disabled, false);
});

test("B4 a label of 41 code points shows the error; 40 and 1 do not", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  const state = () => [shown(doc).includes(LABEL_ERROR), buttonOf(doc, "Save").disabled];

  await typed(doc, "a".repeat(41));
  assert.deepEqual(state(), [true, true]);
  await typed(doc, "a".repeat(40));
  assert.deepEqual(state(), [false, false]);
  await typed(doc, FAMILY.repeat(8));
  assert.deepEqual(state(), [false, false]);
  await typed(doc, `${FAMILY.repeat(8)}a`);
  assert.deepEqual(state(), [true, true]);
  await typed(doc, "a");
  assert.deepEqual(state(), [false, false]);
});

test("B5 no live client shows the start note and a disabled Pick a profile", async (t) => {
  const { doc } = await panelWith(t, {});
  assert.deepEqual(textsOf(doc.body), [
    ...B5,
    "LBA",
    "No client is connected.",
    "Sites",
    "No saved site.",
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    "Stop agent",
    "Stop ends all agent calls in this browser.",
    "Shortcut: ⌃⇧S",
  ]);
  const pick = buttonOf(doc, "Pick a profile");
  assert.equal(pick.disabled, true);

  await press(pick);
  assert.deepEqual(shown(doc), B5);
});

test("B5 a gone client with a record shows B5, not its record", async (t) => {
  const { doc } = await panelWith(t, { ...PAIRED, gone: [CLIENT] });
  assert.deepEqual(shown(doc), B5);
});

test("B5 the last client going drops the form and its timer, and a new hello shows B2", async (t) => {
  const { chrome, doc } = await panelWith(t, UNPAIRED);
  await pickAndSave(doc, "Profile 1 — Work", "Work-2");
  assert.deepEqual(shown(doc), form(SAVING));

  await chrome.storage.session.set({ gone: [CLIENT] });
  await flush();
  assert.deepEqual(shown(doc), B5);

  await later(t, SAVE_WAIT_MS);
  assert.deepEqual(shown(doc), B5);

  await chrome.storage.session.set({ gone: [] });
  await flush();
  assert.deepEqual(shown(doc), B2);
});

test("B6 Save shows Saving… and disables every control", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  await typed(doc, "Work-2");
  await press(buttonOf(doc, "Save"));

  assert.deepEqual(shown(doc), form(SAVING));
  assert.equal(find(liveOf(doc), "p", SAVING)?.className, "");
  assert.equal(fieldOf(doc).getAttribute("aria-invalid"), "false");
  wantDisabled(doc, true);
});

test("B7 with no hello in 5 seconds the panel shows the save failure", async (t) => {
  const env = await bootPicker(t);
  await hello(env, { label: null, profile_directory: null, paired: false });
  const doc = await openPanel(env);
  await pickAndSave(doc, "Profile 1 — Work", "Work-2");
  assert.equal(bindPicks(env.port).length, 1);

  await tick(env, SAVE_WAIT_MS - 1);
  assert.deepEqual(shown(doc), form(SAVING));
  await tick(env, 1);

  assert.deepEqual(shown(doc), form(SAVE_FAILED));
  assert.equal(find(liveOf(doc), "p", SAVE_FAILED)?.className, "error");
  wantDisabled(doc, false);
  assert.equal(fieldOf(doc).getAttribute("aria-invalid"), "false");
  assert.equal(fieldOf(doc).value, "Work-2");
  assert.deepEqual(checked(doc), [false, true, false]);
});

test("B7 an edit clears the failure, and Save again goes to B6", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  await typed(doc, "Work-2");
  await press(buttonOf(doc, "Save"));
  await later(t, SAVE_WAIT_MS);
  assert.deepEqual(shown(doc), form(SAVE_FAILED));

  await typed(doc, "Work-3");
  assert.deepEqual(shown(doc), form());

  await press(buttonOf(doc, "Save"));
  assert.deepEqual(shown(doc), form(SAVING));
  await later(t, SAVE_WAIT_MS - 1);
  assert.deepEqual(shown(doc), form(SAVING), "the second save has its own wait");
  await later(t, 1);
  assert.deepEqual(shown(doc), form(SAVE_FAILED));

  await press(rowOf(doc, "Default — Person 1"));
  assert.deepEqual(shown(doc), form(), "a radio change clears the failure too");
});

test("B8 an empty profile list shows the read failure and only Cancel", async (t) => {
  const { chrome, doc } = await panelWith(t, { clients: { [CLIENT]: clientWith({ profiles: [] }) } });
  await press(buttonOf(doc, "Pick a profile"));
  assert.deepEqual(shown(doc), B8);
  assert.deepEqual(inputsOf(doc), []);
  assert.equal(find(blockOf(doc), "button", "Save"), undefined);

  await chrome.storage.session.set({ clients: { [CLIENT]: clientWith() } });
  await flush();
  assert.deepEqual(shown(doc), B8, "a later list does not leave B8");

  await press(buttonOf(doc, "Cancel"));
  assert.deepEqual(shown(doc), B2);
});

for (const [what, profiles] of [
  ["an empty list", []],
  ["a hello with no list", undefined],
] as const) {
  test(`B8 from Change with ${what} goes back to B1 on Cancel`, async (t) => {
    const { doc } = await panelWith(t, {
      clients: { [CLIENT]: pairedWith("Work", "Profile 1", { profiles }) },
    });
    await press(buttonOf(doc, "Change"));
    assert.deepEqual(shown(doc), B8);
    assert.deepEqual(inputsOf(doc), []);
    await press(buttonOf(doc, "Cancel"));
    assert.deepEqual(shown(doc), B1);
  });
}

test("B9 a refused read: the hello key is stored with its list, and with an empty union a press of Pick a profile or Change shows B9, with no key B8, and with a list the form", async (t) => {
  const env = await bootPicker(t);
  const stored = () => env.chrome.storage.session.data.clients[CLIENT];
  const keyOf = () => [stored().profiles, stored().profiles_error];
  const refused = { ...readFixture("event_hello_daemon_profiles_error.json"), client: CLIENT };

  // 1 and 2. The key goes with the list of its hello, and a hello with no list keeps both.
  env.port.deliver(refused);
  await flush();
  assert.deepEqual(keyOf(), [[], "no_access"]);
  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(keyOf(), [[], "no_access"], "a hello with no list keeps the list and the key");

  // 3. Pick a profile of B2 shows B9.
  const doc = await openPanel(env);
  assert.deepEqual(shown(doc), B2);
  await press(buttonOf(doc, "Pick a profile"));
  assertB9(doc);

  // 4 and 5. A list with no key clears the key, B9 stays until Cancel, and Cancel shows B2.
  await hello(env, {});
  assert.deepEqual(stored().profiles, PROFILES);
  assert.equal(Object.hasOwn(stored(), "profiles_error"), false);
  assertB9(doc);
  await press(buttonOf(doc, "Cancel"));
  assert.deepEqual(shown(doc), B2);

  // 6. With a union that is not empty the form opens, whatever the key.
  env.port.deliver({ ...refused, client: "777" });
  await flush();
  await press(buttonOf(doc, "Pick a profile"));
  assert.deepEqual(shown(doc), form());
  await press(buttonOf(doc, "Cancel"));

  // 7. The key of a gone client counts for nothing, and another value is no key: B8.
  env.port.deliver(clientGone("777"));
  await flush();
  env.port.deliver(daemonHello({ profiles: [], profiles_error: "denied" }));
  await flush();
  assert.deepEqual(stored().profiles, []);
  assert.equal(Object.hasOwn(stored(), "profiles_error"), false);
  await press(buttonOf(doc, "Pick a profile"));
  assert.deepEqual(shown(doc), B8);
  await press(buttonOf(doc, "Cancel"));
  assert.deepEqual(shown(doc), B2);

  // 8. Change of B1 shows B9 too, and Cancel goes back to B1.
  env.port.deliver({ ...refused, label: "Work", profile_directory: "Profile 1", paired: true });
  await flush();
  assert.deepEqual(shown(doc), B1);
  await press(buttonOf(doc, "Change"));
  assertB9(doc);
  await press(buttonOf(doc, "Cancel"));
  assert.deepEqual(shown(doc), B1);

  // 9. No live client gives B5 from B9.
  await press(buttonOf(doc, "Change"));
  assertB9(doc);
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(shown(doc), B5);
});

type Reach = (t: TestContext, doc: FakeDocument) => Promise<void>;

// Each form state, reached from an open form, and its texts. The row click is a no-op
// in a form from B1, where that radio is already checked.
const FORM_STATES: [string, Reach, string[]][] = [
  ["B3", (_, doc) => press(rowOf(doc, "Profile 1 — Work")), form()],
  ["B4", (_, doc) => typed(doc, ""), form(LABEL_ERROR)],
  [
    "B6",
    async (_, doc) => {
      await press(rowOf(doc, "Profile 1 — Work"));
      await typed(doc, "Work-2");
      await press(buttonOf(doc, "Save"));
    },
    form(SAVING),
  ],
  [
    "B7",
    async (t, doc) => {
      await press(rowOf(doc, "Profile 1 — Work"));
      await typed(doc, "Work-2");
      await press(buttonOf(doc, "Save"));
      await later(t, SAVE_WAIT_MS);
    },
    form(SAVE_FAILED),
  ],
];

// The two ways into the form: B1 Change and B2 Pick a profile.
const STARTS: [string, object, string, string[]][] = [
  ["B1", PAIRED, "Change", B1],
  ["B2", UNPAIRED, "Pick a profile", B2],
];

for (const [start, session, opener, back] of STARTS) {
  for (const [state, reach, texts] of FORM_STATES) {
    if (state === "B6") continue; // Cancel is disabled in B6.
    test(`Cancel from ${state} of a form from ${start} goes back to ${start}`, async (t) => {
      const { doc } = await panelWith(t, session);
      await press(buttonOf(doc, opener));
      await reach(t, doc);
      assert.deepEqual(shown(doc), texts);
      await press(buttonOf(doc, "Cancel"));
      assert.deepEqual(shown(doc), back);
    });
  }
}

// Every state goes to B5 when the last client goes, and a running wait ends with it.
const ALL_STATES: [string, object, Reach, string[]][] = [
  ["B1", PAIRED, async () => {}, B1],
  ["B2", UNPAIRED, async () => {}, B2],
  ...FORM_STATES.map(([state, reach, texts]): [string, object, Reach, string[]] => [
    state,
    PAIRED,
    async (t, doc) => {
      await press(buttonOf(doc, "Change"));
      await reach(t, doc);
    },
    texts,
  ]),
  [
    "B8",
    { clients: { [CLIENT]: clientWith({ profiles: [] }) } },
    (_, doc) => press(buttonOf(doc, "Pick a profile")),
    B8,
  ],
];

for (const [state, session, reach, texts] of ALL_STATES) {
  test(`no live client gives B5 from ${state}`, async (t) => {
    const { chrome, doc } = await panelWith(t, session);
    await reach(t, doc);
    assert.deepEqual(shown(doc), texts);

    await chrome.storage.session.set({ gone: [CLIENT] });
    await flush();
    assert.deepEqual(shown(doc), B5);
    assert.equal(buttonOf(doc, "Pick a profile").disabled, true);
    await later(t, SAVE_WAIT_MS);
    assert.deepEqual(shown(doc), B5);
  });
}

test("D49 Save of a pick equal to the current record shows B1 at once and sends no bind_pick", async (t) => {
  const env = await bootPicker(t);
  await hello(env, { label: "Work", profile_directory: "Profile 1", paired: true });
  const doc = await openPanel(env);
  await press(buttonOf(doc, "Change"));

  await press(buttonOf(doc, "Save"));

  assert.deepEqual(shown(doc), B1);
  assert.deepEqual(bindPicks(env.port), []);
});

test("UC30 a pick in the panel reaches the port as one bind_pick with no client, and the hello with its label shows B1", async (t) => {
  const env = await bootPicker(t);
  const fixture = readFixture("event_hello_daemon_profiles.json");
  env.port.deliver({ ...fixture, client: CLIENT, label: null, profile_directory: null, paired: false });
  await flush();
  const doc = await openPanel(env);
  assert.deepEqual(shown(doc), B2);

  await pickAndSave(doc, "Profile 1 — Work", "LBA-LABEL-1");

  assert.deepEqual(bindPicks(env.port), [
    {
      v: PROTOCOL_VERSION,
      type: "event",
      name: "bind_pick",
      browser_id: BROWSER,
      profile_directory: "Profile 1",
      label: "LBA-LABEL-1",
    },
  ]);
  assert.equal(shown(doc).at(-3), SAVING);

  env.port.deliver({
    ...fixture,
    client: CLIENT,
    label: "LBA-LABEL-1",
    profile_directory: "Profile 1",
    paired: true,
  });
  await flush();
  const saved = ["This browser", "Profile", "Profile 1", "Label", "LBA-LABEL-1", "Change"];
  assert.deepEqual(shown(doc), saved);

  await tick(env, SAVE_WAIT_MS);
  assert.deepEqual(shown(doc), saved, "the wait ended with the hello");
});

test("a hello with another label keeps B6", async (t) => {
  const { chrome, doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  await typed(doc, "Work-2");
  await press(buttonOf(doc, "Save"));

  await chrome.storage.session.set({ clients: { [CLIENT]: pairedWith("Work-3", "Profile 1") } });
  await flush();
  assert.deepEqual(shown(doc), form(SAVING));
});

test("B6 a hello with the pick just before 5 seconds shows B1 and ends the wait", async (t) => {
  const { chrome, doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  await typed(doc, "Work-2");
  await press(buttonOf(doc, "Save"));
  await later(t, SAVE_WAIT_MS - 1);
  assert.deepEqual(shown(doc), form(SAVING));

  await chrome.storage.session.set({ clients: { [CLIENT]: pairedWith("Work-2", "Profile 1") } });
  await flush();
  const saved = ["This browser", "Profile", "Profile 1", "Label", "Work-2", "Change"];
  assert.deepEqual(shown(doc), saved);
  await later(t, 1);
  assert.deepEqual(shown(doc), saved);
});

test("B7 a hello with the pick after the wait shows B1, but not after an edit", async (t) => {
  const { chrome, doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  await typed(doc, "Work-2");
  await press(buttonOf(doc, "Save"));
  await later(t, SAVE_WAIT_MS);
  assert.deepEqual(shown(doc), form(SAVE_FAILED));

  await chrome.storage.session.set({ clients: { [CLIENT]: pairedWith("Work-2", "Profile 1") } });
  await flush();
  assert.deepEqual(shown(doc), ["This browser", "Profile", "Profile 1", "Label", "Work-2", "Change"]);

  await press(buttonOf(doc, "Change"));
  await typed(doc, "Work-3");
  await press(buttonOf(doc, "Save"));
  await later(t, SAVE_WAIT_MS);
  await typed(doc, "Work-4");
  await chrome.storage.session.set({ clients: { [CLIENT]: pairedWith("Work-3", "Profile 1") } });
  await flush();
  assert.deepEqual(shown(doc), form(), "an edit after B7 keeps the form");
});

test("a ring write and a hello of another client keep the form and its field", async (t) => {
  const { chrome, doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  await typed(doc, "Work-2");
  const field = fieldOf(doc);
  const radios = radiosOf(doc);

  await chrome.storage.session.set({
    call_ring: [
      {
        id: "one",
        client: CLIENT,
        client_name: "hermes",
        tool: "navigate",
        site: "",
        started_at: 0,
        ended_at: null,
        status: "running",
        code: null,
      },
    ],
  });
  await flush();
  await chrome.storage.session.set({
    clients: { ...PAIRED.clients, "777": pairedWith("Home", "Default", { client_name: "codex" }) },
  });
  await flush();

  assert.equal(fieldOf(doc), field);
  assert.equal(field.value, "Work-2");
  assert.deepEqual(radiosOf(doc), radios);
  assert.deepEqual(shown(doc), form());
});

test("typing never rebuilds the field", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  const field = fieldOf(doc);
  const live = liveOf(doc);
  for (const value of ["W", "", "Wo"]) await typed(doc, value);
  assert.equal(fieldOf(doc), field);
  assert.equal(liveOf(doc), live);
});

test("a repeat of the same error does not replace the live message", async (t) => {
  const { doc } = await panelWith(t, PAIRED);
  await press(buttonOf(doc, "Change"));
  await typed(doc, "");
  const [message] = liveOf(doc).nodes;
  await typed(doc, "a".repeat(41));
  assert.equal(liveOf(doc).nodes[0], message);
});

test("a profile name and a label with img markup render as text", async (t) => {
  const markup = (part: string) => `<img src=x onerror=${part}>`;
  const { doc } = await panelWith(t, {
    clients: {
      [CLIENT]: pairedWith(markup("label"), markup("dir"), {
        profiles: [{ directory: markup("dir"), name: markup("name") }],
      }),
    },
  });
  assert.ok(shown(doc).includes(markup("label")));
  assert.ok(shown(doc).includes(markup("dir")));

  await press(buttonOf(doc, "Change"));
  assert.ok(rowOf(doc, `${markup("dir")} — ${markup("name")}`));
  assert.equal(fieldOf(doc).value, markup("label"));
  assert.deepEqual(checked(doc), [true]);

  assert.equal(allTags(doc.body).includes("img"), false);
  assert.deepEqual(
    new Set(allTags(doc.body)),
    new Set([
      "body", "section", "h2", "fieldset", "legend", "label", "input", "p", "div", "button", "dl", "dt", "dd", "bdi", "span",
    ]),
  );
});

test("the profile list is the union of live clients, first name wins, sorted by directory", async (t) => {
  const { doc } = await panelWith(t, {
    clients: {
      "100": clientWith({ profiles: [PROFILES[2], PROFILES[0]] }),
      "200": clientWith({ profiles: [{ directory: "Default", name: "Other" }, PROFILES[1]] }),
      "300": clientWith({ profiles: [{ directory: "Profile 9", name: "Gone" }] }),
    },
    gone: ["300"],
  });
  await press(buttonOf(doc, "Pick a profile"));
  assert.deepEqual(shown(doc), form());
});

test("an empty profile name shows the directory alone", async (t) => {
  const { doc } = await panelWith(t, {
    clients: { [CLIENT]: clientWith({ profiles: [{ directory: "Profile 3", name: "" }] }) },
  });
  await press(buttonOf(doc, "Pick a profile"));
  assert.deepEqual(
    findAll(blockOf(doc), "label").map((label) => label.textContent),
    ["Profile 3", "Label"],
  );
});

test("with two live paired clients that disagree, B1 shows the first in key order", async (t) => {
  const { doc } = await panelWith(t, {
    clients: {
      "200": pairedWith("Home", "Default"),
      "100": pairedWith("Work", "Profile 1"),
    },
  });
  assert.deepEqual(shown(doc), B1);
});

test("Change with a record whose directory is not in the list checks no radio", async (t) => {
  const { doc } = await panelWith(t, { clients: { [CLIENT]: pairedWith("Old", "Profile 7") } });
  await press(buttonOf(doc, "Change"));
  assert.deepEqual(checked(doc), [false, false, false]);
  assert.equal(fieldOf(doc).value, "Old");
  assert.equal(buttonOf(doc, "Save").disabled, true);
});
