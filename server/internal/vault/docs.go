package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

const metaSuffix = ".meta.json"

var (
	idLineRe    = regexp.MustCompile(`(?m)^id:[ \t]*["']?([0-9A-Za-z]+)`)
	titleLineRe = regexp.MustCompile(`(?m)^title:[ \t]*(\S.*)$`)
)

// unreadable describes a page that cannot be parsed. It is sensitive whatever it says. Its id
// and title are a best guess for those who may see it; without one, the path and file name serve.
func unreadable(rel, text string) entity.Document {
	d := entity.Document{Path: rel, ID: rel, Title: strings.TrimSuffix(filepath.Base(rel), ".md"),
		Sensitive: true, Unreadable: true, Text: text}
	if m := idLineRe.FindStringSubmatch(text); m != nil {
		d.ID = m[1]
	}
	if m := titleLineRe.FindStringSubmatch(text); m != nil {
		d.Title = unquote(m[1])
	}
	return d
}

// Docs reads every page and inbox item. Anything unsure counts as sensitive, a page that
// cannot be parsed included. Symlinks are never followed.
func Docs(dir string) ([]entity.Document, error) {
	var docs, broken []entity.Document
	var r Report
	err := walk(&r, dir, "wiki", func(rel, p string) {
		if !strings.HasSuffix(rel, ".md") {
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			broken = append(broken, unreadable(rel, ""))
			return
		}
		f, _, err := parsePage(string(b))
		if err != nil {
			broken = append(broken, unreadable(rel, string(b)))
			return
		}
		sensitive := f["sensitivity"].scalar != "normal"
		// A hidden page that parses but does not say its names properly is no safer.
		if aliases := f["aliases"]; sensitive && (f["title"].scalar == "" || f["id"].scalar == "" ||
			aliases.kind == 'm' || aliases.scalar != "") {
			broken = append(broken, unreadable(rel, string(b)))
			return
		}
		relations := append([]string{f["relations"].scalar}, f["relations"].list...) // not valid, but may hold names
		for _, targets := range f["relations"].m {
			relations = append(relations, targets...)
		}
		docs = append(docs, entity.Document{Path: rel, ID: f["id"].scalar, Title: f["title"].scalar, Type: f["type"].scalar,
			Domain: f["domain"].scalar, Status: f["status"].scalar, Verification: f["verification_status"].scalar,
			Labels: f["labels"].list, Aliases: f["aliases"].list, Sensitive: sensitive, Relations: relations, Text: string(b)})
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
		if m, err := os.ReadFile(p + metaSuffix); err == nil {
			_ = json.Unmarshal(m, &c) // unreadable leaves it sensitive
		}
		name := filepath.Base(rel)
		docs = append(docs, entity.Document{Path: rel, ID: strings.TrimSuffix(name, filepath.Ext(name)), Title: name,
			Inbox: true, Sensitive: c.Sensitivity != "normal", Text: string(b),
			Source: c.Source, Author: c.Author, Date: c.Date})
	})
	return docs, err
}
