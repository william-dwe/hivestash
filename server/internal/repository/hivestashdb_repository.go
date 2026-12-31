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

// HivestashDBReader reads a hivestash-db.
type HivestashDBReader interface {
	Docs() ([]entity.Document, error)
	Raw() ([]entity.Document, error)
	Skills() ([]entity.Document, error)
	OwnRules() (string, error) // the owner's AGENTS.md, or ""
}

type hivestashDBReaderImpl struct{ dir string }

// NewHivestashDBReader reads the clone in dir.
func NewHivestashDBReader(dir string) HivestashDBReader { return hivestashDBReaderImpl{dir} }

func (r hivestashDBReaderImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r hivestashDBReaderImpl) Raw() ([]entity.Document, error) { return vault.Raw(r.dir) }

func (r hivestashDBReaderImpl) Skills() ([]entity.Document, error) { return vault.Skills(r.dir) }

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
	// Find returns the id of a note this author already saved under the request key, or "".
	Find(author, requestKey string) string
	// Add writes the note to inbox/ and commits just its two files.
	Add(ctx context.Context, id, date string, sub entity.Submission) error
	// Docs reads the pages and inbox notes as they are now.
	Docs() ([]entity.Document, error)
	// Rewrite replaces a page that Docs listed and commits just that file.
	Rewrite(ctx context.Context, path, text, message string) error
	Push(ctx context.Context) error
}

type hivestashDBWriterImpl struct{ dir string }

// NewHivestashDBWriter writes to the Git clone in dir.
func NewHivestashDBWriter(dir string) HivestashDBWriter { return hivestashDBWriterImpl{dir} }

func (r hivestashDBWriterImpl) MaxBytes() (int64, error) {
	cfg, err := vault.LoadConfig(r.dir)
	return cfg.MaxAttachmentBytes, err
}

func (r hivestashDBWriterImpl) Find(author, requestKey string) string {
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

func (r hivestashDBWriterImpl) git(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.dir, "-c", "user.name=hivestash-committer",
		"-c", "user.email=committer@hivestash.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, out)
	}
	return nil
}

func (r hivestashDBWriterImpl) Add(ctx context.Context, id, date string, sub entity.Submission) error {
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

func (r hivestashDBWriterImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r hivestashDBWriterImpl) Rewrite(ctx context.Context, path, text, message string) error {
	if err := os.WriteFile(filepath.Join(r.dir, path), []byte(text), 0o640); err != nil {
		return err
	}
	if err := r.git(ctx, "add", "--", path); err != nil {
		return err
	}
	return r.git(ctx, "commit", "--no-verify", "-q", "-m", message, "--", path)
}

func (r hivestashDBWriterImpl) Push(ctx context.Context) error {
	return r.git(ctx, "push", "-q", "origin", "HEAD")
}
