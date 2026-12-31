package entity

// Verdict is the owner's word on one version of a wiki page.
type Verdict struct {
	Path     string `json:"path"`
	Version  string `json:"version"`
	Verified bool   `json:"verified"`
}
