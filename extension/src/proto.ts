// Envelope types of the inner links, written by hand from
// schema/messages.schema.json. The tests in test/ compare them with the schema.

export const PROTOCOL_VERSION = 5;

export const ERROR_CODES = [
  "no_browser",
  "launch_failed",
  "extension_missing",
  "ambiguous_browser",
  "stale_ref",
  "covered",
  "site_not_allowed",
  "site_blocked",
  "user_has_control",
  "not_attachable",
  "unknown_tab",
  "dialog_open",
  "use_type_secret",
  "secret_not_found",
  "secret_site_mismatch",
  "secrets_unsafe",
  "secret_attempts",
  "secret_visible",
  "secret_declined",
  "debugger_detached",
  "policy_restricted",
  "timeout",
  "bad_args",
  "repeated_failure",
  "protocol_mismatch",
  "extension_asleep",
  "protected_action_declined",
  "path_blocked",
  "tab_hidden",
  "bind_declined",
  "navigate_failed",
  "cdp_error",
  "stopped",
  "declined",
  "script_off",
  "not_recording",
  "clipboard_denied",
  "tool_blocked",
  "file_access_off",
] as const;
export type ErrorCode = (typeof ERROR_CODES)[number];

export const ERROR_SOURCES = ["builtin", "user", "organization"] as const;
export type ErrorSource = (typeof ERROR_SOURCES)[number];

export const DETACH_REASONS = ["canceled_by_user", "target_closed"] as const;
export type DetachReason = (typeof DETACH_REASONS)[number];

export const DIALOG_TYPES = ["alert", "confirm", "prompt", "beforeunload"] as const;
export type DialogType = (typeof DIALOG_TYPES)[number];

// The actions of act (spec 17.3, Tool inputs, and 17.4, Requests and results). The daemon
// checks the args.
export const ACT_ACTIONS = [
  "click",
  "double_click",
  "right_click",
  "hover",
  "type",
  "type_secret",
  "key",
  "scroll",
  "select",
  "drag",
  "dialog",
] as const;
export type ActAction = (typeof ACT_ACTIONS)[number];

// The states of a page item (spec 17.3, Results, item 1). The order is the output
// order of `state`, and a test pins it to the schema enum.
export const ITEM_STATES = [
  "checked",
  "pressed",
  "expanded",
  "selected",
  "disabled",
  "focused",
  "required",
  "readonly",
] as const;
export type ItemState = (typeof ITEM_STATES)[number];

export const EVENT_NAMES = [
  "hello",
  "client_gone",
  "bind_result",
  "debugger_detached",
  "group_lost",
  "captcha_detected",
  "user_done",
  "download_pending",
  "download_done",
  "bind_pick",
  "prompt_result",
] as const;
export type EventName = (typeof EVENT_NAMES)[number];

export const CONTROL_NAMES = ["ping", "set_tab_mode", "bind_prompt", "cancel"] as const;
export type ControlName = (typeof CONTROL_NAMES)[number];

// The prompt of a response and the grant (spec 17.4, Response with a prompt).
export const PROMPT_KINDS = ["site", "protected", "download", "tab_add"] as const;
export type PromptKind = (typeof PROMPT_KINDS)[number];

export const PROMPT_RULES = [
  "site",
  "pattern",
  "sticky",
  "r_form",
  "r_url",
  "target_path",
  "declined_target",
  "no_focus",
  "ask_each",
  "download",
  "tab_add",
  "file_upload",
  "clipboard_read",
] as const;
export type PromptRule = (typeof PROMPT_RULES)[number];

export const PROMPT_CHOICES = ["once", "session", "always"] as const;
export type PromptChoice = (typeof PROMPT_CHOICES)[number];

// The sources of a policy list item: no built-in entry is on the wire (spec 17.4,
// Policy files).
export const LIST_SOURCES = ["user", "organization"] as const;
export type ListSource = (typeof LIST_SOURCES)[number];

export const CATEGORIES = ["financial", "adult", "piracy"] as const;
export type Category = (typeof CATEGORIES)[number];

// `v` is `number`, not the literal PROTOCOL_VERSION: the schema takes that value or more,
// so that a message from a later build reaches the version compare.
interface Base {
  v: number;
  client?: string;
}

interface ControlBase extends Base {
  type: "control";
  id: string;
}

interface EventBase extends Base {
  type: "event";
}

export interface ProtocolError {
  code: ErrorCode;
  message: string;
  fix: string;
  source: ErrorSource;
}

// `site` is absent only for the kind tab_add (spec 17.4, Response with a prompt).
type PromptFields = { rules: PromptRule[]; source: ErrorSource } & (
  | { kind: "tab_add"; site?: never }
  | { kind: Exclude<PromptKind, "tab_add">; site: string }
);
// A grant is the prompt fields with no id (spec 17.4, Grant and kept answer).
export type Grant = PromptFields & { id?: never };
export type Prompt = PromptFields & { id: string };

// The typed lists of the daemon hello (spec 17.4, Policy files). {} is valid.
export interface Lists {
  block?: { host: string; path?: string; source: ListSource }[];
  names?: { text: string; source: ListSource }[];
  autocomplete?: { value: string; source: ListSource }[];
  paths?: { segment: string; source: ListSource }[];
  block_categories?: { category: Category; source: ListSource }[];
  category_sites?: { category: Category; site: string; source: ListSource }[];
}

// The state of a download in download_log and in the page of downloads_list (spec 17.5, D29).
export type DownloadState = "held" | "in_progress" | "complete" | "interrupted" | "declined";
// One entry of page.console (spec 17.5, D19, AM8).
export interface ConsoleEntry {
  level: "error" | "warning" | "info";
  source: "console" | "exception" | "network" | "other";
  text: string;
  url?: string;
}
// One entry of page.requests, the page form of a request (spec 17.5, D20, AM39, AM46).
export interface RequestEntry {
  id: string;
  method: string;
  url: string;
  status?: number;
  type: string;
  error?: string;
}
// One header of page.headers (spec 17.5, D20, AM46).
export interface HeaderPair {
  name: string;
  value: string;
}
// page.headers: the headers of one request (spec 17.5, D20, AM37).
export interface RequestHeaders {
  request: HeaderPair[];
  response: HeaderPair[];
}
// One entry of page.downloads (spec 17.5, D30, AM6).
export interface DownloadEntry {
  id: number;
  name: string;
  path?: string;
  url: string;
  state: DownloadState;
}
// One field of the client input of a form_fill, with no secret (spec 17.5, AM41).
export interface FillInput {
  ref: string;
  value?: string;
  option?: string;
}
// The secret of a form_fill field, the shape of the secret of act type_secret (spec 17.5, AM41).
export interface FillSecret {
  site: string;
  value: string;
}
// Exactly one of value, option, and secret; field is there exactly with secret (AM41).
export type FillField = { index: number; ref: string } & (
  | { value: string; option?: never; field?: never; secret?: never }
  | { option: string; value?: never; field?: never; secret?: never }
  | { field: string; secret: FillSecret; value?: never; option?: never }
);
// The args of the inner request form_fill (spec 17.5, AM1, AM23, AM41).
export interface FormFillArgs {
  tab_id: number;
  fields: FillField[];
  form_fill: FillInput[];
  quiet_ms?: number;
}
// The args of the inner request secret_site; form_fill only on a step of a form_fill (spec 17.5, AM21).
export interface SecretSiteArgs {
  tab_id: number;
  ref: string;
  form_fill?: FillInput[];
}
// The args of the inner request file_upload (spec 17.5, AM4).
export interface FileUploadArgs {
  tab_id: number;
  ref: string;
  path: string;
  shown: string;
  size: number;
  quiet_ms?: number;
}
// The args of the inner request downloads_list, with no tab (spec 17.5, AM6, AM41).
export interface DownloadsListArgs {
  max?: number;
}
// The args of the inner request clipboard (spec 17.5, D31).
export interface ClipboardArgs {
  tab_id: number;
  op: "read" | "write";
  text?: string;
}
// The args of the inner request console_read (spec 17.5, D19, AM41).
export interface ConsoleReadArgs {
  tab_id: number;
  level?: "error" | "warning" | "all";
  max?: number;
}
// The args of the inner request network_read (spec 17.5, D20, AM41).
export interface NetworkReadArgs {
  tab_id: number;
  id?: string;
  max?: number;
}
// The args of the inner request record_gif (spec 17.5, D26).
export interface RecordGifArgs {
  tab_id: number;
  op: "start" | "stop";
}
// The args of the inner request eval_js, with no frame (spec 17.5, AM5).
export interface EvalJsArgs {
  tab_id: number;
  script: string;
}
// The result field of record_gif with op stop: each frame as base64 JPEG (spec 17.5, D26, D27).
export interface RecordGifStop {
  frames: string[];
  skipped: number;
}

export interface Request extends Base {
  type: "request";
  id: string;
  tool: string;
  args: Record<string, unknown>;
  inner?: boolean;
}

export interface ResponseOk extends Base {
  type: "response";
  ok: true;
  id: string;
  result: Record<string, unknown>;
  cdp?: string[];
  masked?: boolean;
  // The action ran and an answer is owed. Only a download gives this form (spec 17.4,
  // Response with a prompt, item 1).
  prompt?: Prompt & { kind: "download" };
  grant?: Grant;
}

export interface PageCover {
  role: string;
  name: string;
}

export interface FailureDialog {
  type: DialogType;
  message: string;
  default_prompt?: string;
}

// The schema allows exactly one of cover and dialog (spec 17.3, Failure page).
export type FailurePage = { untrusted: true } & (
  | { cover: PageCover; dialog?: never }
  | { dialog: FailureDialog; cover?: never }
);

export interface ResponseError extends Base {
  type: "response";
  ok: false;
  id: string;
  error: ProtocolError;
  page?: FailurePage;
  cdp?: string[];
  masked?: boolean;
  grant?: Grant;
}

// ok: false with a prompt: the action did not run and an answer is owed (spec 17.4,
// Response with a prompt).
export interface ResponsePrompt extends Base {
  type: "response";
  ok: false;
  id: string;
  prompt: Prompt;
  cdp?: string[];
  masked?: boolean;
}

export interface ControlPing extends ControlBase {
  name: "ping";
}

export interface ControlSetTabMode extends ControlBase {
  name: "set_tab_mode";
  args: { tab_id: number; mode: "ask_each"; reason: "injection"; match: string };
}

export interface ControlBindPrompt extends ControlBase {
  name: "bind_prompt";
  args: {
    browser_id: string;
    label: string;
    profile_directory: string;
    client_name: string;
    client_path: string;
  };
}

// The cancel of the client: args.id is the id of the request to end (spec 17.5, Cancel
// of a call).
export interface ControlCancel extends ControlBase {
  name: "cancel";
  args: { id: string };
}

export interface EventHelloHost extends EventBase {
  name: "hello";
  from: "host";
  protocol_version: number;
  lba_version: string;
  host_pid: number;
}

export interface Profile {
  directory: string;
  name: string;
}

interface EventHelloDaemonBase extends EventBase {
  name: "hello";
  from: "daemon";
  protocol_version: number;
  lba_version: string;
  client_name: string;
  client_path: string;
  lists: Lists;
  profiles?: Profile[];
  // macOS refused the read of Local State, and profiles is then [] (spec 17.6, S19).
  profiles_error?: "no_access";
}

// The schema has dependentRequired on these three: all present or all absent.
export type EventHelloDaemon = EventHelloDaemonBase &
  (
    | { label: string | null; profile_directory: string | null; paired: boolean }
    | { label?: never; profile_directory?: never; paired?: never }
  );

export interface EventHelloExtension extends EventBase {
  name: "hello";
  from: "extension";
  protocol_version: number;
  browser_id: string;
  extension_version: string;
}

export interface EventClientGone extends EventBase {
  name: "client_gone";
  client: string;
}

export interface EventBindResult extends EventBase {
  name: "bind_result";
  browser_id: string;
  profile_directory?: string;
  answer: "confirmed" | "declined";
}

// bind_pick goes to every daemon, so it has no client (spec 17.3, Profile pick).
export interface EventBindPick {
  v: number;
  type: "event";
  name: "bind_pick";
  browser_id: string;
  profile_directory: string;
  label: string;
}

export interface EventDebuggerDetached extends EventBase {
  name: "debugger_detached";
  client: string;
  tab_ids: number[];
  reason: DetachReason;
}

export interface EventGroupLost extends EventBase {
  name: "group_lost";
  client: string;
  tab_ids: number[];
}

export interface EventCaptchaDetected extends EventBase {
  name: "captcha_detected";
  client: string;
  tab_id: number;
}

export interface EventUserDone extends EventBase {
  name: "user_done";
  client: string;
  tab_id: number;
}

export interface EventDownloadPending extends EventBase {
  name: "download_pending";
  client: string;
  tab_id: number;
}

export interface EventDownloadDone extends EventBase {
  name: "download_done";
  client: string;
  tab_id: number;
  answer: "allowed" | "declined";
}

// prompt_result goes to every daemon, so it has no client (spec 17.4, The answer).
// allow has no error, and only an allow has choice. stopped has the error stopped
// with the source builtin.
interface EventPromptResultBase {
  v: number;
  type: "event";
  name: "prompt_result";
  prompt: string;
}
export type EventPromptResult = EventPromptResultBase &
  (
    | { answer: "allow"; choice?: PromptChoice; error?: never }
    | { answer: "decline"; choice?: never; error?: ProtocolError }
    | { answer: "stopped"; choice?: never; error: ProtocolError & { code: "stopped"; source: "builtin" } }
  );

// Keys are the exact $defs names of the schema, so a test can tie each form to it.
export interface EnvelopeForms {
  request: Request;
  response_ok: ResponseOk;
  response_error: ResponseError;
  response_prompt: ResponsePrompt;
  control_ping: ControlPing;
  control_set_tab_mode: ControlSetTabMode;
  control_bind_prompt: ControlBindPrompt;
  control_cancel: ControlCancel;
  event_hello_host: EventHelloHost;
  event_hello_daemon: EventHelloDaemon;
  event_hello_extension: EventHelloExtension;
  event_client_gone: EventClientGone;
  event_bind_result: EventBindResult;
  event_bind_pick: EventBindPick;
  event_debugger_detached: EventDebuggerDetached;
  event_group_lost: EventGroupLost;
  event_captcha_detected: EventCaptchaDetected;
  event_user_done: EventUserDone;
  event_download_pending: EventDownloadPending;
  event_download_done: EventDownloadDone;
  event_prompt_result: EventPromptResult;
}

// ResponseError and ResponsePrompt share type and ok, so no discriminant tells them
// apart. The union forbids the keys of the other form, so a response has error or
// prompt and never both, and a prompt has no page and no grant. The forms themselves
// keep the exact keys of the schema.
type OtherForms = Exclude<EnvelopeForms[keyof EnvelopeForms], ResponseError | ResponsePrompt>;
export type Envelope =
  | OtherForms
  | (ResponseError & { prompt?: never })
  | (ResponsePrompt & { error?: never; page?: never; grant?: never });
