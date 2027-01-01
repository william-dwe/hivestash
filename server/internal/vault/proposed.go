package vault

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// The longest a path within a skill, and one part of it, may be.
const (
	maxSkillPath = 200
	maxSkillPart = 100
)

// Visible writes out, as <U+....>, the characters that would be obeyed or not seen: escape
// codes, carriage returns, text direction marks, invisible characters, unusual spaces and private-use or blank ones.
// New lines and tabs stay.
func Visible(text string) string {
	var out strings.Builder
	for _, r := range text {
		if r != '\n' && r != '\t' && r != ' ' && (r == '\u2800' || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Co,
			unicode.Zs, unicode.Zl, unicode.Zp, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)) {
			fmt.Fprintf(&out, "<%U>", r)
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

// ProposedSkill is Skill for files that did not come from a commit, so that their number,
// size and paths are checked too.
func ProposedSkill(name string, files []entity.SkillFile) (entity.Skill, error) {
	if len(files) > MaxSkillFiles {
		return entity.Skill{}, fmt.Errorf("a skill holds at most %d files", MaxSkillFiles)
	}
	size := 0
	taken := map[string]bool{} // files and folders, without regard to case
	folders := map[string]bool{}
	for _, f := range files {
		if size += len(f.Text); size > MaxSkillBytes {
			return entity.Skill{}, fmt.Errorf("a skill holds at most %d bytes", MaxSkillBytes)
		}
		if err := skillPath(f.Path); err != nil {
			return entity.Skill{}, fmt.Errorf("path %+q: %w", f.Path, err)
		}
		p := strings.ToLower(f.Path)
		if taken[p] {
			return entity.Skill{}, fmt.Errorf("path %+q is given twice", f.Path)
		}
		taken[p] = true
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			folders[d] = true
		}
	}
	for p := range taken {
		if folders[p] {
			return entity.Skill{}, fmt.Errorf("%+q is both a file and a folder", p)
		}
	}
	return Skill(name, files)
}

// gitAliasRe matches the other spellings of .git that Git refuses, and would leave out.
var gitAliasRe = regexp.MustCompile(`(?i)^git~1($|[ .:])`)

// skillPath allows a plain relative path with no hidden parts: none that leads out, and
// none that Git or the committer reads as its own.
func skillPath(p string) error {
	switch {
	case p == "" || len(p) > maxSkillPath:
		return fmt.Errorf("must be 1 to %d bytes", maxSkillPath)
	case p != path.Clean(p) || path.IsAbs(p) || strings.Contains(p, `\`):
		return errors.New("must be a plain relative path")
	case strings.ContainsFunc(p, unicode.IsControl) || Visible(p) != p:
		return errors.New("holds characters that cannot be seen")
	}
	for _, part := range strings.Split(p, "/") {
		if strings.HasPrefix(part, ".") || len(part) > maxSkillPart {
			return fmt.Errorf("no part may start with a dot or exceed %d bytes", maxSkillPart)
		}
		if gitAliasRe.MatchString(part) {
			return errors.New("is another spelling of .git, which Git refuses")
		}
	}
	return nil
}
