package vault

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

const metaSuffix = ".meta.json"

var (
	idLineRe    = regexp.MustCompile(`(?m)^id:[ \t]*["']?([0-9A-Za-z]+)`)
	titleLineRe = regexp.MustCompile(`(?m)^title:[ \t]*(\S.*)$`)
)

// namesKnown reports whether the page says its id, title and aliases in a way that leaves no
// doubt. What this parser takes for part of a name can be a comment or a quote, and a field it
// does not know can be a misspelled one.
func namesKnown(f map[string]field) bool {
	for k := range f {
		if !slices.Contains(known, k) {
			return false
		}
	}
	id, title, aliases := f["id"].scalar, f["title"].scalar, f["aliases"]
	if id == "" || title == "" || aliases.kind == 'm' || aliases.scalar != "" {
		return false
	}
	return !slices.ContainsFunc(append([]string{id, title}, aliases.list...), func(n string) bool {
		return n == "" || strings.ContainsAny(n[:1], "\"'&*!|>%@`[{#") || strings.ContainsAny(n[len(n)-1:], "\"']}") ||
			strings.Contains(n, " #") || strings.Contains(n, "\t#") || strings.Contains(n, "\\") || strings.Contains(n, "''")
	})
}

// unreadable describes a page that cannot be parsed. It is sensitive and has no asset, whatever it says. Its id
// and title are a best guess for those who may see it; without one, the path and file name serve.
func unreadable(rel, text string) entity.Document {
	d := entity.Document{Path: rel, ID: rel, Title: strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)),
		Sensitive: true, Unreadable: true, NamesUnclear: true}
	if !utf8.ValidString(text) {
		return d // not text, so nothing to show
	}
	d.Text = text
	if m := idLineRe.FindStringSubmatch(text); m != nil {
		d.ID = m[1]
	}
	if m := titleLineRe.FindStringSubmatch(text); m != nil {
		d.Title = unquote(m[1])
	}
	return d
}

// rawMetas reads the metadata of every raw item and nothing else. What cannot be read has no
// captures, and so no asset.
func rawMetas(dir string) (map[string]Meta, error) {
	metas := map[string]Meta{}
	err := walk(&Report{}, dir, "raw", func(_, p string) {
		id, ok := strings.CutSuffix(filepath.Base(p), metaSuffix)
		if !ok {
			return
		}
		var m Meta
		if b, err := os.ReadFile(p); err != nil || json.Unmarshal(b, &m) != nil {
			m = Meta{}
		}
		metas[id] = m
	})
	return metas, err
}

// Docs reads every page and inbox item. Anything unsure counts as sensitive, a page that
// cannot be parsed or another file in wiki/ included. Symlinks are never followed.
func Docs(dir string) ([]entity.Document, error) {
	var docs, broken []entity.Document
	var r Report
	raw, err := rawMetas(dir)
	if err != nil {
		return nil, err
	}
	err = walk(&r, dir, "wiki", func(rel, p string) {
		b, err := os.ReadFile(p)
		if err != nil {
			broken = append(broken, unreadable(rel, ""))
			return
		}
		f, body, err := parsePage(string(b))
		if err != nil || !strings.HasSuffix(rel, ".md") {
			broken = append(broken, unreadable(rel, string(b)))
			return
		}
		sensitive := f["sensitivity"].scalar != "normal"
		relations := append([]string{f["relations"].scalar}, f["relations"].list...) // not valid, but may hold names
		for _, targets := range f["relations"].m {
			relations = append(relations, targets...)
		}
		guess := unreadable(rel, string(b)) // for a page that leaves them out
		docs = append(docs, entity.Document{Path: rel, ID: cmp.Or(f["id"].scalar, guess.ID), Title: cmp.Or(f["title"].scalar, guess.Title), Type: f["type"].scalar,
			Domain: f["domain"].scalar, Status: f["status"].scalar, Verification: f["verification_status"].scalar,
			Labels: f["labels"].list, Aliases: f["aliases"].list, Sensitive: sensitive,
			Unreadable: sensitive && !namesKnown(f), NamesUnclear: !namesKnown(f), Asset: pageAsset(f, body, raw), Relations: relations, Text: string(b)})
	})
	if err != nil {
		return nil, err
	}
	for _, rel := range r.irregular {
		broken = append(broken, unreadable(rel, ""))
	}
	docs = append(docs, broken...) // last, so that a broken copy never stands in for a good page
	err = walk(&r, dir, "inbox", func(rel, p string) {
		if strings.HasSuffix(rel, metaSuffix) {
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return
		}
		var c Capture
		if m, err := os.ReadFile(p + metaSuffix); err == nil && json.Unmarshal(m, &c) != nil {
			c = Capture{} // unreadable leaves it sensitive and without an asset
		}
		name := filepath.Base(rel)
		docs = append(docs, entity.Document{Path: rel, ID: strings.TrimSuffix(name, filepath.Ext(name)), Title: name,
			Inbox: true, Asset: c.Asset, Sensitive: c.Sensitivity != "normal", Text: string(b),
			Source: c.Source, Author: c.Author, Date: c.Date})
	})
	return docs, err
}
