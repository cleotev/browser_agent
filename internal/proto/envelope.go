// Package proto holds the envelope that crosses the inner links of LBA, and the
// framing codecs that carry it. schema/messages.schema.json defines the wire
// format.
package proto

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ProtocolVersion is the current value of v and protocol_version (spec 17.6, New
// shapes). A side with another value refuses each call with protocol_mismatch.
// Keep the line as it is: lifecycle_test.go and m1_lifecycle.sh read it with a
// regex.
const ProtocolVersion = 5

// Values of Envelope.Type.
const (
	TypeRequest  = "request"
	TypeResponse = "response"
	TypeControl  = "control"
	TypeEvent    = "event"
)

// Values of Envelope.Name on an event.
const (
	EventHello            = "hello"
	EventClientGone       = "client_gone"
	EventBindResult       = "bind_result"
	EventBindPick         = "bind_pick"
	EventDebuggerDetached = "debugger_detached"
	EventGroupLost        = "group_lost"
	EventCaptchaDetected  = "captcha_detected"
	EventUserDone         = "user_done"
	EventDownloadPending  = "download_pending"
	EventDownloadDone     = "download_done"
	EventPromptResult     = "prompt_result"
)

// Values of Envelope.Name on a control message.
const (
	ControlPing       = "ping"
	ControlSetTabMode = "set_tab_mode"
	ControlBindPrompt = "bind_prompt"
	ControlCancel     = "cancel"
)

// Values of Envelope.From on a hello event.
const (
	FromHost      = "host"
	FromDaemon    = "daemon"
	FromExtension = "extension"
)

// Values of Envelope.Reason on a debugger_detached event.
const (
	ReasonCanceledByUser = "canceled_by_user"
	ReasonTargetClosed   = "target_closed"
)

// Values of the dialog type: FailureDialog.Type and the dialog of an act result.
const (
	DialogAlert        = "alert"
	DialogConfirm      = "confirm"
	DialogPrompt       = "prompt"
	DialogBeforeUnload = "beforeunload"
)

// Values of Envelope.Answer. AnswerDeclined serves bind_result and download_done.
// AnswerAllow, AnswerDecline, and AnswerStopped serve prompt_result.
const (
	AnswerConfirmed = "confirmed"
	AnswerDeclined  = "declined"
	AnswerAllowed   = "allowed"
	AnswerAllow     = "allow"
	AnswerDecline   = "decline"
	AnswerStopped   = "stopped"
)

// Values of Prompt.Kind and Grant.Kind (spec 17.4, Response with a prompt).
const (
	PromptSite      = "site"
	PromptProtected = "protected"
	PromptDownload  = "download"
	PromptTabAdd    = "tab_add"
)

// Values of Prompt.Rules and Grant.Rules, in the order of $defs.prompt_rule in
// the schema.
const (
	RuleSite           = "site"
	RulePattern        = "pattern"
	RuleSticky         = "sticky"
	RuleRForm          = "r_form"
	RuleRURL           = "r_url"
	RuleTargetPath     = "target_path"
	RuleDeclinedTarget = "declined_target"
	RuleNoFocus        = "no_focus"
	RuleAskEach        = "ask_each"
	RuleDownload       = "download"
	RuleTabAdd         = "tab_add"
	RuleFileUpload     = "file_upload"
	RuleClipboardRead  = "clipboard_read"
)

// Values of Envelope.Choice on a prompt_result with the answer allow.
const (
	ChoiceOnce    = "once"
	ChoiceSession = "session"
	ChoiceAlways  = "always"
)

// ErrorCode is a value of Error.Code.
type ErrorCode string

// Error codes, in the order of $defs.error_code in the schema.
const (
	CodeNoBrowser               ErrorCode = "no_browser"
	CodeLaunchFailed            ErrorCode = "launch_failed"
	CodeExtensionMissing        ErrorCode = "extension_missing"
	CodeAmbiguousBrowser        ErrorCode = "ambiguous_browser"
	CodeStaleRef                ErrorCode = "stale_ref"
	CodeCovered                 ErrorCode = "covered"
	CodeSiteNotAllowed          ErrorCode = "site_not_allowed"
	CodeSiteBlocked             ErrorCode = "site_blocked"
	CodeUserHasControl          ErrorCode = "user_has_control"
	CodeNotAttachable           ErrorCode = "not_attachable"
	CodeUnknownTab              ErrorCode = "unknown_tab"
	CodeDialogOpen              ErrorCode = "dialog_open"
	CodeUseTypeSecret           ErrorCode = "use_type_secret"
	CodeSecretNotFound          ErrorCode = "secret_not_found"
	CodeSecretSiteMismatch      ErrorCode = "secret_site_mismatch"
	CodeSecretsUnsafe           ErrorCode = "secrets_unsafe"
	CodeSecretAttempts          ErrorCode = "secret_attempts"
	CodeSecretVisible           ErrorCode = "secret_visible"
	CodeSecretDeclined          ErrorCode = "secret_declined"
	CodeDebuggerDetached        ErrorCode = "debugger_detached"
	CodePolicyRestricted        ErrorCode = "policy_restricted"
	CodeTimeout                 ErrorCode = "timeout"
	CodeBadArgs                 ErrorCode = "bad_args"
	CodeRepeatedFailure         ErrorCode = "repeated_failure"
	CodeProtocolMismatch        ErrorCode = "protocol_mismatch"
	CodeExtensionAsleep         ErrorCode = "extension_asleep"
	CodeProtectedActionDeclined ErrorCode = "protected_action_declined"
	CodePathBlocked             ErrorCode = "path_blocked"
	CodeTabHidden               ErrorCode = "tab_hidden"
	CodeBindDeclined            ErrorCode = "bind_declined"
	CodeNavigateFailed          ErrorCode = "navigate_failed"
	CodeCDPError                ErrorCode = "cdp_error"
	CodeStopped                 ErrorCode = "stopped"
	CodeDeclined                ErrorCode = "declined"
	CodeScriptOff               ErrorCode = "script_off"
	CodeNotRecording            ErrorCode = "not_recording"
	CodeClipboardDenied         ErrorCode = "clipboard_denied"
	CodeToolBlocked             ErrorCode = "tool_blocked"
	CodeFileAccessOff           ErrorCode = "file_access_off"
)

// ErrorSource is a value of Error.Source. It names the origin of a rule.
type ErrorSource string

// Rule sources.
const (
	SourceBuiltin      ErrorSource = "builtin"
	SourceUser         ErrorSource = "user"
	SourceOrganization ErrorSource = "organization"
)

var errorCodes = []ErrorCode{
	CodeNoBrowser,
	CodeLaunchFailed,
	CodeExtensionMissing,
	CodeAmbiguousBrowser,
	CodeStaleRef,
	CodeCovered,
	CodeSiteNotAllowed,
	CodeSiteBlocked,
	CodeUserHasControl,
	CodeNotAttachable,
	CodeUnknownTab,
	CodeDialogOpen,
	CodeUseTypeSecret,
	CodeSecretNotFound,
	CodeSecretSiteMismatch,
	CodeSecretsUnsafe,
	CodeSecretAttempts,
	CodeSecretVisible,
	CodeSecretDeclined,
	CodeDebuggerDetached,
	CodePolicyRestricted,
	CodeTimeout,
	CodeBadArgs,
	CodeRepeatedFailure,
	CodeProtocolMismatch,
	CodeExtensionAsleep,
	CodeProtectedActionDeclined,
	CodePathBlocked,
	CodeTabHidden,
	CodeBindDeclined,
	CodeNavigateFailed,
	CodeCDPError,
	CodeStopped,
	CodeDeclined,
	CodeScriptOff,
	CodeNotRecording,
	CodeClipboardDenied,
	CodeToolBlocked,
	CodeFileAccessOff,
}

var errorSources = []ErrorSource{SourceBuiltin, SourceUser, SourceOrganization}

// promptKinds and promptRules are the values of $defs.prompt_kind and
// $defs.prompt_rule, in the order of the schema.
var (
	promptKinds = []string{PromptSite, PromptProtected, PromptDownload, PromptTabAdd}
	promptRules = []string{
		RuleSite, RulePattern, RuleSticky, RuleRForm, RuleRURL, RuleTargetPath, RuleDeclinedTarget, RuleNoFocus,
		RuleAskEach, RuleDownload, RuleTabAdd, RuleFileUpload, RuleClipboardRead,
	}
)

// ErrEmptyMessage means a message has no bytes.
var ErrEmptyMessage = errors.New("proto: empty message")

// ErrBadEnvelope means a message is not an envelope.
var ErrBadEnvelope = errors.New("proto: not an envelope")

// Error is the error object of a failed response.
type Error struct {
	Code    ErrorCode   `json:"code"`
	Message string      `json:"message"`
	Fix     string      `json:"fix"`
	Source  ErrorSource `json:"source"`
}

// Error returns "<code>: <message>".
func (e Error) Error() string { return string(e.Code) + ": " + e.Message }

// FailurePage is the page block of a failed response (spec 17.3, Failure page).
// It holds page strings only, with exactly one of Cover and Dialog, and no url,
// title, or tab_id.
type FailurePage struct {
	Untrusted bool           `json:"untrusted"` // Always true on the wire: MarshalJSON sets it.
	Cover     *PageCover     `json:"cover,omitempty"`
	Dialog    *FailureDialog `json:"dialog,omitempty"`
}

// MarshalJSON writes untrusted as true in every case, because the schema has
// the const true and page strings are never trusted (spec 6.12). A FailurePage
// built with no Untrusted cannot reach the wire as trusted.
func (p FailurePage) MarshalJSON() ([]byte, error) {
	type plain FailurePage
	p.Untrusted = true
	return encodeJSON(plain(p))
}

// PageCover names the element that covers the target of a covered failure.
type PageCover struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

// FailureDialog is the open dialog of a dialog_open failure.
type FailureDialog struct {
	Type          string  `json:"type"`
	Message       string  `json:"message"`
	DefaultPrompt *string `json:"default_prompt,omitempty"` // "" is valid.
}

// Profile is one profile of Local State in the daemon hello (spec 17.3, Profile pick).
type Profile struct {
	Directory string `json:"directory"`
	Name      string `json:"name"`
}

// Grant is the grant of a response that ran on a grant or that a kept answer
// gave (spec 17.4, Grant and kept answer). Site is absent only for the kind
// tab_add.
type Grant struct {
	Kind   string      `json:"kind"`
	Rules  []string    `json:"rules"`
	Source ErrorSource `json:"source"`
	Site   string      `json:"site,omitempty"`
}

// Valid reports whether g has the form of $defs.grant: a known kind, one or more
// known rules with no repeat, a known source, and a site for each kind but tab_add,
// which has none. Decode checks no form, so a reader of a grant checks it here.
func (g Grant) Valid() bool {
	switch {
	case !slices.Contains(promptKinds, g.Kind), !slices.Contains(errorSources, g.Source), len(g.Rules) == 0:
		return false
	case (g.Site == "") != (g.Kind == PromptTabAdd):
		return false
	}
	for i, rule := range g.Rules {
		if !slices.Contains(promptRules, rule) || slices.Contains(g.Rules[:i], rule) {
			return false
		}
	}
	return true
}

// Prompt is the prompt of a response (spec 17.4, Response with a prompt): the
// fields of a Grant with the id of the prompt.
type Prompt struct {
	ID string `json:"id"`
	Grant
}

// Valid reports whether p has the form of $defs.prompt: an id and the form of a
// Grant.
func (p Prompt) Valid() bool { return p.ID != "" && p.Grant.Valid() }

// Lists is the lists object of the daemon hello (spec 17.4, Policy files).
// Envelope.Lists stays raw, so {} stays {}. Each list has omitzero, so an absent
// list and [] stay distinct.
type Lists struct {
	Block           []BlockItem         `json:"block,omitzero"`
	Names           []NameItem          `json:"names,omitzero"`
	Autocomplete    []AutocompleteItem  `json:"autocomplete,omitzero"`
	Paths           []PathItem          `json:"paths,omitzero"`
	BlockCategories []BlockCategoryItem `json:"block_categories,omitzero"`
	CategorySites   []CategorySiteItem  `json:"category_sites,omitzero"`
}

// BlockItem is one blocked host of Lists.Block, with an optional path prefix.
type BlockItem struct {
	Host   string      `json:"host"`
	Path   string      `json:"path,omitempty"`
	Source ErrorSource `json:"source"`
}

// NameItem is one accessible-name pattern of Lists.Names.
type NameItem struct {
	Text   string      `json:"text"`
	Source ErrorSource `json:"source"`
}

// AutocompleteItem is one autocomplete value of Lists.Autocomplete.
type AutocompleteItem struct {
	Value  string      `json:"value"`
	Source ErrorSource `json:"source"`
}

// PathItem is one path segment of Lists.Paths.
type PathItem struct {
	Segment string      `json:"segment"`
	Source  ErrorSource `json:"source"`
}

// BlockCategoryItem is one blocked category of Lists.BlockCategories.
type BlockCategoryItem struct {
	Category string      `json:"category"`
	Source   ErrorSource `json:"source"`
}

// CategorySiteItem is one site that a policy file puts into a category.
type CategorySiteItem struct {
	Category string      `json:"category"`
	Site     string      `json:"site"`
	Source   ErrorSource `json:"source"`
}

// Envelope is one message of any form on the inner links. Pointers and raw
// values keep absent and zero distinct where the schema allows both.
type Envelope struct {
	V      int    `json:"v"`
	ID     string `json:"id,omitempty"`
	Client string `json:"client,omitempty"`
	Type   string `json:"type"`

	Tool  string          `json:"tool,omitempty"`
	Args  json.RawMessage `json:"args,omitempty"` // Absent and {} stay distinct.
	Inner *bool           `json:"inner,omitempty"`

	OK     *bool           `json:"ok,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
	Page   *FailurePage    `json:"page,omitempty"`   // A failed response only (spec 17.3, Failure page).
	CDP    []string        `json:"cdp,omitzero"`     // [] stays [].
	Masked *bool           `json:"masked,omitempty"` // Only on the response to an act with action type. Absent means false.
	Prompt json.RawMessage `json:"prompt,omitempty"` // An object on a response (ResponsePrompt), a string on a prompt_result (PromptID).
	Grant  *Grant          `json:"grant,omitempty"`  // A response that ran on a grant, or that a kept answer gave.

	Name string `json:"name,omitempty"`

	From             string          `json:"from,omitempty"`
	ProtocolVersion  int             `json:"protocol_version,omitempty"`
	LBAVersion       string          `json:"lba_version,omitempty"` // The release version of the host or of the daemon (spec 17.6, S2).
	HostPID          *int            `json:"host_pid,omitempty"`
	ClientName       string          `json:"client_name,omitempty"`
	ClientPath       *string         `json:"client_path,omitempty"` // "" is valid.
	Lists            json.RawMessage `json:"lists,omitempty"`
	Label            json.RawMessage `json:"label,omitempty"`             // Absent, null, or a string.
	ProfileDirectory json.RawMessage `json:"profile_directory,omitempty"` // Absent, null, or a string.
	Paired           *bool           `json:"paired,omitempty"`
	Profiles         []Profile       `json:"profiles,omitzero"`        // [] stays [].
	ProfilesError    string          `json:"profiles_error,omitempty"` // "no_access": macOS refused the read of Local State (spec 17.6, S19).
	BrowserID        string          `json:"browser_id,omitempty"`
	ExtensionVersion *string         `json:"extension_version,omitempty"` // "" is valid.

	Answer string `json:"answer,omitempty"`
	Choice string `json:"choice,omitempty"` // A prompt_result with the answer allow.
	TabID  *int   `json:"tab_id,omitempty"` // 0 is valid.
	TabIDs []int  `json:"tab_ids,omitzero"`
	Reason string `json:"reason,omitempty"`
}

// SetTabModeArgs is the args object of a set_tab_mode control message.
type SetTabModeArgs struct {
	TabID  int    `json:"tab_id"`
	Mode   string `json:"mode"`
	Reason string `json:"reason"`
	Match  string `json:"match"`
}

// FormFillArgs is the args of the inner request form_fill (spec 17.5, AM1, AM41).
// Fields are the fields that the extension fills. FormFill is the client input, with
// no secret, no field, and no index, the same on the secret_site steps, so that both
// requests have one grant hash, also when the daemon leaves a field out (AM41).
// Fields is required on the wire, also with no field: a nil slice encodes as null,
// which the schema refuses, so build it with make, not with append on nil.
type FormFillArgs struct {
	TabID    int         `json:"tab_id"`
	Fields   []FillField `json:"fields"`
	FormFill []FillInput `json:"form_fill"`
	QuietMS  *int        `json:"quiet_ms,omitempty"`
}

// FillInput is one field of the client input, with no secret (AM41). A secret field
// of the client is only its Ref here.
type FillInput struct {
	Ref    string  `json:"ref"`
	Value  *string `json:"value,omitempty"`
	Option *string `json:"option,omitempty"`
}

// Index is the place of the field in the input of the client (AM23). The result has
// the same Index on each field. Fields can be empty: when each field failed in the
// daemon, the daemon sends the request with no field, for the page header. A field
// has exactly one of Value, Option, and Secret. Field is the key name of a secret
// field, and it is there exactly when Secret is there (AM41): the extension needs it
// for rule (1) of ruling R7 (extension/src/tools/act.ts reads args.field for it).
type FillField struct {
	Index  int         `json:"index"`
	Ref    string      `json:"ref"`
	Value  *string     `json:"value,omitempty"`
	Option *string     `json:"option,omitempty"`
	Field  string      `json:"field,omitempty"`
	Secret *FillSecret `json:"secret,omitempty"`
}

// FillSecret has the shape of the secret of act type_secret (spec 17.4, Secrets).
type FillSecret struct {
	Site  string `json:"site"`
	Value string `json:"value"`
}

// SecretSiteArgs is the args of the inner request secret_site (spec 17.4, Secrets).
// FormFill is set only for a step of a form_fill (AM21, AM41): the client input, the
// same list as FormFillArgs.FormFill, so hashInput gives both requests one hash.
type SecretSiteArgs struct {
	TabID    int         `json:"tab_id"`
	Ref      string      `json:"ref"`
	FormFill []FillInput `json:"form_fill,omitempty"`
}

// FileUploadArgs is the args of the inner request file_upload (spec 17.5, AM4). Path
// is the path that the daemon checked and resolved (D22). Shown is the same path with
// "~" for the home folder, made by the daemon from paths.Home, for prompt Q5. Size is
// the size in bytes.
type FileUploadArgs struct {
	TabID   int    `json:"tab_id"`
	Ref     string `json:"ref"`
	Path    string `json:"path"`
	Shown   string `json:"shown"`
	Size    int64  `json:"size"`
	QuietMS *int   `json:"quiet_ms,omitempty"` // forward adds it for a quiet tool (withQuietMS in tools.go).
}

// The defaults of Level and Max are behavior of the extension (AM41), so both are
// optional on the wire: the daemon forwards the args of the client as they are.
type DownloadsListArgs struct {
	Max *int `json:"max,omitempty"` // Default 10.
}
type ClipboardArgs struct {
	TabID int    `json:"tab_id"`
	Op    string `json:"op"`             // "read" or "write"
	Text  string `json:"text,omitempty"` // write only
}
type ConsoleReadArgs struct {
	TabID int    `json:"tab_id"`
	Level string `json:"level,omitempty"` // "error", "warning", or "all". Default "all".
	Max   *int   `json:"max,omitempty"`   // Default 20.
}
type NetworkReadArgs struct {
	TabID int    `json:"tab_id"`
	ID    string `json:"id,omitempty"`
	Max   *int   `json:"max,omitempty"` // Default 20.
}
type RecordGIFArgs struct {
	TabID int    `json:"tab_id"`
	Op    string `json:"op"` // "start" or "stop"
}

// EvalJSArgs has no frame: the script runs in the top document only (AM5).
type EvalJSArgs struct {
	TabID  int    `json:"tab_id"`
	Script string `json:"script"`
}

// RecordGIFStop is the result field of the inner response to record_gif with op
// stop: each frame as JPEG bytes, in the order of the steps (D26, D27). The wire has
// each frame as a base64 string, which encoding/json decodes into the bytes.
type RecordGIFStop struct {
	Frames  [][]byte `json:"frames"`
	Skipped int      `json:"skipped"`
}

// BindPromptArgs is the args object of a bind_prompt control message.
type BindPromptArgs struct {
	BrowserID        string `json:"browser_id"`
	Label            string `json:"label"`
	ProfileDirectory string `json:"profile_directory"`
	ClientName       string `json:"client_name"`
	ClientPath       string `json:"client_path"`
}

// CancelArgs is the args object of a cancel control message: the id of the request
// to end (spec 17.5, Cancel of a call).
type CancelArgs struct {
	ID string `json:"id"`
}

// Route holds the two fields that the host reads to relay a message.
type Route struct {
	Type   string `json:"type"`
	Client string `json:"client"`
}

// NewError returns an Error. It fails if message or fix is empty, or if code or
// source is not in the schema.
func NewError(code ErrorCode, message, fix string, source ErrorSource) (Error, error) {
	switch {
	case !slices.Contains(errorCodes, code):
		return Error{}, fmt.Errorf("proto: unknown error code %q", code)
	case message == "":
		return Error{}, errors.New("proto: error message is empty")
	case fix == "":
		return Error{}, errors.New("proto: error fix is empty")
	case !slices.Contains(errorSources, source):
		return Error{}, fmt.Errorf("proto: unknown error source %q", source)
	}
	return Error{Code: code, Message: message, Fix: fix, Source: source}, nil
}

// MustError is NewError for literal call sites. It panics where NewError fails.
func MustError(code ErrorCode, message, fix string, source ErrorSource) Error {
	e, err := NewError(code, message, fix, source)
	if err != nil {
		panic(err)
	}
	return e
}

// NewRequest returns a request envelope. It fails if id or tool is empty, because
// the schema requires both. Nil args becomes {}. Other args must encode to a JSON
// object.
func NewRequest(id, tool string, args any) (Envelope, error) {
	if id == "" || tool == "" {
		return Envelope{}, errors.New("proto: request needs an id and a tool")
	}
	raw, err := object("args", args, json.RawMessage("{}"))
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{V: ProtocolVersion, ID: id, Type: TypeRequest, Tool: tool, Args: raw}, nil
}

// NewResponseOK returns a successful response envelope. It fails if id is empty,
// because the waiting caller matches on it. Nil result becomes {}. Other results
// must encode to a JSON object.
func NewResponseOK(id string, result any) (Envelope, error) {
	if id == "" {
		return Envelope{}, errors.New("proto: response needs an id")
	}
	raw, err := object("result", result, json.RawMessage("{}"))
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{V: ProtocolVersion, ID: id, Type: TypeResponse, OK: new(true), Result: raw}, nil
}

// NewResponseError returns a failed response envelope.
func NewResponseError(id string, e Error) Envelope {
	return Envelope{V: ProtocolVersion, ID: id, Type: TypeResponse, OK: new(false), Error: &e}
}

// NewControl returns a control envelope. It fails if id or name is empty, because
// the schema requires both. Nil args stays absent. Other args must encode to a
// JSON object.
func NewControl(id, name string, args any) (Envelope, error) {
	if id == "" || name == "" {
		return Envelope{}, errors.New("proto: control needs an id and a name")
	}
	raw, err := object("args", args, nil)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{V: ProtocolVersion, ID: id, Type: TypeControl, Name: name, Args: raw}, nil
}

// Decode parses one envelope. It ignores unknown fields and keeps unknown error
// codes, so a message from another build still decodes. It returns
// ErrBadEnvelope if the message has no type.
func Decode(raw []byte) (Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		return Envelope{}, err
	}
	if e.Type == "" {
		return Envelope{}, ErrBadEnvelope
	}
	return e, nil
}

// Encode returns the JSON of e with no trailing newline. The codec adds the
// framing.
func Encode(e Envelope) ([]byte, error) { return encodeJSON(e) }

// EncodeValue returns the JSON of any value with no trailing newline. It has the
// escape rules of Encode, so <, >, and & stay as they are.
func EncodeValue(v any) ([]byte, error) { return encodeJSON(v) }

// PeekRoute reads the type and client of a message and skips all other values.
// It returns ErrBadEnvelope if the message has no type.
func PeekRoute(raw []byte) (Route, error) {
	var r Route
	if err := json.Unmarshal(raw, &r); err != nil {
		return Route{}, err
	}
	if r.Type == "" {
		return Route{}, ErrBadEnvelope
	}
	return r, nil
}

// HelloVersions is what PeekHello reads: who sent the hello, its protocol, and the
// release texts. A missing or malformed value is the zero value.
type HelloVersions struct {
	From      string // FromHost, FromDaemon, or FromExtension.
	Protocol  int    // protocol_version, or v when protocol_version is absent.
	LBA       string // lba_version. "" for a build of protocol 4 or less (E9).
	Extension string // extension_version.
}

// helloPeek holds the raw values that PeekHello reads. Each one stays raw, so a
// value with another JSON type cannot fail the read of the line.
type helloPeek struct {
	Type             json.RawMessage `json:"type"`
	Name             json.RawMessage `json:"name"`
	From             json.RawMessage `json:"from"`
	V                json.RawMessage `json:"v"`
	ProtocolVersion  json.RawMessage `json:"protocol_version"`
	LBAVersion       json.RawMessage `json:"lba_version"`
	ExtensionVersion json.RawMessage `json:"extension_version"`
}

// PeekHello reads the versions of a hello and no other field (spec 17.6, S3). It
// reports false for a line that is not a hello event. It does not fail on a field
// that this build does not know, or on a known field with another JSON type: a
// missing or malformed value is the zero value.
func PeekHello(raw []byte) (HelloVersions, bool) {
	var p helloPeek
	if err := json.Unmarshal(raw, &p); err != nil {
		return HelloVersions{}, false
	}
	if peek[string](p.Type) != TypeEvent || peek[string](p.Name) != EventHello {
		return HelloVersions{}, false
	}
	return HelloVersions{
		From:      peek[string](p.From),
		Protocol:  cmp.Or(peek[int](p.ProtocolVersion), peek[int](p.V)),
		LBA:       peek[string](p.LBAVersion),
		Extension: peek[string](p.ExtensionVersion),
	}, true
}

// PeekV reads the number v of a line and no other field (spec 17.6, S3). It
// reports false when the line is no JSON object, or when v is absent or is no
// integer number.
func PeekV(raw []byte) (int, bool) {
	var p struct {
		V json.RawMessage `json:"v"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return 0, false
	}
	var v *int
	if err := json.Unmarshal(p.V, &v); err != nil || v == nil {
		return 0, false
	}
	return *v, true
}

// peek decodes one raw value by itself. An absent value, a null, or a value of
// another JSON type gives the zero value.
func peek[T any](raw json.RawMessage) T {
	var v T
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		var zero T
		return zero
	}
	return v
}

// ResponsePrompt returns the prompt object of a response. It returns nil if e has
// no prompt, and an error if the value is not an object, as on a prompt_result.
func (e Envelope) ResponsePrompt() (*Prompt, error) {
	if len(e.Prompt) == 0 {
		return nil, nil
	}
	var p Prompt
	if err := json.Unmarshal(e.Prompt, &p); err != nil {
		return nil, fmt.Errorf("proto: prompt: %w", err)
	}
	return &p, nil
}

// PromptID returns the prompt id of a prompt_result event. It returns "" if e has
// no prompt, and an error if the value is not a string, as on a response.
func (e Envelope) PromptID() (string, error) {
	if len(e.Prompt) == 0 {
		return "", nil
	}
	var id string
	if err := json.Unmarshal(e.Prompt, &id); err != nil {
		return "", fmt.Errorf("proto: prompt id: %w", err)
	}
	return id, nil
}

// SetClient returns raw with client set as its only client key. Case variants
// such as Client are removed, because a Go reader matches them too. Fields this
// build does not know stay, and keys come out sorted. Duplicate keys collapse,
// so the value of the host always wins. It returns ErrBadEnvelope if raw is
// null.
func SetClient(raw []byte, client string) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, ErrBadEnvelope
	}
	value, err := encodeJSON(client)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(fields, func(k string, _ json.RawMessage) bool {
		return strings.EqualFold(k, "client")
	})
	fields["client"] = value
	return encodeJSON(fields)
}

// encodeJSON returns the JSON of v with no trailing newline. It does not escape
// <, >, or &, because json.Marshal escapes them in raw values too, and that
// grows a message toward a size limit. U+2028 and U+2029 come out as the
// six-character escapes \u2028 and \u2029, also in raw values, because the
// Go 1.27 default encoding/json keeps that escape on. The decoded value does
// not change.
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// object returns the JSON of v and fails unless it is an object. field names v
// in the error. An untyped nil v returns ifNil.
func object(field string, v any, ifNil json.RawMessage) (json.RawMessage, error) {
	if v == nil {
		return ifNil, nil
	}
	raw, err := encodeJSON(v)
	if err != nil {
		return nil, fmt.Errorf("proto: %s: %w", field, err)
	}
	if !bytes.HasPrefix(raw, []byte("{")) {
		return nil, fmt.Errorf("proto: %s is not a JSON object", field)
	}
	return raw, nil
}
