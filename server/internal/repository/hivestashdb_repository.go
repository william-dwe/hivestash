// Package repository is where data is kept: a hivestash-db, the search index and the
// sign-in records.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// HivestashDBReader reads a hivestash-db.
type HivestashDBReader interface {
	Docs() ([]entity.Document, error)
	Raw() ([]entity.Document, error)
	// CommittedSkills returns the skills as committed. Agents get only the approved ones.
	CommittedSkills(ctx context.Context) ([]entity.Skill, error)
	// SkillFolder returns what is committed under skills/<name>/, valid skill or not.
	SkillFolder(ctx context.Context, name string) (id string, files []entity.CommittedFile, err error)
	OwnRules() (string, error) // the owner's AGENTS.md, or ""
	MaxBytes() (int64, error)  // the most one note may hold
	Assets() []string          // the assets its config lists; none if that cannot be read
	// AssetHolders returns the pages, notes and originals, as what the owner can give an asset.
	AssetHolders() ([]entity.AssetHolder, error)
}

type hivestashDBReaderImpl struct{ dir string }

// NewHivestashDBReader reads the clone in dir.
func NewHivestashDBReader(dir string) HivestashDBReader { return hivestashDBReaderImpl{dir} }

func (r hivestashDBReaderImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r hivestashDBReaderImpl) Raw() ([]entity.Document, error) { return vault.Raw(r.dir) }

func (r hivestashDBReaderImpl) MaxBytes() (int64, error) { return maxBytes(r.dir) }

func (r hivestashDBReaderImpl) Assets() []string { return vault.Assets(r.dir) }

func (r hivestashDBReaderImpl) AssetHolders() ([]entity.AssetHolder, error) {
	return vault.AssetHolders(r.dir)
}

func (r hivestashDBReaderImpl) OwnRules() (string, error) {
	// Every reading agent is shown this, so a link leading out of the database is not followed.
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	b, err := root.ReadFile("AGENTS.md")
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// HivestashDBWriter writes into a hivestash-db. Only one is open per database at a time; its
// calls must not overlap.
type HivestashDBWriter interface {
	MaxBytes() (int64, error)
	Assets() []string
	// Recover finishes or undoes a change that was cut off. Call it before the others.
	Recover(ctx context.Context) error
	// Find returns the id of a note this author already committed under the request key, or "".
	// It first puts the note's files back if they are missing.
	Find(ctx context.Context, author, requestKey string) (string, error)
	// Leftover returns the id and date of the same note and request key lying uncommitted in
	// inbox/, as older versions left it after a failed commit, or "".
	Leftover(sub entity.Submission) (id, date string)
	// Add commits just the note's two files. They appear in inbox/ once committed.
	Add(ctx context.Context, id, date string, sub entity.Submission) error
	// Docs reads the pages and inbox notes as they are now.
	Docs() ([]entity.Document, error)
	// Rewrite commits new text for a page that Docs listed, or returns ErrChanged if the page no
	// longer has the version given. The page changes once committed.
	Rewrite(ctx context.Context, path, version, text, message string) error
	// Assign gives pages, notes and originals an asset in one commit: all of them or, with the
	// reason, none. It returns ErrChanged if one is not as it was shown.
	Assign(ctx context.Context, change entity.AssetChange) error
	// SkillFolder is the reader's: the committer checks what it is about to replace.
	SkillFolder(ctx context.Context, name string) (id string, files []entity.CommittedFile, err error)
	// WriteSkill makes skills/<name>/ hold exactly these files, in one commit. No files
	// deletes the skill.
	WriteSkill(ctx context.Context, name string, files []entity.SkillFile, message string) error
	Push(ctx context.Context) error
	// Close lets another writer open the database.
	Close() error
}

type hivestashDBWriterImpl struct {
	dir  string
	lock *os.File // held from OpenHivestashDBWriter to Close
	env  []string // added to Git's environment
}

// OpenHivestashDBWriter opens the Git clone in dir for writing. It fails, and changes nothing,
// if another writer has it open. The system ends the lock with the process, so it never goes stale.
func OpenHivestashDBWriter(ctx context.Context, dir string) (HivestashDBWriter, error) {
	r := hivestashDBWriterImpl{dir: dir}
	gitDir, err := r.gitDir(ctx)
	if err != nil {
		return nil, err
	}
	// Reading is enough to lock it, whoever made the file. It is never removed.
	f, err := os.OpenFile(filepath.Join(gitDir, writerLockName), os.O_RDONLY|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	for until := time.Now().Add(writerLockWait); ; time.Sleep(50 * time.Millisecond) {
		ok, err := tryLock(f)
		if ok {
			r.lock = f
			return r, nil
		}
		if err == nil && time.Now().After(until) {
			err = errors.New("another committer is running on this database, and only one may")
		}
		if err != nil {
			return nil, errors.Join(fmt.Errorf("%s: %w", f.Name(), err), f.Close())
		}
	}
}

func (r hivestashDBWriterImpl) Close() error { return r.lock.Close() }

func (r hivestashDBWriterImpl) MaxBytes() (int64, error) { return maxBytes(r.dir) }

func (r hivestashDBWriterImpl) Assets() []string { return vault.Assets(r.dir) }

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
		if !slices.ContainsFunc(append(m.Captures, m.Capture), func(c vault.Capture) bool {
			return c.Author == author && c.RequestKey == requestKey
		}) {
			continue
		}
		// The key counts only if the text itself is committed too.
		_, name, _ := strings.Cut(object, ":")
		id := strings.TrimSuffix(path.Base(name), ".meta.json")
		if path.Dir(name) == "inbox" {
			note := strings.TrimSuffix(name, ".meta.json")
			if in, err := r.run(ctx, "", "", "ls-tree", "-z", head, "--", note); err != nil {
				return "", err
			} else if in != "" {
				return strings.TrimSuffix(id, ".md"), r.restore(ctx, head, name, note)
			}
			continue
		}
		items, err := r.run(ctx, "", "", "ls-tree", "-z", "--name-only", head, "--", "raw/")
		if err != nil {
			return "", err
		}
		if slices.ContainsFunc(strings.Split(items, "\x00"), func(item string) bool {
			return item != name && strings.HasPrefix(item, "raw/"+id)
		}) {
			return id, nil
		}
	}
	return "", nil
}

// restore puts the files of a committed note back if they are missing from disk, unless the
// note has been moved to raw/ and that is not committed yet.
func (r hivestashDBWriterImpl) restore(ctx context.Context, head, meta, note string) error {
	var missing []newFile
	for _, name := range []string{meta, note} {
		if now, err := r.version(name); err != nil {
			return err
		} else if now != "" {
			continue
		}
		text, err := r.run(ctx, "", "", "cat-file", "--filters", head+":"+name)
		if err != nil {
			return err
		}
		missing = append(missing, newFile{path: name, text: text})
		if name == note {
			if moved, _ := filepath.Glob(filepath.Join(r.dir, "raw", vault.Version(text)+"*")); len(moved) > 0 {
				return nil
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return r.commit(ctx, "restore "+note, missing...)
}

func capture(sub entity.Submission, date string) vault.Capture {
	c := vault.Capture{Source: sub.Source, Author: sub.Author, Date: date, Sensitivity: "normal",
		RequestKey: sub.RequestKey, Asset: sub.Asset}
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
		if b, err := os.ReadFile(p); err != nil || json.Unmarshal(b, &m) != nil {
			continue
		}
		if m.Asset == "" { // from before there were assets; Add writes the one given now
			m.Asset = sub.Asset
		}
		if m != capture(sub, m.Date) {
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
	files := []newFile{{path: note + ".meta.json", text: string(m)}, {path: note, text: sub.Text}}
	for i := range files {
		if files[i].base, err = r.version(files[i].path); err != nil { // there only for a leftover note
			return err
		}
	}
	return r.commit(ctx, "capture "+id, files...)
}

func (r hivestashDBWriterImpl) Docs() ([]entity.Document, error) { return vault.Docs(r.dir) }

func (r hivestashDBWriterImpl) Rewrite(ctx context.Context, path, version, text, message string) error {
	return r.commit(ctx, message, newFile{path: path, base: version, text: text})
}

func (r hivestashDBWriterImpl) Assign(ctx context.Context, change entity.AssetChange) error {
	edits, err := vault.Assign(r.dir, change)
	if errors.Is(err, vault.ErrStale) {
		return errorlist.ErrChanged
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errorlist.ErrRefused, err)
	}
	files := make([]newFile, len(edits))
	for i, e := range edits {
		files[i] = newFile{path: e.Path, base: e.Base, text: e.Text}
	}
	return r.commit(ctx, fmt.Sprintf("assign %d to %s", len(files), change.Asset), files...)
}

func (r hivestashDBWriterImpl) Push(ctx context.Context) error {
	_, err := r.run(ctx, "", "", "push", "-q", "origin", "HEAD")
	return err
}
