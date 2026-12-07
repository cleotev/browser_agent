package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/uploads"
)

// file_upload (spec 17.5, file_upload, items 1 to 3; D21, D22, AM4, AM41, AM64). The daemon
// checks the path (internal/uploads) before any request: a refused path gets path_blocked
// with no request, so no prompt opens and the end line has no cdp list (CC3). Else one
// request file_upload goes through forward (callTab, so a tab in the blocked set sends
// nothing, and sendWithPrompt, so the protected prompt of the extension gets the prompt
// wait), with path resolved, shown, size, and the quiet_ms of forward. No text of this file
// holds a path or a file name.

const toolFileUpload = "file_upload"

func init() { toolOverrides[toolFileUpload] = (*Daemon).fileUpload }

// fileUpload is the handler of file_upload. The loop key and the start line read the args
// of the client, so the log has path as the client gave it (D15), and the request has the
// path that the check resolved.
func (d *Daemon) fileUpload(ctx context.Context, args checkedArgs, req *mcp.CallToolRequest) toolOutcome {
	var call struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args.Raw, &call) // checkArgs passed it.
	checked, err := uploads.Check(call.Path, d.cfg.Settings.SecretsFile)
	switch {
	case errors.Is(err, uploads.ErrBlocked):
		return failed(pathBlocked())
	case errors.Is(err, uploads.ErrBadPath):
		return failed(fieldRefusal("path must be an absolute path, or a path that starts with ~/",
			"Set path to an absolute path, or to a path that starts with ~/."))
	case err != nil: // uploads.ErrNotFile
		return failed(fieldRefusal("path is not a file.", "Set path to a file that exists, not to a folder."))
	}
	path, _ := proto.EncodeValue(checked.Path) // A string always encodes.
	shown, _ := proto.EncodeValue(checked.Shown)
	raw := withArg(args.Raw, "path", path, false)
	raw = withArg(raw, "shown", shown, false)
	args.Raw = withArg(raw, "size", json.RawMessage(strconv.FormatInt(checked.Size, 10)), false)
	return d.forward(ctx, args, req)
}

// pathBlocked is the refusal of a path in a refused folder, or of a refused file (spec 17.5,
// Error codes; D22). It names no path.
func pathBlocked() proto.Error {
	return proto.MustError(proto.CodePathBlocked, "LBA does not upload files from this folder.",
		"Choose a file outside the folders of keys, passwords, and LBA.", proto.SourceBuiltin)
}
