package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	types     = []string{"source", "concept", "entity", "project", "decision", "preference", "synthesis", "log"}
	subtypes  = []string{"person", "organization", "tool", "product"}
	statuses  = []string{"draft", "active", "paused", "done", "superseded", "archived"}
	relations = []string{"uses", "part_of", "depends_on", "implements", "supersedes", "contradicts"}
	known     = []string{"id", "title", "type", "subtype", "status", "domain", "labels", "verification_status",
		"visibility", "sensitivity", "updated", "verified_at", "verified_by", "sources", "aliases", "relations"}
	listFields = []string{"labels", "sources", "aliases"}

	ulidRe       = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)
	rawNameRe    = regexp.MustCompile(`^([0-9a-f]{64})(\.[A-Za-z0-9]+)?$`)
	citeRe       = regexp.MustCompile(`\[src:([^\]]*)\]`)
	linkRe       = regexp.MustCompile(`\[\[([^\]|#]+)(?:#[^\]|]*)?(?:\|[^\]]*)?\]\]`)
	strikeRe     = regexp.MustCompile(`~~[^~]+~~`)
	supersededRe = regexp.MustCompile(`^ \(superseded (\d{4}-\d{2}-\d{2}), \[src:[0-9a-f]{16}\]\)`)
	codeRe       = regexp.MustCompile("(?s)```.*?```|`[^`\n]*`")
)

// Capture records one time a raw item was taken in.
type Capture struct {
	Source      string `json:"source"`
	Author      string `json:"author"`
	Date        string `json:"date"`
	Sensitivity string `json:"sensitivity"`
	RequestKey  string `json:"request_key,omitempty"`
}

// Meta is the file kept beside a raw item. It is not part of the item's hash.
type Meta struct {
	Captures []Capture `json:"captures"`
}

// Sensitive reports the strictest level across captures.
func (m Meta) Sensitive() bool {
	return slices.ContainsFunc(m.Captures, func(c Capture) bool { return c.Sensitivity != "normal" })
}

// Page is a wiki page that could be parsed.
type Page struct {
	Path, ID, Title, Type, Domain, Sensitivity string
	aliases, links                             []string
}

// hidesLinks is what Docs leads to when the names of a hidden file may be unknown.
const hidesLinks = "until this is fixed, agents that may not see sensitive pages see links to unknown pages as hidden"

// Report is the result of checking a vault. Errors fail it; warnings do not.
type Report struct {
	Errors, Warnings []string
	Pages            []Page
	RawItems         int
	irregular        []string // paths that are not regular files
}

func (r *Report) errf(path, format string, a ...any) {
	r.Errors = append(r.Errors, path+": "+fmt.Sprintf(format, a...))
}

func isDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// WaitingPrefix starts the name of a file the committer has not put in place yet.
const WaitingPrefix = ".hivestash-new-"

// walk visits regular files under dir/sub and reports anything else, such as symlinks.
func walk(r *Report, dir, sub string, visit func(rel, path string)) error {
	root := filepath.Join(dir, sub)
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".gitkeep" || strings.HasPrefix(d.Name(), WaitingPrefix) {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if !d.Type().IsRegular() {
			r.errf(rel, "not a regular file")
			r.irregular = append(r.irregular, filepath.ToSlash(rel))
			return nil
		}
		visit(filepath.ToSlash(rel), p)
		return nil
	})
}

func loadRaw(r *Report, dir string, cfg Config) (map[string]Meta, error) {
	items, metas := map[string]string{}, map[string]Meta{}
	err := walk(r, dir, "raw", func(rel, p string) {
		name := filepath.Base(p)
		if id, ok := strings.CutSuffix(name, ".meta.json"); ok {
			var m Meta
			b, err := os.ReadFile(p)
			if err == nil {
				err = json.Unmarshal(b, &m)
			}
			if err != nil || len(m.Captures) == 0 {
				r.errf(rel, "unreadable metadata or no captures")
				return
			}
			for _, c := range m.Captures {
				if c.Source == "" || c.Author == "" || !isDate(c.Date) || c.Sensitivity != "normal" && c.Sensitivity != "sensitive" {
					r.errf(rel, "each capture needs source, author, date (YYYY-MM-DD) and sensitivity")
				}
			}
			metas[id] = m
			return
		}
		match := rawNameRe.FindStringSubmatch(name)
		if match == nil {
			r.errf(rel, "raw files are named by their SHA-256")
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			r.errf(rel, "%v", err)
			return
		}
		if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != match[1] {
			r.errf(rel, "content no longer matches its id; raw items are never edited")
		}
		if int64(len(b)) > cfg.MaxAttachmentBytes {
			r.errf(rel, "larger than max_attachment_bytes")
		}
		if _, dup := items[match[1]]; dup {
			r.errf(rel, "duplicate raw id")
		}
		items[match[1]] = rel
	})
	out := map[string]Meta{}
	for id, rel := range items {
		m, ok := metas[id]
		if !ok {
			r.errf(rel, "missing metadata file")
		}
		out[id] = m
	}
	for id := range metas {
		if _, ok := items[id]; !ok {
			r.errf("raw/"+id+".meta.json", "metadata without a raw item")
		}
	}
	r.RawItems = len(out)
	return out, err
}

// matches returns the raw ids that a full id or 16-character prefix names.
func matches(raw map[string]Meta, ref string) []string {
	var out []string
	if len(ref) == 16 || len(ref) == 64 {
		for id := range raw {
			if strings.HasPrefix(id, ref) {
				out = append(out, id)
			}
		}
	}
	return out
}

// Validate checks every page and raw item in the vault.
func Validate(dir string) (Report, error) {
	var r Report
	cfg, err := LoadConfig(dir)
	if err != nil {
		return r, err
	}
	raw, err := loadRaw(&r, dir, cfg)
	if err != nil {
		return r, err
	}
	seen := map[string]string{}
	err = walk(&r, dir, "wiki", func(rel, p string) {
		if !strings.HasSuffix(rel, ".md") {
			r.Warnings = append(r.Warnings, rel+": not a .md page; "+hidesLinks)
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			r.errf(rel, "%v", err)
			return
		}
		page, ok := checkPage(&r, rel, string(b), cfg, raw)
		if !ok {
			return
		}
		if other, dup := seen[page.ID]; dup && page.ID != "" {
			r.errf(rel, "duplicate id, also in %s", other)
		}
		seen[page.ID] = rel
		r.Pages = append(r.Pages, page)
	})
	if err != nil {
		return r, err
	}
	names := map[string]bool{}
	for _, p := range r.Pages {
		stem := strings.TrimSuffix(filepath.Base(p.Path), ".md")
		for _, n := range append([]string{p.ID, p.Title, stem}, p.aliases...) {
			names[strings.ToLower(n)] = true
		}
	}
	for _, p := range r.Pages {
		for _, l := range p.links {
			if !names[strings.ToLower(strings.TrimSpace(l))] {
				r.Warnings = append(r.Warnings, p.Path+": broken link to "+l)
			}
		}
	}
	slices.Sort(r.Errors)
	return r, nil
}

func checkPage(r *Report, rel, text string, cfg Config, raw map[string]Meta) (Page, bool) {
	f, body, err := parsePage(text)
	if err != nil {
		r.errf(rel, "%v", err)
		return Page{}, false
	}
	for k, v := range f {
		switch {
		case !slices.Contains(known, k):
			r.errf(rel, "unknown field %q", k)
		case k == "relations":
			if v.kind != 'm' {
				r.errf(rel, "relations must be a map, or {}")
			}
		case slices.Contains(listFields, k):
			if v.kind != 'l' {
				r.errf(rel, "%s must be a list", k)
			}
		case v.kind != 's':
			r.errf(rel, "%s must be a single value", k)
		}
	}
	get := func(k string) string { return f[k].scalar }
	if get("sensitivity") != "normal" && !namesKnown(f) {
		r.Warnings = append(r.Warnings, rel+": its id, title or aliases are not clear; "+hidesLinks)
	}
	oneOf := func(k string, allowed []string, required bool) {
		if v := get(k); v == "" && required {
			r.errf(rel, "%s is required", k)
		} else if v != "" && !slices.Contains(allowed, v) {
			r.errf(rel, "%s %q is not one of %s", k, v, strings.Join(allowed, ", "))
		}
	}
	if !ulidRe.MatchString(get("id")) {
		r.errf(rel, "id must be a ULID (run: hivestash id)")
	}
	if get("title") == "" {
		r.errf(rel, "title is required")
	}
	oneOf("type", types, true)
	oneOf("subtype", subtypes, false)
	if get("subtype") != "" && get("type") != "entity" {
		r.errf(rel, "only entity pages use subtype")
	}
	oneOf("status", statuses, false)
	oneOf("domain", cfg.Domains, true)
	if want := "wiki/" + get("domain") + "/"; get("domain") != "" && !strings.HasPrefix(rel, want) {
		r.errf(rel, "page belongs under %s", want)
	}
	oneOf("verification_status", []string{"unverified", "verified"}, true)
	oneOf("visibility", []string{"private", "public"}, true)
	oneOf("sensitivity", []string{"normal", "sensitive"}, true)
	if !isDate(get("updated")) {
		r.errf(rel, "updated must be a date (YYYY-MM-DD)")
	}
	if get("verification_status") == "verified" {
		if !isDate(get("verified_at")) || get("verified_by") != "me" {
			r.errf(rel, "a verified page needs verified_at and verified_by: me")
		}
	} else if get("verified_at") != "" || get("verified_by") != "" {
		r.errf(rel, "only a verified page has verified_at or verified_by")
	}
	if get("visibility") == "public" && get("sensitivity") == "sensitive" {
		r.errf(rel, "a sensitive page cannot be public")
	}
	for _, l := range f["labels"].list {
		if l != strings.ToLower(l) {
			r.errf(rel, "label %q is not lowercase", l)
		}
	}

	sources := map[string]bool{}
	source := func(ref, where string) {
		ids := matches(raw, ref)
		if len(ids) != 1 {
			r.errf(rel, "%s %q matches %d raw items, want exactly 1", where, ref, len(ids))
			return
		}
		if raw[ids[0]].Sensitive() && get("sensitivity") != "sensitive" {
			r.errf(rel, "cites sensitive source %s, so the page must be sensitive", ref)
		}
		if where == "source" {
			sources[ids[0]] = true
		} else if !sources[ids[0]] {
			r.errf(rel, "citation %s is not listed in sources", ref)
		}
	}
	if len(f["sources"].list) == 0 {
		r.errf(rel, "sources must list at least one raw item")
	}
	for _, s := range f["sources"].list {
		source(s, "source")
	}

	prose := codeRe.ReplaceAllString(body, "")
	cites := citeRe.FindAllStringSubmatch(prose, -1)
	if len(cites) == 0 {
		r.errf(rel, "no [src:...] citation in the body")
	}
	for _, c := range cites {
		if len(c[1]) != 16 {
			r.errf(rel, "citation %q must be the first 16 characters of a raw id", c[1])
			continue
		}
		source(c[1], "citation")
	}
	for _, loc := range strikeRe.FindAllStringIndex(prose, -1) {
		m := supersededRe.FindStringSubmatch(prose[loc[1]:])
		if m == nil || !isDate(m[1]) {
			r.errf(rel, "struck-out claim needs ' (superseded YYYY-MM-DD, [src:<id>])'")
		}
	}

	p := Page{Path: rel, ID: get("id"), Title: get("title"), Type: get("type"), Domain: get("domain"),
		Sensitivity: get("sensitivity"), aliases: f["aliases"].list}
	for _, m := range linkRe.FindAllStringSubmatch(prose, -1) {
		p.links = append(p.links, m[1])
	}
	for name, targets := range f["relations"].m {
		if !slices.Contains(relations, name) {
			r.errf(rel, "unknown relation %q", name)
		}
		p.links = append(p.links, targets...)
	}
	return p, true
}
