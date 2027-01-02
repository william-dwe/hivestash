package usecase

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/secrets"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// The most bytes the fields beside the text may hold.
const (
	maxSource     = 2000
	maxRequestKey = 200
)

// CommitUsecase is the committer's rules: it is the only writer of a hivestash-db.
type CommitUsecase interface {
	// Save refuses secrets, never saves one request key twice, and returns the note's id.
	Save(ctx context.Context, sub entity.Submission) (string, error)
	// NoteLimit is the most bytes a note's text may hold.
	NoteLimit() (int64, error)
	// Verify records the owner's verdict on a wiki page, if the page is still the version read.
	Verify(ctx context.Context, path, version string, verified bool) error
	// Assign gives items an asset: all of them or none.
	Assign(ctx context.Context, change entity.AssetChange) error
	// Skill commits the files of a skill the owner approved, or deletes it.
	Skill(ctx context.Context, c entity.SkillChange) error
}

type commitUsecaseImpl struct {
	notes  repository.HivestashDBWriter
	alerts client.AlertClient
	push   bool
	mu     sync.Mutex // one writer at a time
}

// CommitUsecaseConfig wires a CommitUsecase.
type CommitUsecaseConfig struct {
	HivestashDBWriter repository.HivestashDBWriter
	AlertClient       client.AlertClient
	Push              bool // push to origin after each commit
}

// NewCommitUsecase returns the usecase.
func NewCommitUsecase(c CommitUsecaseConfig) CommitUsecase {
	return &commitUsecaseImpl{notes: c.HivestashDBWriter, alerts: c.AlertClient, push: c.Push}
}

func (u *commitUsecaseImpl) NoteLimit() (int64, error) { return u.notes.MaxBytes() }

func (u *commitUsecaseImpl) Save(ctx context.Context, sub entity.Submission) (string, error) {
	limit, err := u.notes.MaxBytes()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(sub.Text) == "" || sub.Author == "" || sub.Source == "" {
		return "", fmt.Errorf("%w: text, source and author are required", errorlist.ErrRefused)
	}
	if !slices.Contains(u.notes.Assets(), sub.Asset) {
		return "", fmt.Errorf("%w: a note needs an asset that is in the config", errorlist.ErrRefused)
	}
	for _, f := range []struct {
		name, value string
		most        int
	}{{"source", sub.Source, maxSource}, {"request_key", sub.RequestKey, maxRequestKey}} {
		if len(f.value) > f.most {
			return "", fmt.Errorf("%w: %s is %d bytes and at most %d fit", errorlist.ErrRefused, f.name, len(f.value), f.most)
		}
	}
	if int64(len(sub.Text)) > limit {
		return "", fmt.Errorf("%w: the note is %d bytes and at most %d fit; split it into smaller notes",
			errorlist.ErrRefused, len(sub.Text), limit)
	}
	if found := secrets.Scan([]byte(sub.Text + "\n" + sub.Source + "\n" + sub.Author + "\n" + sub.RequestKey)); len(found) > 0 {
		return "", fmt.Errorf("%w: looks like it holds a password or key (%s)", errorlist.ErrRefused, strings.Join(found, "; "))
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	id, added, err := u.add(ctx, sub)
	if err != nil {
		u.alerts.Alert("a captured note was not committed")
		return "", err
	}
	if added && u.push {
		go u.pushNow()
	}
	return id, nil
}

// add commits the note, unless an earlier request already did.
func (u *commitUsecaseImpl) add(ctx context.Context, sub entity.Submission) (id string, added bool, err error) {
	if err := ctx.Err(); err != nil { // the agent gave up while waiting for its turn
		return "", false, err
	}
	if err := u.notes.Recover(ctx); err != nil {
		return "", false, err
	}
	if id, err := u.notes.Find(ctx, sub.Author, sub.RequestKey); id != "" || err != nil {
		return id, false, err
	}
	id, date := u.notes.Leftover(sub)
	if id == "" {
		now := time.Now()
		id, date = vault.NewID(now), now.Format("2006-01-02")
	}
	return id, true, u.notes.Add(ctx, id, date, sub)
}

func (u *commitUsecaseImpl) Verify(ctx context.Context, path, version string, verified bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := u.notes.Recover(ctx); err != nil {
		u.alerts.Alert("a verification was not committed")
		return err
	}
	docs, err := u.notes.Docs()
	if err != nil {
		return err
	}
	// Only a path the reader itself found is written, and only under wiki/.
	i := slices.IndexFunc(docs, func(d entity.Document) bool { return !d.Inbox && d.Path == path })
	if i < 0 {
		return errorlist.ErrNoSuchPage
	}
	if vault.Version(docs[i].Text) != version {
		return errorlist.ErrChanged
	}
	text, err := vault.SetVerification(docs[i].Text, verified, time.Now().Format("2006-01-02"))
	if err != nil {
		return err
	}
	message := "unverify " + docs[i].ID
	if verified {
		message = "verify " + docs[i].ID
	}
	err = u.notes.Rewrite(ctx, path, version, text, message)
	if errors.Is(err, errorlist.ErrChanged) {
		return errorlist.ErrChanged
	}
	if err != nil {
		u.alerts.Alert("a verification was not committed")
		return err
	}
	if u.push {
		go u.pushNow()
	}
	return nil
}

// Assign refuses, with a reason the owner can read, what would break the rules on assets.
func (u *commitUsecaseImpl) Assign(ctx context.Context, change entity.AssetChange) error {
	if len(change.Items) == 0 {
		return fmt.Errorf("%w: nothing is selected", errorlist.ErrRefused)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := u.notes.Recover(ctx); err != nil {
		u.alerts.Alert("a change of asset was not committed")
		return err
	}
	if err := u.notes.Assign(ctx, change); err != nil {
		if !errors.Is(err, errorlist.ErrChanged) && !errors.Is(err, errorlist.ErrRefused) {
			u.alerts.Alert("a change of asset was not committed")
		}
		return err
	}
	if u.push {
		go u.pushNow()
	}
	return nil
}

// Skill refuses what could not have been proposed, and refuses with ErrChanged if the
// committed folder is not the one the owner saw. A commit is not an approval.
func (u *commitUsecaseImpl) Skill(ctx context.Context, c entity.SkillChange) error {
	if !vault.SkillName(c.Name) || c.Message == "" {
		return fmt.Errorf("%w: a skill needs a name and a message", errorlist.ErrRefused)
	}
	if len(c.Files) > 0 {
		if _, err := vault.ProposedSkill(c.Name, c.Files); err != nil {
			return fmt.Errorf("%w: %s", errorlist.ErrRefused, err)
		}
		if err := scanSkill(c.Files, c.Message); err != nil {
			return err
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := u.notes.Recover(ctx); err != nil {
		u.alerts.Alert("a skill was not committed")
		return err
	}
	if len(c.Files) > 0 {
		folder, _, err := u.notes.SkillFolder(ctx, c.Name)
		if err != nil {
			return err
		}
		if folder != c.Base {
			return errorlist.ErrChanged
		}
	}
	if err := u.notes.WriteSkill(ctx, c.Name, c.Files, c.Message); err != nil {
		if !errors.Is(err, errorlist.ErrChanged) && !errors.Is(err, errorlist.ErrUncommitted) {
			u.alerts.Alert("a skill was not committed")
		}
		return err
	}
	if u.push {
		go u.pushNow()
	}
	return nil
}

func (u *commitUsecaseImpl) pushNow() {
	u.mu.Lock()
	defer u.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := u.notes.Push(ctx); err != nil {
		log.Print(err)
		u.alerts.Alert("the push of hivestash-db failed")
	}
}
