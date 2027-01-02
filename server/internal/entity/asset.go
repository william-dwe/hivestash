package entity

// What the owner can give an asset.
const (
	KindWiki  = "wiki"
	KindNote  = "note" // still in the inbox
	KindRaw   = "raw"
	KindSkill = "skill"
)

// AssetItem names one thing to give an asset, as the owner was shown it.
type AssetItem struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

// AssetChange asks the committer to give all the items the asset, or none of them.
type AssetChange struct {
	Asset string      `json:"asset"`
	Items []AssetItem `json:"items"`
}

// AssetHolder is a page, note, original or approved skill. Its Document has the asset, empty if
// there is no valid one, so that only the owner sees it; Reason then says why if it is not simply
// missing. Blocked means that its file has to be repaired first.
type AssetHolder struct {
	AssetItem
	Document Document
	Reason   string
	Blocked  bool
}
