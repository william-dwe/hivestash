package repository_test

import (
	"context"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/repository"
)

func TestSearchPreviewIsText(t *testing.T) {
	const page = "---\nid: 01A\ntitle: Harbour\nlabels: [boats]\n---\nThe ferry leaves at noon.\n"
	docs := []entity.Document{{Title: "Harbour", Text: page}}
	crlf := []entity.Document{{Title: "Harbour", Text: strings.ReplaceAll(page, "\n", "\r\n")}}
	plain := []entity.Document{{Title: "note.md", Text: "A note about the ferry.\n---\nIt has a line."}}
	for name, tc := range map[string]struct {
		docs        []entity.Document
		query, want string
	}{
		"title":             {docs, "Harbour", "The ferry leaves"},
		"label":             {docs, "boats", "The ferry leaves"},
		"text":              {docs, "noon", "leaves at noon"},
		"settings and text": {docs, "boats ferry", "The ferry leaves"},
		"Windows lines":     {crlf, "Harbour", "The ferry leaves"},
		"no settings":       {plain, "note", "A note about the ferry"},
	} {
		t.Run(name, func(t *testing.T) {
			hits, err := repository.NewSearchIndexRepository().Search(context.Background(), tc.docs, tc.query)
			if err != nil || len(hits) != 1 {
				t.Fatal(hits, err)
			}
			if s := hits[0].Snippet; !strings.Contains(s, tc.want) || strings.Contains(s, "title:") || strings.Contains(s, "labels:") {
				t.Errorf("preview: %q", s)
			}
		})
	}
}
