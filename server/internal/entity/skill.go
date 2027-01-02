package entity

import (
	"encoding/json"
	"time"
)

// MaxSkillBytes is the most all the files of a skill may hold together.
const MaxSkillBytes = 512 << 10

// Skill is one skill: a folder under skills/ as committed, or as an agent proposes it.
type Skill struct {
	Name, Description string
	Version           string // a hash of every file in the folder
	Sensitive         bool
	Asset             string      // from the owner's approval; empty shows it to nobody
	Files             []SkillFile // SKILL.md first
}

// SkillFile is one text file of a skill.
type SkillFile struct{ Path, Text string } // the path is within the skill's folder

// CommittedFile is a file under a skill's folder in the last commit. One that cannot be shown
// says why in Unshown.
type CommittedFile struct{ Path, Text, Unshown string }

// SkillProposal is a new or changed skill an agent asks the owner to approve. Nothing loads it.
type SkillProposal struct {
	Name             string
	Files            []SkillFile
	Source           string
	Author           string // from the sign-in, never from the agent's text
	WorksWith, Needs []string
	Sensitivity      string // "normal", "sensitive" or "" if not given
	Asset            string // where the agent suggests it belongs; the owner decides
	Proposed         time.Time
}

// SkillApproval is the owner's approval of one version of a skill.
type SkillApproval struct {
	Version string `json:"version"`
	Date    string `json:"date,omitempty"`
	// Sensitive is what the owner chose. Nil leaves it to the skill's front matter.
	Sensitive *bool `json:"sensitive,omitempty"`
	// Asset is what the owner chose. Without one no agent gets the skill.
	Asset string `json:"asset,omitempty"`
}

// UnmarshalJSON also reads an entry of the list's first form, which was the version alone.
func (a *SkillApproval) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		*a = SkillApproval{}
		return json.Unmarshal(b, &a.Version)
	}
	type fields SkillApproval
	return json.Unmarshal(b, (*fields)(a))
}

// SkillChange asks the committer to make skills/<name>/ hold exactly these files; no files
// deletes it.
type SkillChange struct {
	Name    string      `json:"name"`
	Files   []SkillFile `json:"files"`
	Base    string      `json:"base"` // Git's id of the committed folder the owner saw; "" if none
	Message string      `json:"message"`
}
