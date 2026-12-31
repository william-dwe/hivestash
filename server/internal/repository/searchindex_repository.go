package repository

import (
	"context"
	"database/sql"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// SearchIndexRepository finds the best matches for some words among the docs given. The
// usecase has already removed what may not be seen.
type SearchIndexRepository interface {
	Search(ctx context.Context, docs []entity.Document, query string) ([]entity.Hit, error)
}

type searchIndexRepositoryImpl struct{}

// NewSearchIndexRepository searches with SQLite FTS5.
func NewSearchIndexRepository() SearchIndexRepository { return searchIndexRepositoryImpl{} }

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
	if _, err := db.ExecContext(ctx, "CREATE VIRTUAL TABLE d USING fts5(n UNINDEXED, title, body)"); err != nil {
		return nil, err
	}
	for i, d := range docs {
		if _, err := db.ExecContext(ctx, "INSERT INTO d VALUES(?, ?, ?)", i, d.Title, d.Text); err != nil {
			return nil, err
		}
	}
	// Every word is quoted, so input is never read as query syntax.
	for i, w := range words {
		words[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
	}
	rows, err := db.QueryContext(ctx, "SELECT n, snippet(d, 2, '', '', ' ... ', 24) FROM d WHERE d MATCH ? ORDER BY rank LIMIT 20", strings.Join(words, " "))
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
	return hits, rows.Err()
}
