package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const metaSuffix = ".meta.json"

// Doc is a wiki page or an unprocessed inbox item, as search and read see it.
type Doc struct {
	Path, ID, Title, Type, Domain, Status, Verification string
	Labels, Aliases                                     []string
	Inbox, Sensitive                                    bool
	Text                                                string // the whole file
}

// Docs reads every page and inbox item. Anything unsure counts as sensitive, and a
// page that cannot be parsed is left out. Symlinks are never followed.
func Docs(dir string) ([]Doc, error) {
	var docs []Doc
	var r Report
	err := walk(&r, dir, "wiki", func(rel, p string) {
		if !strings.HasSuffix(rel, ".md") {
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return
		}
		f, _, err := parsePage(string(b))
		if err != nil {
			return
		}
		docs = append(docs, Doc{Path: rel, ID: f["id"].scalar, Title: f["title"].scalar, Type: f["type"].scalar,
			Domain: f["domain"].scalar, Status: f["status"].scalar, Verification: f["verification_status"].scalar,
			Labels: f["labels"].list, Aliases: f["aliases"].list, Sensitive: f["sensitivity"].scalar != "normal", Text: string(b)})
	})
	if err != nil {
		return nil, err
	}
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
		docs = append(docs, Doc{Path: rel, ID: strings.TrimSuffix(name, filepath.Ext(name)), Title: name,
			Inbox: true, Sensitive: c.Sensitivity != "normal", Text: string(b)})
	})
	return docs, err
}
