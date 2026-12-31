package usecase

import (
	"cmp"
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

const sessionLife = 12 * time.Hour

// AdminPanelUsecase is the owner's view. It can read everything, sensitive pages included.
// Its one change to the knowledge base is verifying a page, which the committer writes.
type AdminPanelUsecase interface {
	// Login returns a session for the owner password, or ErrWrongPassword or ErrLocked.
	Login(password string) (string, error)
	Logout(session string)
	SignedIn(session string) bool
	// Pages lists one kind of document, "wiki", "raw" or "skill", or its best matches for query.
	Pages(ctx context.Context, kind, query string) ([]entity.Hit, error)
	Page(id string) (entity.Document, error)
	// Verify records the owner's verdict on the version of a wiki page they read.
	Verify(ctx context.Context, id, version string, verified bool) error
	Agents() ([]entity.Agent, error)
	Revoke(client string) error
	CreateKey(name, permission string, sensitive bool) (string, error)
	SetPermission(id, permission string, sensitive bool) error
}

type adminPanelUsecaseImpl struct {
	owner     OwnerUsecase
	knowledge repository.HivestashDBReader
	search    repository.SearchIndexRepository
	agents    repository.AgentRepository
	committer client.CommitterClient

	mu       sync.Mutex
	sessions map[string]time.Time // expiry
}

// AdminPanelUsecaseConfig wires a AdminPanelUsecase.
type AdminPanelUsecaseConfig struct {
	OwnerUsecase          OwnerUsecase
	HivestashDBReader     repository.HivestashDBReader
	SearchIndexRepository repository.SearchIndexRepository
	AgentRepository       repository.AgentRepository
	CommitterClient       client.CommitterClient
}

// NewAdminPanelUsecase returns the usecase. Sessions live in memory, so a restart signs
// the owner out.
func NewAdminPanelUsecase(c AdminPanelUsecaseConfig) AdminPanelUsecase {
	return &adminPanelUsecaseImpl{owner: c.OwnerUsecase, knowledge: c.HivestashDBReader, search: c.SearchIndexRepository,
		agents: c.AgentRepository, committer: c.CommitterClient, sessions: map[string]time.Time{}}
}

func (u *adminPanelUsecaseImpl) Login(password string) (string, error) {
	if err := u.owner.Check(password); err != nil {
		return "", err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	for s, until := range u.sessions {
		if now.After(until) {
			delete(u.sessions, s)
		}
	}
	session := rand.Text()
	u.sessions[session] = now.Add(sessionLife)
	return session, nil
}

func (u *adminPanelUsecaseImpl) Logout(session string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.sessions, session)
}

func (u *adminPanelUsecaseImpl) SignedIn(session string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return time.Now().Before(u.sessions[session])
}

// docs returns one kind of document. "raw" holds the originals and the notes still in the
// inbox; those are titled by their first line, since their file names say nothing.
func (u *adminPanelUsecaseImpl) docs(kind string) ([]entity.Document, error) {
	var docs []entity.Document
	var err error
	switch kind {
	case "skill":
		docs, err = u.knowledge.Skills()
	case "wiki":
		docs, err = u.knowledge.Docs()
		docs = slices.DeleteFunc(docs, func(d entity.Document) bool { return d.Inbox })
	case "raw":
		var raw []entity.Document
		docs, err = u.knowledge.Docs()
		if err == nil {
			raw, err = u.knowledge.Raw()
		}
		docs = append(slices.DeleteFunc(docs, func(d entity.Document) bool { return !d.Inbox }), raw...)
		for i := range docs {
			docs[i].Title = headline(docs[i].Text, docs[i].Title)
		}
	default:
		return nil, errorlist.ErrNoSuchPage
	}
	if err != nil {
		return nil, errorlist.ErrKnowledgeBase
	}
	return docs, nil
}

// headline is the first line of a note that says something, cut short.
func headline(text, fallback string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#>-* ")); line != "" {
			if r := []rune(line); len(r) > 80 {
				return string(r[:80]) + "..."
			}
			return line
		}
	}
	return fallback
}

func (u *adminPanelUsecaseImpl) Pages(ctx context.Context, kind, query string) ([]entity.Hit, error) {
	docs, err := u.docs(kind)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) != "" {
		return u.search.Search(ctx, docs, query)
	}
	slices.SortFunc(docs, func(a, b entity.Document) int {
		// Newest notes first; pages by domain and title.
		return cmp.Or(strings.Compare(b.Date, a.Date), strings.Compare(a.Domain+a.Title, b.Domain+b.Title))
	})
	hits := make([]entity.Hit, len(docs))
	for i, d := range docs {
		hits[i].Document = d
	}
	return hits, nil
}

func (u *adminPanelUsecaseImpl) Page(id string) (entity.Document, error) {
	for _, kind := range []string{"wiki", "raw", "skill"} {
		docs, err := u.docs(kind)
		if err != nil {
			return entity.Document{}, err
		}
		if i := slices.IndexFunc(docs, func(d entity.Document) bool { return d.ID == id }); i >= 0 {
			d := docs[i]
			d.Version = vault.Version(d.Text)
			return d, nil
		}
	}
	return entity.Document{}, errorlist.ErrNoSuchPage
}

func (u *adminPanelUsecaseImpl) Verify(ctx context.Context, id, version string, verified bool) error {
	d, err := u.Page(id)
	if err != nil {
		return err
	}
	return u.committer.Verify(ctx, d.Path, version, verified)
}

func (u *adminPanelUsecaseImpl) Agents() ([]entity.Agent, error) {
	list, err := u.agents.Agents()
	if err != nil {
		return nil, errorlist.ErrAgents
	}
	return list, nil
}

func (u *adminPanelUsecaseImpl) Revoke(client string) error { return u.agents.Revoke(client) }
