package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// The most a skill may hold.
const (
	MaxSkillFiles = 100
	MaxSkillBytes = entity.MaxSkillBytes // all its files together
)

const skillFile = "SKILL.md"

var (
	skillNameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	yamlPairRe  = regexp.MustCompile(`^([A-Za-z0-9_-]+):(?:[ \t]+(.*))?$`)
)

// SkillName reports whether name may name a skill, as the Agent Skills format has it.
func SkillName(name string) bool { return len(name) <= 64 && skillNameRe.MatchString(name) }

// Skill checks the files of the folder skills/<name> and returns the skill they make.
// It is all or nothing: one bad file and there is no skill.
func Skill(name string, files []entity.SkillFile) (entity.Skill, error) {
	s := entity.Skill{Name: name, Files: slices.Clone(files)}
	if !SkillName(name) {
		return s, errors.New("bad folder name")
	}
	slices.SortFunc(s.Files, func(a, b entity.SkillFile) int { return strings.Compare(a.Path, b.Path) })
	hash := sha256.New()
	main := -1
	for i, f := range s.Files {
		if strings.ContainsFunc(f.Path, unicode.IsControl) || !utf8.ValidString(f.Path) {
			return s, errors.New("bad file name")
		}
		if !utf8.ValidString(f.Text) || strings.ContainsRune(f.Text, 0) {
			return s, fmt.Errorf("%s is not text", f.Path)
		}
		if f.Path == skillFile {
			main = i
		}
		// The lengths keep one file's end from reading as the next one's start.
		fmt.Fprintf(hash, "%d:%s%d:%s", len(f.Path), f.Path, len(f.Text), f.Text)
	}
	if main < 0 {
		return s, errors.New("no " + skillFile)
	}
	s.Version = hex.EncodeToString(hash.Sum(nil))
	said, description, sensitive, err := skillFrontMatter(s.Files[main].Text)
	switch {
	case err != nil:
		return s, err
	case said != name:
		return s, errors.New("name is not the folder's name")
	case description == "" || utf8.RuneCountInString(description) > 1024:
		return s, errors.New("description must be 1 to 1024 characters")
	}
	s.Description, s.Sensitive = description, sensitive
	first := s.Files[main]
	s.Files = slices.Insert(slices.Delete(s.Files, main, main+1), 0, first)
	return s, nil
}

// yamlBlock is a top-level key of the front matter with the lines indented under it.
type yamlBlock struct {
	value string
	under []string
}

// skillFrontMatter reads the name, the description and the sensitivity of a SKILL.md. It
// takes the part of YAML skills use and refuses what it cannot follow. A skill is sensitive
// unless metadata.sensitivity plainly says normal.
func skillFrontMatter(text string) (name, description string, sensitive bool, err error) {
	sensitive = true
	rest, ok := strings.CutPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "---\n")
	head, _, closed := strings.Cut(rest+"\n", "\n---\n")
	if !ok || !closed {
		return "", "", true, errors.New("no front matter")
	}
	blocks := map[string]*yamlBlock{}
	var last *yamlBlock
	for _, line := range strings.Split(head, "\n") {
		switch {
		case line == "" || line[0] == ' ':
			if last != nil {
				last.under = append(last.under, line)
			} else if strings.TrimSpace(line) != "" {
				return "", "", true, errors.New("front matter starts indented")
			}
		case line[0] == '#':
		case strings.HasPrefix(line, "- ") && last != nil && last.value == "":
			last.under = append(last.under, line)
		default:
			m := yamlPairRe.FindStringSubmatch(line)
			if m == nil || blocks[m[1]] != nil {
				return "", "", true, errors.New("front matter has a line that is not a new key: value")
			}
			last = &yamlBlock{value: strings.TrimSpace(m[2])}
			// A quote or bracket left open would make later lines part of this value.
			if !closedOnItsLine(last.value) {
				return "", "", true, fmt.Errorf("%s does not end on its line", m[1])
			}
			blocks[m[1]] = last
		}
	}
	for key, into := range map[string]*string{"name": &name, "description": &description} {
		if b := blocks[key]; b != nil {
			if *into, err = b.text(); err != nil {
				return "", "", true, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	if m := blocks["metadata"]; m != nil && m.value == "" {
		sensitive = !saysNormal(m.under)
	}
	return name, description, sensitive, nil
}

// closedOnItsLine reports whether a value that opens a quote or bracket also closes it.
func closedOnItsLine(v string) bool {
	switch {
	case v == "":
		return true
	case v[0] == '"' || v[0] == '\'':
		_, ok := unquoteYAML(v)
		return ok
	case v[0] == '[':
		return strings.HasSuffix(v, "]")
	case v[0] == '{':
		return strings.HasSuffix(v, "}")
	}
	return true
}

func unquoteYAML(v string) (string, bool) {
	if len(v) < 2 || v[len(v)-1] != v[0] {
		return "", false
	}
	if v[0] == '"' {
		out, err := strconv.Unquote(v)
		return out, err == nil
	}
	inner := v[1 : len(v)-1]
	if strings.Contains(strings.ReplaceAll(inner, "''", ""), "'") {
		return "", false
	}
	return strings.ReplaceAll(inner, "''", "'"), true
}

// text is the block's value as a string: plain, quoted or a | or > block.
func (b *yamlBlock) text() (string, error) {
	var under []string
	for _, l := range b.under {
		if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
			under = append(under, l)
		}
	}
	v := b.value
	switch {
	case v != "" && strings.ContainsRune("|>", rune(v[0])):
		return strings.Join(under, map[byte]string{'|': "\n", '>': " "}[v[0]]), nil
	case v != "" && (v[0] == '"' || v[0] == '\''):
		out, _ := unquoteYAML(v) // checked when read
		if len(under) > 0 {
			return "", errors.New("text after the closing quote")
		}
		return out, nil
	case v != "" && strings.ContainsRune("[{&*!%@`", rune(v[0])):
		return "", errors.New("not a string")
	}
	v, _, _ = strings.Cut(v, " #")
	return strings.TrimSpace(strings.Join(append([]string{v}, under...), " ")), nil
}

// saysNormal reports whether the lines under metadata are a flat map of one-line values, one
// of which is sensitivity: normal.
func saysNormal(lines []string) bool {
	indent, normal, seen := 0, false, map[string]bool{}
	for _, line := range lines {
		t := strings.TrimLeft(line, " ")
		if strings.TrimSpace(t) == "" || t[0] == '#' {
			continue
		}
		if indent == 0 {
			indent = len(line) - len(t)
		}
		m := yamlPairRe.FindStringSubmatch(strings.TrimRight(t, " \t"))
		if indent == 0 || len(line)-len(t) != indent || m == nil || seen[m[1]] {
			return false
		}
		seen[m[1]] = true
		v := strings.TrimSpace(m[2])
		if v == "" || strings.ContainsRune("|>[{&*!", rune(v[0])) || !closedOnItsLine(v) {
			return false
		}
		if m[1] == "sensitivity" {
			normal = v == "normal" || v == `"normal"` || v == "'normal'"
		}
	}
	return normal
}
