package usecase

import (
	"context"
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

// CommitUsecase is the committer's rules: it is the only writer of a hivestash-db.
type CommitUsecase interface {
	// Save refuses secrets, never saves one request key twice, and returns the note's id.
	Save(ctx context.Context, sub entity.Submission) (string, error)
	// Verify records the owner's verdict on a wiki page, if the page is still the version read.
	Verify(ctx context.Context, path, version string, verified bool) error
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

func (u *commitUsecaseImpl) Save(ctx context.Context, sub entity.Submission) (string, error) {
	limit, err := u.notes.MaxBytes()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(sub.Text) == "" || sub.Author == "" || sub.Source == "" {
		return "", fmt.Errorf("%w: text, source and author are required", errorlist.ErrRefused)
	}
	if int64(len(sub.Text)) > limit {
		return "", fmt.Errorf("%w: the note is too large", errorlist.ErrRefused)
	}
	if found := secrets.Scan([]byte(sub.Text + "\n" + sub.Source + "\n" + sub.Author + "\n" + sub.RequestKey)); len(found) > 0 {
		return "", fmt.Errorf("%w: looks like it holds a password or key (%s)", errorlist.ErrRefused, strings.Join(found, "; "))
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if id := u.notes.Find(sub.Author, sub.RequestKey); id != "" {
		return id, nil
	}
	now := time.Now()
	id := vault.NewID(now)
	if err := u.notes.Add(ctx, id, now.Format("2006-01-02"), sub); err != nil {
		u.alerts.Alert("a captured note was not committed")
		return "", err
	}
	if u.push {
		go u.pushNow()
	}
	return id, nil
}

func (u *commitUsecaseImpl) Verify(ctx context.Context, path, version string, verified bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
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
	if err := u.notes.Rewrite(ctx, path, text, message); err != nil {
		u.alerts.Alert("a verification was not committed")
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
