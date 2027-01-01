// Package entity holds the types every layer shares. It imports no other package of this module.
package entity

import (
	"slices"
	"time"
)

// Scopes a connection can hold.
const (
	ScopeRead      = "read"
	ScopeSave      = "save"
	ScopeCapture   = "capture"
	ScopeMaintain  = "maintain"
	ScopeSensitive = "sensitive"
	ScopeOffline   = "offline_access"
)

// Agent is a client that holds a sign-in or a key.
type Agent struct {
	ClientID string    `json:"client"`
	Name     string    `json:"name"`
	Since    time.Time `json:"since"` // its latest sign-in or renewal
	Scopes   []string  `json:"scopes"`
	// Key is set for a key the owner made; Used is when it was last used.
	Key  bool       `json:"key"`
	Used *time.Time `json:"used,omitempty"`
	// Token is the key itself, filled only in the owner's list.
	Token string `json:"token,omitempty"`
}

func (a Agent) has(scopes ...string) bool {
	return slices.ContainsFunc(a.Scopes, func(s string) bool { return slices.Contains(scopes, s) })
}

// CanSave reports whether the agent may add notes.
func (a Agent) CanSave() bool { return a.has(ScopeSave, ScopeCapture, ScopeMaintain) }

// CanRead reports whether the agent may search and read.
func (a Agent) CanRead() bool { return a.has(ScopeRead, ScopeCapture, ScopeMaintain) }

// CanSeeSensitive reports whether the owner let this agent see sensitive content.
func (a Agent) CanSeeSensitive() bool { return a.has(ScopeSensitive) }

// Widest returns the scopes that stand for all of held together: the one permission that
// covers whatever any of them can do, and sensitive if any of them has it.
func Widest(held ...[]string) []string {
	all := Agent{Scopes: slices.Concat(held...)}
	var scopes []string
	switch {
	case all.has(ScopeMaintain):
		scopes = []string{ScopeMaintain}
	case all.CanSave() && all.CanRead():
		scopes = []string{ScopeCapture}
	case all.CanSave():
		scopes = []string{ScopeSave}
	case all.CanRead():
		scopes = []string{ScopeRead}
	}
	for _, s := range []string{ScopeSensitive, ScopeOffline} {
		if all.has(s) {
			scopes = append(scopes, s)
		}
	}
	return scopes
}

// Author is how the agent is recorded on a note.
func (a Agent) Author() string {
	if a.Name == "" {
		return a.ClientID
	}
	return a.Name + " (" + a.ClientID + ")"
}
