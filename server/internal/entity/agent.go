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

// Roles an agent can hold. It may hold several.
const (
	RoleReader = "reader"
	RoleWriter = "writer"
)

// AssetGeneral is the one reserved asset name. Every other name stands for a client.
const AssetGeneral = "general"

// RolesOf returns the roles that granted scopes stand for. Keys and sign-ins made before there
// were roles hold only scopes.
func RolesOf(scopes []string) []string {
	has := func(any ...string) bool {
		return slices.ContainsFunc(scopes, func(s string) bool { return slices.Contains(any, s) })
	}
	var roles []string
	if has(ScopeRead, ScopeCapture, ScopeMaintain) {
		roles = append(roles, RoleReader)
	}
	if has(ScopeSave, ScopeCapture, ScopeMaintain) {
		roles = append(roles, RoleWriter)
	}
	return roles
}

// ScopeOf is the one scope that stands for these roles, or "" if they are not roles.
func ScopeOf(roles []string) string {
	if slices.ContainsFunc(roles, func(r string) bool { return r != RoleReader && r != RoleWriter }) {
		return ""
	}
	reads, writes := slices.Contains(roles, RoleReader), slices.Contains(roles, RoleWriter)
	switch {
	case reads && writes:
		return ScopeCapture
	case reads:
		return ScopeRead
	case writes:
		return ScopeSave
	}
	return ""
}

// assetsField is where a sign-in's session keeps its assets. They are not scopes, because
// scopes are shown to clients.
const assetsField = "assets"

// SessionAssets is what a sign-in's session keeps beside its scopes.
func SessionAssets(assets []string) map[string]any { return map[string]any{assetsField: assets} }

// AssetsIn reads the list back, also as JSON returns it. Anything else holds no asset.
func AssetsIn(session map[string]any) []string {
	switch list := session[assetsField].(type) {
	case []string:
		return slices.Clone(list)
	case []any:
		var assets []string
		for _, v := range list {
			if a, ok := v.(string); ok {
				assets = append(assets, a)
			}
		}
		return assets
	}
	return nil
}

// Agent is a client that holds a sign-in or a key.
type Agent struct {
	ClientID string    `json:"client"`
	Name     string    `json:"name"`
	Since    time.Time `json:"since"` // its latest sign-in or renewal
	// Scopes are what was granted, as the web app shows it. Roles and Assets decide.
	Scopes []string `json:"scopes"`
	Roles  []string `json:"roles"`
	Assets []string `json:"assets"`
	// Key is set for a key the owner made; Used is when it was last used.
	Key  bool       `json:"key"`
	Used *time.Time `json:"used,omitempty"`
	// Token is the key itself, filled only in the owner's list.
	Token string `json:"token,omitempty"`
}

// CanSave reports whether the agent may add notes.
func (a Agent) CanSave() bool { return slices.Contains(a.Roles, RoleWriter) }

// CanRead reports whether the agent may search and read.
func (a Agent) CanRead() bool { return slices.Contains(a.Roles, RoleReader) }

// CanSeeSensitive reports whether the owner let this agent see sensitive content.
func (a Agent) CanSeeSensitive() bool { return slices.Contains(a.Scopes, ScopeSensitive) }

// Widest returns the scopes that stand for all of held together: the one permission that
// covers whatever any of them can do, and sensitive if any of them has it.
func Widest(held ...[]string) []string {
	all := slices.Concat(held...)
	var scopes []string
	if slices.Contains(all, ScopeMaintain) {
		scopes = []string{ScopeMaintain}
	} else if s := ScopeOf(RolesOf(all)); s != "" {
		scopes = []string{s}
	}
	for _, s := range []string{ScopeSensitive, ScopeOffline} {
		if slices.Contains(all, s) {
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
