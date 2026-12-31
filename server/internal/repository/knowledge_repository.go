// Package repository is where data is kept: the files and Git repository of a
// hivestash-db, the search index, the sign-in records and the committer's socket.
package repository

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// KnowledgeRepository reads a hivestash-db.
type KnowledgeRepository interface {
	Docs() ([]entity.Document, error)
	OwnRules() (string, error) // the owner's AGENTS.md, or ""
}

type knowledgeRepositoryImpl struct{ dir string }

// NewKnowledgeRepository reads the clone in dir.
func NewKnowledgeRepository(dir string) KnowledgeRepository { return knowledgeRepositoryImpl{dir} }

func (r knowledgeRepositoryImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r knowledgeRepositoryImpl) OwnRules() (string, error) {
	b, err := os.ReadFile(filepath.Join(r.dir, "AGENTS.md"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}
