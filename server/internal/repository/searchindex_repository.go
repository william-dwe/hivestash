package repository

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// SearchIndexRepository finds the best matches for some words among the docs given. The
// usecase has already removed what may not be seen. A document whose full id is the query
// comes first; most kinds of document do not say their id in their text.
type SearchIndexRepository interface {
	Search(ctx context.Context, docs []entity.Document, query string) ([]entity.Hit, error)
}

type searchIndexRepositoryImpl struct{}

// NewSearchIndexRepository searches with SQLite FTS5.
func NewSearchIndexRepository() SearchIndexRepository { return searchIndexRepositoryImpl{} }

// split parts a document into the settings at its top and its text.
func split(doc string) (settings, text string) {
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	if rest, ok := strings.CutPrefix(doc, "---\n"); ok {
		if settings, text, ok = strings.Cut(rest, "\n---\n"); ok {
			return settings, text
		}
	}
	return "", doc
}

func (searchIndexRepositoryImpl) Search(ctx context.Context, docs []entity.Document, query string) ([]entity.Hit, error) {
	words := strings.Fields(query)
	if len(words) == 0 {
		return nil, nil
	}
	// ponytail: the index is rebuilt for each search, after hiding; cache it when this is slow.
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "CREATE VIRTUAL TABLE d USING fts5(n UNINDEXED, title, settings, body)"); err != nil {
		return nil, err
	}
	for i, d := range docs {
		settings, text := split(d.Text)
		if _, err := db.ExecContext(ctx, "INSERT INTO d VALUES(?, ?, ?, ?)", i, d.Title, settings, text); err != nil {
			return nil, err
		}
	}
	// Every word is quoted, so input is never read as query syntax.
	for i, w := range words {
		words[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
	}
	// The preview comes from the text, also when only the title or the settings match.
	rows, err := db.QueryContext(ctx, "SELECT n, snippet(d, 3, '', '', ' ... ', 24) FROM d WHERE d MATCH ? ORDER BY rank LIMIT 20", strings.Join(words, " "))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []entity.Hit
	for rows.Next() {
		var i int
		var snippet string
		if err := rows.Scan(&i, &snippet); err != nil {
			return nil, err
		}
		hits = append(hits, entity.Hit{Document: docs[i], Snippet: snippet})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return byID(docs, strings.TrimSpace(query), hits), nil
}

// byID puts the document with this id ahead of those that only mention it.
func byID(docs []entity.Document, id string, hits []entity.Hit) []entity.Hit {
	d := slices.IndexFunc(docs, func(d entity.Document) bool { return strings.EqualFold(d.ID, id) })
	if d < 0 {
		return hits
	}
	found := entity.Hit{Document: docs[d]}
	if h := slices.IndexFunc(hits, func(h entity.Hit) bool { return h.Document.Path == found.Document.Path }); h >= 0 {
		found = hits[h]
		hits = slices.Delete(hits, h, h+1)
	} else {
		_, text := split(found.Document.Text)
		words := strings.Fields(text)
		found.Snippet = strings.Join(words[:min(len(words), 24)], " ")
	}
	hits = slices.Insert(hits, 0, found)
	return hits[:min(len(hits), 20)]
}
