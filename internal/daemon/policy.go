package daemon

import (
	"encoding/json"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

// policyStatus is the six policy values of browser_status and of its audit end
// line (spec 17.4, Policy files, item 8). A value names no file, no path, and no
// item.
type policyStatus struct {
	User                policy.Status
	Organization        policy.Status
	UserRules           int
	UserSkipped         int
	OrganizationRules   int
	OrganizationSkipped int
}

// policyState is what the daemon took from the two policy files at start. It
// stays as it is until the daemon ends, but for dropLists.
type policyState struct {
	lists  json.RawMessage // The lists object of each hello, with all six keys.
	status policyStatus
}

// newPolicyState returns the state of these two files: the user items first, then
// the organization items. A file that is not ok has no item and no count.
func newPolicyState(user, organization policy.File) policyState {
	lists, _ := proto.EncodeValue(policy.Merge(user, organization)) // Lists always encode.
	return policyState{
		lists: lists,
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
// until the client starts the daemon again. Only this log names a status with its
// file, and it has no text of a file: no MCP result names a file or a path (spec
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

// dropLists empties the lists, for a hello that is too large with them. Each file
// that had rules gets the status too_large, with no count. It reports false if no
// file had a rule, so the lists are not what made the hello large.
func (d *Daemon) dropLists() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := &d.policy.status
	if s.UserRules == 0 && s.OrganizationRules == 0 {
		return false
	}
	if s.UserRules > 0 {
		s.User, s.UserRules, s.UserSkipped = policy.StatusTooLarge, 0, 0
	}
	if s.OrganizationRules > 0 {
		s.Organization, s.OrganizationRules, s.OrganizationSkipped = policy.StatusTooLarge, 0, 0
	}
	d.policy.lists = newPolicyState(policy.File{}, policy.File{}).lists
	return true
}
