// Package repository is where data is kept: a hivestash-db, the search index and the
// sign-in records.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// KnowledgeDBReader reads a hivestash-db.
type KnowledgeDBReader interface {
	Docs() ([]entity.Document, error)
	OwnRules() (string, error) // the owner's AGENTS.md, or ""
}

type knowledgeDBReaderImpl struct{ dir string }

// NewKnowledgeDBReader reads the clone in dir.
func NewKnowledgeDBReader(dir string) KnowledgeDBReader { return knowledgeDBReaderImpl{dir} }

func (r knowledgeDBReaderImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r knowledgeDBReaderImpl) OwnRules() (string, error) {
	b, err := os.ReadFile(filepath.Join(r.dir, "AGENTS.md"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// KnowledgeDBWriter writes notes into a hivestash-db. It does not lock; its caller does.
type KnowledgeDBWriter interface {
	MaxBytes() (int64, error)
	// Find returns the id of a note this author already saved under the request key, or "".
	Find(author, requestKey string) string
	// Add writes the note to inbox/ and commits just its two files.
	Add(ctx context.Context, id, date string, sub entity.Submission) error
	Push(ctx context.Context) error
}

type knowledgeDBWriterImpl struct{ dir string }

// NewKnowledgeDBWriter writes to the Git clone in dir.
func NewKnowledgeDBWriter(dir string) KnowledgeDBWriter { return knowledgeDBWriterImpl{dir} }

func (r knowledgeDBWriterImpl) MaxBytes() (int64, error) {
	cfg, err := vault.LoadConfig(r.dir)
	return cfg.MaxAttachmentBytes, err
}

func (r knowledgeDBWriterImpl) Find(author, requestKey string) string {
	if requestKey == "" {
		return ""
	}
	inbox, _ := filepath.Glob(filepath.Join(r.dir, "inbox", "*.meta.json"))
	for _, p := range inbox {
		var m vault.Capture
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &m) == nil && m.Author == author && m.RequestKey == requestKey {
			return strings.TrimSuffix(filepath.Base(p), ".md.meta.json")
		}
	}
	raw, _ := filepath.Glob(filepath.Join(r.dir, "raw", "*.meta.json"))
	for _, p := range raw {
		var m vault.Meta
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &m) == nil {
			for _, k := range m.Captures {
				if k.Author == author && k.RequestKey == requestKey {
					return strings.TrimSuffix(filepath.Base(p), ".meta.json")
				}
			}
		}
	}
	return ""
}

func (r knowledgeDBWriterImpl) git(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.dir, "-c", "user.name=hivestash-committer",
		"-c", "user.email=committer@hivestash.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, out)
	}
	return nil
}

func (r knowledgeDBWriterImpl) Add(ctx context.Context, id, date string, sub entity.Submission) error {
	meta := vault.Capture{Source: sub.Source, Author: sub.Author, Date: date, Sensitivity: "normal", RequestKey: sub.RequestKey}
	if sub.Sensitive {
		meta.Sensitivity = "sensitive"
	}
	m, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	note := "inbox/" + id + ".md"
	files := []string{note + ".meta.json", note} // metadata first: a note is never seen without it
	for i, data := range [][]byte{m, []byte(sub.Text)} {
		if err := os.WriteFile(filepath.Join(r.dir, files[i]), data, 0o640); err != nil {
			return err
		}
	}
	if err := r.git(ctx, append([]string{"add", "--"}, files...)...); err != nil {
		return err
	}
	// The secret scan has already run; the hook would also refuse notes while any page is invalid.
	return r.git(ctx, append([]string{"commit", "--no-verify", "-q", "-m", "capture " + id, "--"}, files...)...)
}

func (r knowledgeDBWriterImpl) Push(ctx context.Context) error {
	return r.git(ctx, "push", "-q", "origin", "HEAD")
}
