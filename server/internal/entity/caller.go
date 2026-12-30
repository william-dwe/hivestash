// Package entity holds the types every layer shares. It imports no other package of this module.
package entity

import "slices"

// Scopes a connection can hold.
const (
	ScopeSave      = "save"
	ScopeCapture   = "capture"
	ScopeMaintain  = "maintain"
	ScopeSensitive = "sensitive"
	ScopeOffline   = "offline_access"
)

// Caller is the signed-in agent behind a request.
type Caller struct {
	ClientID, Name string
	Scopes         []string
}

func (c Caller) has(scopes ...string) bool {
	return slices.ContainsFunc(c.Scopes, func(s string) bool { return slices.Contains(scopes, s) })
}

// CanSave reports whether the caller may add notes.
func (c Caller) CanSave() bool { return c.has(ScopeSave, ScopeCapture, ScopeMaintain) }

// CanRead reports whether the caller may search and read.
func (c Caller) CanRead() bool { return c.has(ScopeCapture, ScopeMaintain) }

// SeesSensitive reports whether the owner let this caller see sensitive content.
func (c Caller) SeesSensitive() bool { return c.has(ScopeSensitive) }

// Author is how the caller is recorded on a note.
func (c Caller) Author() string {
	if c.Name == "" {
		return c.ClientID
	}
	return c.Name + " (" + c.ClientID + ")"
}
