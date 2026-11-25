package daemon

import (
	"bytes"
	"encoding/json"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

// policyStatus is the six policy values of browser_status and of its audit end
// line.
type policyStatus = policy.Summary

// policyState is what the daemon took from the two policy files at start. It
// stays as it is until the daemon ends, but for dropLists.
type policyState struct {
	lists  json.RawMessage // The lists object of each hello, with all six keys.
	status policyStatus
	// The lists object with the organization items alone, for dropLists. It is
	// encoded at start, so no item keeps the text of the file alive and no encode
	// runs under d.mu.
	orgLists json.RawMessage
}

// newPolicyState returns the state of these two files: the user items first, then
// the organization items. A file that is not ok has no item and no count.
func newPolicyState(user, organization policy.File) policyState {
	return policyState{
		lists:    encodeLists(user, organization),
		orgLists: encodeLists(policy.File{}, organization),
		status: policyStatus{
			User:                user.Status,
			Organization:        organization.Status,
			UserRules:           user.Rules,
			UserSkipped:         user.Skipped,
			OrganizationRules:   organization.Rules,
			OrganizationSkipped: organization.Skipped,
		},
	}
}

// loadPolicy reads both policy files, once. A later edit of a file has no effect
// until the client starts the daemon again. The log says which file has which
// status, and it has no text of a file. No MCP result names a file or a path (spec
// 17, refusal text).
func (d *Daemon) loadPolicy() {
	user := policy.File{Status: policy.StatusUnsafe} // A path that fails is a file that cannot be read.
	if path, err := paths.UserPolicyPath(); err != nil {
		d.logf("user policy: %v", err)
	} else {
		user = policy.ReadUser(path)
	}
	organization := policy.ReadOrganization(paths.OrgPolicyPath())
	d.logPolicy("user", user)
	d.logPolicy("organization", organization)

	d.mu.Lock()
	d.policy = newPolicyState(user, organization)
	d.mu.Unlock()
}

// logPolicy logs a status that is not none or ok, and the lines of the items that
// the reader left out.
func (d *Daemon) logPolicy(name string, f policy.File) {
	switch {
	case f.Status != policy.StatusNone && f.Status != policy.StatusOK:
		d.logf("%s policy: the file is %s, so it gives no rule", name, f.Status)
	case f.Skipped > 0:
		d.logf("%s policy: left out %d items, at lines %s", name, f.Skipped, f.SkippedText())
	}
}

// policyNow returns the policy state.
func (d *Daemon) policyNow() policyState {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.policy
}

// noLists is the lists object with no item: all six keys, each [].
var noLists = encodeLists(policy.File{}, policy.File{})

// encodeLists returns the lists object of a hello with the items of these two
// files.
func encodeLists(user, organization policy.File) json.RawMessage {
	lists, _ := proto.EncodeValue(policy.Merge(user, organization)) // Lists always encode.
	return lists
}

// dropLists returns the lists for a hello that is too large with tried, and the
// file whose items it dropped (spec 17.4, Policy files, item 7). The user items
// go first, so the lists hold the organization items alone: no user file can
// switch off a rule of the organization. Only lists with no user item drop the
// organization items, and then the lists are empty. The file whose items go gets
// the status too_large, with no count. If another link dropped items since tried,
// it returns the lists of now and drops nothing. With no item left it returns
// tried and "".
func (d *Daemon) dropLists(tried json.RawMessage) (json.RawMessage, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := &d.policy
	if !bytes.Equal(p.lists, tried) {
		return p.lists, ""
	}
	s := &p.status
	switch {
	case s.UserRules > 0:
		s.User, s.UserRules, s.UserSkipped = policy.StatusTooLarge, 0, 0
		p.lists, p.orgLists = p.orgLists, nil // No later drop reads it.
		return p.lists, "user"
	case s.OrganizationRules > 0:
		s.Organization, s.OrganizationRules, s.OrganizationSkipped = policy.StatusTooLarge, 0, 0
		p.lists, p.orgLists = noLists, nil
		return p.lists, "organization"
	}
	return tried, ""
}
