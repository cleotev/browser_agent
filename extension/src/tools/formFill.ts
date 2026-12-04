// form_fill (spec 17.5, form_fill; plan D16 with AM1, AM2, AM22 to AM24, AM28, AM33, AM41, AM50,
// AM64): one inner request sets each field of a form with the refs of one read. The daemon read
// the secret of each secret field, and the request has `index` and `ref` on each field, and one
// of `value`, `option`, or `field` with `secret`. The pipeline ran the steps of an act before
// this handler: the owner, Stop, the state, the dialog, the block lists, the top site, and
// ask_each (AM22), whose grant each secret_site step of the call shares (AM41).
//
// The order: the secrets leave the args first (takeFieldSecrets). Then the ref of each field
// against the stored tree, with the checks of its frame and, for a secret, both site keys, with
// no command, so each ref is of the one tree of the read (AM1). Then one runSteps, so focus
// emulation and the quiet wait come once and the generation goes up one time, at the end: the
// checks of each field before any input (the field checks of type, select, and type_secret), then
// the fill of each field in request order, each addressed by its backend node id. A text field
// gets the aim, DOM.focus, a select-all, and the keys of the value, with a newline as text
// (AM24), and with no newline in a single-line field (#550, AM82). An option gets the keys of
// select, with no aim. A secret gets the fill of type_secret with the select-all: one
// Input.insertText of the whole value (#546, AM81). The bodies are those of act (act.ts), so act
// and form_fill run one code.
// form_fill never presses Enter and never submits.
//
// The result is the act result with `fields`, one entry for each field of the request in its
// order: `{index, ref, ok: true}`, or `{index, ref, ok: false, error: {code, message}}` with no
// fix and no source (AM64). A field error of FIELD_CODES is the outcome of its field, and the
// next field runs. Each other error ends the call in the failure form with no `fields` (AM28).
// A dialog before the first input ends the call with dialog_open, and a dialog during the fill
// keeps the fields before it and gives each field after it dialog_open (AM33).

import type { CdpSession } from "../cdp.js";
import { withCall } from "../cdp.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, dialogOpenError, objectOf, text } from "../dispatch.js";
import type { ErrorCode } from "../proto.js";
import { runSteps } from "../quiet.js";
import type { Secret } from "../secrets.js";
import { checkSites, noSecretError, takeFieldSecrets } from "../secrets.js";
import type { FieldKind } from "../tab_safety.js";
import { generationOf } from "../tree.js";
import type { ActBody, SecretMark, Target } from "./act.js";
import { actResult, checkChosen, checkField, optionLabel, replaceText, secretCheck, secretFill, targetOf, typeOption } from "./act.js";

type FieldError = { code: ErrorCode; message: string };
type FieldOutcome = { index: number; ref: string; ok: true } | { index: number; ref: string; ok: false; error: FieldError };

// A field of the request after takeFieldSecrets: exactly one of `value`, `option`, and `field`,
// the key name of a secret field.
interface RequestField {
  index: number;
  ref: string;
  value?: string;
  option?: string;
  field?: string;
}

// A field whose ref passed at the start: its target, its secret, and what its checks gave, the
// label of an option, the marks of a secret, and the kind of a value field.
interface LiveField {
  at: number; // The place of the field in the request.
  field: RequestField;
  target: Target;
  secret?: Secret;
  label?: string;
  mark?: SecretMark;
  kind?: FieldKind; // The kind of a value field, for the single-line rule (#550).
}

// The errors that belong to one field (spec 17.5, form_fill, item 6): the ref and its frame, the
// node, the checks of type, select, and type_secret, the aim, both site keys, the attempt count,
// the not-chosen check, and a CDP command of the field that Chrome refused (cdp_error), so the
// fields before it keep their outcome and the next field runs. Each other error, an AskError, and
// a dialog end the call or the fill.
const FIELD_CODES: ReadonlySet<string> = new Set(["stale_ref", "covered", "bad_args", "use_type_secret", "secret_site_mismatch", "secret_attempts", "cdp_error"]);

// The fields of the request, as the daemon sends them (the schema args_form_fill).
function fieldsOf(call: ToolCall): RequestField[] {
  const list: unknown[] = Array.isArray(call.args.fields) ? call.args.fields : [];
  return list.map((item) => {
    const { index, ref, value, option, field } = objectOf(item);
    const kind = typeof option === "string" ? { option } : typeof field === "string" ? { field } : { value: text(value) };
    // The daemon always sends an integer index. With none, -1 matches no secret of
    // takeFieldSecrets, so a field never gets the secret of another field.
    return { index: Number.isInteger(index) ? (index as number) : -1, ref: text(ref), ...kind };
  });
}

// The outcome of a field that failed with a field error. Any other throw goes on.
function failed(field: RequestField, thrown: unknown): FieldOutcome {
  if (!(thrown instanceof ToolError) || !FIELD_CODES.has(thrown.error.code)) throw thrown;
  const { code, message } = thrown.error;
  return { index: field.index, ref: field.ref, ok: false, error: { code, message } };
}

// The checks of a field at the start, which send no command: the ref against the stored tree and
// the checks of its frame (stale_ref, the frame site), and for a secret field its secret and both
// site keys against the site of the secret (secret_site_mismatch). An option gets the disabled
// check now, as select, and a text or a secret field later in checkField, after the password
// check, as type.
async function liveField(call: ToolCall, at: number, field: RequestField, secrets: Map<number, Secret>): Promise<LiveField> {
  const target = await targetOf(call, { ref: field.ref }, { checkDisabled: field.option !== undefined });
  if (field.field === undefined) return { at, field, target };
  const secret = secrets.get(field.index);
  if (secret === undefined) throw new ToolError(noSecretError());
  await checkSites(call.args.tab_id as number, target.frameId, secret);
  return { at, field, target, secret };
}

// The checks of a field inside the steps, before any input: the field checks of type (a value on
// a password field sets `masked` and gives use_type_secret), of select, or of type_secret.
async function checkOne(session: CdpSession, call: ToolCall, live: LiveField): Promise<void> {
  const { field, target } = live;
  if (field.option !== undefined) live.label = await optionLabel(session, call, target, field.option);
  else if (field.field !== undefined) live.mark = await secretCheck(session, call, target, target.node!, field.field);
  else live.kind = (await checkField(session, call, target, target.node!, false)).kind;
}

// The input of a field after the checks of each field, by its backend node id.
async function fillOne(session: CdpSession, call: ToolCall, live: LiveField): Promise<void> {
  const tabId = call.args.tab_id as number;
  const { field, target } = live;
  if (field.option !== undefined) {
    await typeOption(session, tabId, target.node!, live.label!);
  } else if (field.field !== undefined) {
    await secretFill(session, call, target, target.node!, live.secret!, live.mark!, { replace: true });
  } else {
    const { node } = await target.aim(session);
    await replaceText(session, tabId, node, field.value ?? "", live.kind!);
  }
}

async function fill(session: CdpSession, call: ToolCall, secrets: Map<number, Secret>): Promise<ActBody> {
  const tabId = call.args.tab_id as number;
  const fields = fieldsOf(call);
  const outcomes: (FieldOutcome | undefined)[] = fields.map(() => undefined);
  const lives: LiveField[] = [];
  for (const [at, field] of fields.entries()) {
    try {
      lives.push(await liveField(call, at, field, secrets));
    } catch (thrown) {
      outcomes[at] = failed(field, thrown);
    }
  }
  // No field left (0 fields, or each ref failed): no focus emulation, no input, and no wait.
  if (lives.length === 0) {
    const body = await actResult(call, tabId, { pageChanged: false, generation: generationOf(tabId) });
    return withFields(body, fields, outcomes);
  }
  // `ended` stops a closure that runs on after a dialog, and `filling` says that the checks of
  // each field passed, so a dialog came during the fill.
  let ended = false;
  let filling = false;
  const stepped = await runSteps(
    session,
    call,
    async () => {
      const checked: LiveField[] = [];
      for (const live of lives) {
        if (ended) return;
        try {
          await checkOne(session, call, live);
          checked.push(live);
        } catch (thrown) {
          outcomes[live.at] = failed(live.field, thrown);
        }
      }
      if (ended) return;
      filling = true;
      for (const live of checked) {
        if (ended) return;
        try {
          await fillOne(session, call, live);
          outcomes[live.at] = { index: live.field.index, ref: live.field.ref, ok: true };
        } catch (thrown) {
          outcomes[live.at] = failed(live.field, thrown);
        }
      }
    },
    { ends: true },
  );
  ended = true;
  const done = [...outcomes]; // A closure that runs on changes no outcome of the result.
  const { quiet } = stepped;
  if (quiet.dialog !== undefined) {
    const met = await dialogOpenError(call, tabId, quiet.dialog);
    if (!filling) throw met; // Before the first input: the failure form with page.dialog.
    const { code, message } = met.error;
    for (const [at, field] of fields.entries()) done[at] ??= { index: field.index, ref: field.ref, ok: false, error: { code, message } };
  }
  const body = await actResult(call, tabId, quiet);
  // With no dialog, the steps ran to their end. A wait that the cut ended with no read left the
  // tree of before the steps, so it cannot show the label (#333), as for select.
  if (quiet.dialog === undefined && quiet.unread !== true) {
    for (const live of lives) {
      if (live.field.option === undefined || done[live.at]?.ok !== true) continue;
      try {
        checkChosen(tabId, live.target.node!, live.field.ref, live.label!);
      } catch (thrown) {
        done[live.at] = failed(live.field, thrown);
      }
    }
  }
  return withFields(body, fields, done);
}

// The act result with `fields`, one entry for each field of the request, in its order.
function withFields(body: ActBody, fields: RequestField[], outcomes: (FieldOutcome | undefined)[]): ActBody {
  const entries = fields.map((field, at) => {
    const outcome = outcomes[at];
    if (outcome === undefined) throw new Error(`form_fill field ${field.index} has no outcome`);
    return outcome;
  });
  return { ...body, result: { ...body.result, fields: entries } };
}

// The secrets leave the args before any other step of the handler (AM50).
export const formFill: ToolHandler = (call) => {
  const secrets = takeFieldSecrets(call);
  return withCall(call, (session) => fill(session, call, secrets));
};
