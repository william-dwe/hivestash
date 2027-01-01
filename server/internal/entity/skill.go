package entity

// Skill is one approved skill: a folder under skills/ as it was committed.
type Skill struct {
	Name, Description string
	Version           string // a hash of every file in the folder
	Sensitive         bool
	Files             []SkillFile // SKILL.md first
}

// SkillFile is one text file of a skill.
type SkillFile struct{ Path, Text string } // the path is within the skill's folder
