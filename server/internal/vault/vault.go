// Package vault reads, checks and adds to a hivestash-db directory.
package vault

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Config is the JSON held in the "config" file of a hivestash-db.
type Config struct {
	Domains            []string `json:"domains"`
	AccessMode         string   `json:"access_mode"`
	Blocklist          []string `json:"blocklist"`
	Hosts              []string `json:"hosts"`
	MaxAttachmentBytes int64    `json:"max_attachment_bytes"`
	// Assets are what notes may belong to: "general", and one name per client.
	Assets []string `json:"assets"`
}

var assetRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Assets returns the assets dir/config lists. If that cannot be read none is known, and
// a name that is not valid is not one.
func Assets(dir string) []string {
	c, err := LoadConfig(dir)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(c.Assets, func(a string) bool { return !assetRe.MatchString(a) })
}

// LoadConfig reads dir/config.
func LoadConfig(dir string) (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(dir, "config"))
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	if len(c.Domains) == 0 || c.MaxAttachmentBytes <= 0 {
		return c, errors.New("config: domains and max_attachment_bytes are required")
	}
	return c, nil
}

// NewID returns a ULID: 48 bits of time and 80 random bits.
func NewID(now time.Time) string {
	var b [16]byte
	ms := uint64(now.UnixMilli())
	for i := 0; i < 6; i++ {
		b[i] = byte(ms >> (40 - 8*i))
	}
	rand.Read(b[6:]) // never fails since Go 1.24
	const enc = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	var out [26]byte
	// 128 bits as 26 base32 digits; the first digit carries the top 3 bits.
	for i := range out {
		var v byte
		for j := 0; j < 5; j++ {
			bit := i*5 + j - 2
			v <<= 1
			if bit >= 0 {
				v |= b[bit/8] >> (7 - bit%8) & 1
			}
		}
		out[i] = enc[v]
	}
	return string(out[:])
}

// field is one frontmatter value: a scalar, a list, or (relations only) a map of lists.
type field struct {
	scalar string
	list   []string
	m      map[string][]string
	kind   byte // 's', 'l' or 'm'
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

func inlineList(s string) ([]string, bool) {
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		return nil, false
	}
	out := []string{}
	for _, p := range strings.Split(s[1:len(s)-1], ",") {
		if v := unquote(p); v != "" {
			out = append(out, v)
		}
	}
	return out, true
}

// parsePage splits a page into frontmatter and body. It accepts a small, strict
// subset of YAML and rejects everything else, so nothing is read two ways.
func parsePage(text string) (map[string]field, string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return nil, "", errors.New("missing frontmatter")
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return nil, "", errors.New("unclosed frontmatter")
	}
	fields := map[string]field{}
	var key, rel string
	for n, line := range strings.Split(head, "\n") {
		bad := func(why string) error { return fmt.Errorf("frontmatter line %d: %s", n+2, why) }
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		indented := line[0] == ' '
		if item, isItem := strings.CutPrefix(t, "- "); isItem && indented {
			f := fields[key]
			switch {
			case f.kind == 'l':
				f.list = append(f.list, unquote(item))
			case f.kind == 's' && f.scalar == "" && key != "":
				f = field{kind: 'l', list: []string{unquote(item)}}
			case f.kind == 'm' && rel != "":
				f.m[rel] = append(f.m[rel], unquote(item))
			default:
				return nil, "", bad("unexpected list item")
			}
			fields[key] = f
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			return nil, "", bad("expected key: value")
		}
		v = strings.TrimSpace(v)
		if indented {
			f := fields[key]
			if key != "relations" || !(f.kind == 'm' || f.kind == 's' && f.scalar == "") {
				return nil, "", bad("only relations may nest")
			}
			if f.kind != 'm' {
				f = field{kind: 'm', m: map[string][]string{}}
			}
			if _, dup := f.m[k]; dup {
				return nil, "", bad("repeated relation " + k)
			}
			l, isList := inlineList(v)
			if !isList && v != "" {
				return nil, "", bad("a relation takes a list")
			}
			rel, f.m[k], fields[key] = k, l, f
			continue
		}
		if _, dup := fields[k]; dup {
			return nil, "", bad("repeated field " + k)
		}
		key, rel = k, ""
		if l, isList := inlineList(v); isList {
			fields[k] = field{kind: 'l', list: l}
		} else if v == "{}" {
			fields[k] = field{kind: 'm', m: map[string][]string{}}
		} else {
			fields[k] = field{kind: 's', scalar: unquote(v)}
		}
	}
	return fields, body, nil
}
