// Package repository is where data is kept: a hivestash-db, the search index and the
// sign-in records.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// HivestashDBReader reads a hivestash-db.
type HivestashDBReader interface {
	Docs() ([]entity.Document, error)
	Raw() ([]entity.Document, error)
	Skills() ([]entity.Document, error)
	OwnRules() (string, error) // the owner's AGENTS.md, or ""
	MaxBytes() (int64, error)  // the most one note may hold
}

type hivestashDBReaderImpl struct{ dir string }

// NewHivestashDBReader reads the clone in dir.
func NewHivestashDBReader(dir string) HivestashDBReader { return hivestashDBReaderImpl{dir} }

func (r hivestashDBReaderImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r hivestashDBReaderImpl) Raw() ([]entity.Document, error) { return vault.Raw(r.dir) }

func (r hivestashDBReaderImpl) Skills() ([]entity.Document, error) { return vault.Skills(r.dir) }

func (r hivestashDBReaderImpl) MaxBytes() (int64, error) { return maxBytes(r.dir) }

func (r hivestashDBReaderImpl) OwnRules() (string, error) {
	b, err := os.ReadFile(filepath.Join(r.dir, "AGENTS.md"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// HivestashDBWriter writes into a hivestash-db. It does not lock; its caller does.
type HivestashDBWriter interface {
	MaxBytes() (int64, error)
	// Recover finishes or undoes a change that was cut off. Call it before the others.
	Recover(ctx context.Context) error
	// Find returns the id of a note this author already committed under the request key, or "".
	Find(ctx context.Context, author, requestKey string) (string, error)
	// Leftover returns the id and date of the same note and request key lying uncommitted in
	// inbox/, as older versions left it after a failed commit, or "".
	Leftover(sub entity.Submission) (id, date string)
	// Add commits just the note's two files. They appear in inbox/ once committed.
	Add(ctx context.Context, id, date string, sub entity.Submission) error
	// Docs reads the pages and inbox notes as they are now.
	Docs() ([]entity.Document, error)
	// Rewrite commits new text for a page that Docs listed. The page changes once committed.
	Rewrite(ctx context.Context, path, text, message string) error
	Push(ctx context.Context) error
}

type hivestashDBWriterImpl struct{ dir string }

// NewHivestashDBWriter writes to the Git clone in dir.
func NewHivestashDBWriter(dir string) HivestashDBWriter { return hivestashDBWriterImpl{dir} }

func (r hivestashDBWriterImpl) MaxBytes() (int64, error) { return maxBytes(r.dir) }

func maxBytes(dir string) (int64, error) {
	cfg, err := vault.LoadConfig(dir)
	return cfg.MaxAttachmentBytes, err
}

func (r hivestashDBWriterImpl) Find(ctx context.Context, author, requestKey string) (string, error) {
	if requestKey == "" {
		return "", nil
	}
	head, err := r.head(ctx)
	if head == "" || err != nil {
		return "", err
	}
	// Git narrows the files down by the key as JSON writes it; reading them decides.
	key, err := json.Marshal(requestKey)
	if err != nil {
		return "", err
	}
	out, err := r.run(ctx, "", string(key)+"\n", "grep", "-l", "-z", "-a", "--no-color", "-F", "-f", "-", head, "--",
		"inbox/*.meta.json", "raw/*.meta.json")
	if exitCode(err) == 1 {
		return "", nil // no match
	}
	if err != nil {
		return "", err
	}
	for _, object := range strings.FieldsFunc(out, func(c rune) bool { return c == 0 }) {
		text, err := r.run(ctx, "", "", "cat-file", "blob", object)
		if err != nil {
			return "", err
		}
		var m struct {
			vault.Capture // a note in inbox/
			vault.Meta    // an item in raw/
		}
		if json.Unmarshal([]byte(text), &m) != nil {
			continue
		}
		for _, c := range append(m.Captures, m.Capture) {
			if c.Author == author && c.RequestKey == requestKey {
				return strings.TrimSuffix(strings.TrimSuffix(path.Base(object), ".meta.json"), ".md"), nil
			}
		}
	}
	return "", nil
}

func capture(sub entity.Submission, date string) vault.Capture {
	c := vault.Capture{Source: sub.Source, Author: sub.Author, Date: date, Sensitivity: "normal", RequestKey: sub.RequestKey}
	if sub.Sensitive {
		c.Sensitivity = "sensitive"
	}
	return c
}

func (r hivestashDBWriterImpl) Leftover(sub entity.Submission) (id, date string) {
	if sub.RequestKey == "" {
		return "", ""
	}
	metas, _ := filepath.Glob(filepath.Join(r.dir, "inbox", "*.md.meta.json"))
	for _, p := range metas {
		var m vault.Capture
		if b, err := os.ReadFile(p); err != nil || json.Unmarshal(b, &m) != nil || m != capture(sub, m.Date) {
			continue
		}
		note := strings.TrimSuffix(p, ".meta.json")
		if b, err := os.ReadFile(note); err == nil && string(b) == sub.Text {
			return strings.TrimSuffix(filepath.Base(note), ".md"), m.Date
		}
	}
	return "", ""
}

func (r hivestashDBWriterImpl) Add(ctx context.Context, id, date string, sub entity.Submission) error {
	m, err := json.Marshal(capture(sub, date))
	if err != nil {
		return err
	}
	note := "inbox/" + id + ".md"
	// Metadata first: a note is never seen without it. The secret scan has already run, and the
	// pre-commit hook, which would refuse notes while any page is invalid, is not.
	return r.commit(ctx, "capture "+id, newFile{note + ".meta.json", m}, newFile{note, []byte(sub.Text)})
}

func (r hivestashDBWriterImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r hivestashDBWriterImpl) Rewrite(ctx context.Context, path, text, message string) error {
	return r.commit(ctx, message, newFile{path, []byte(text)})
}

func (r hivestashDBWriterImpl) Push(ctx context.Context) error {
	_, err := r.run(ctx, "", "", "push", "-q", "origin", "HEAD")
	return err
}
