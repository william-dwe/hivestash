package usecase

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
)

const sessionLife = 12 * time.Hour

// PanelUsecase is the owner's read-only view. It can read everything, sensitive pages
// included, and its one change is revoking an agent.
type PanelUsecase interface {
	// Login returns a session for the owner password, or ErrWrongPassword or ErrLocked.
	Login(password string) (string, error)
	Logout(session string)
	SignedIn(session string) bool
	// Pages lists everything, or the best matches for query.
	Pages(ctx context.Context, query string) ([]entity.Hit, error)
	Page(id string) (entity.Doc, error)
	Agents() ([]entity.Agent, error)
	Revoke(client string) error
}

type panelUsecaseImpl struct {
	owner     OwnerUsecase
	knowledge repository.KnowledgeRepository
	search    repository.SearchRepository
	agents    repository.AgentRepository

	mu       sync.Mutex
	sessions map[string]time.Time // expiry
}

// PanelUsecaseConfig wires a PanelUsecase.
type PanelUsecaseConfig struct {
	OwnerUsecase        OwnerUsecase
	KnowledgeRepository repository.KnowledgeRepository
	SearchRepository    repository.SearchRepository
	AgentRepository     repository.AgentRepository
}

// NewPanelUsecase returns the usecase. Sessions live in memory, so a restart signs
// the owner out.
func NewPanelUsecase(c PanelUsecaseConfig) PanelUsecase {
	return &panelUsecaseImpl{owner: c.OwnerUsecase, knowledge: c.KnowledgeRepository, search: c.SearchRepository,
		agents: c.AgentRepository, sessions: map[string]time.Time{}}
}

func (u *panelUsecaseImpl) Login(password string) (string, error) {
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

func (u *panelUsecaseImpl) Logout(session string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.sessions, session)
}

func (u *panelUsecaseImpl) SignedIn(session string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return time.Now().Before(u.sessions[session])
}

func (u *panelUsecaseImpl) docs() ([]entity.Doc, error) {
	docs, err := u.knowledge.Docs()
	if err != nil {
		return nil, errorlist.ErrKnowledgeBase
	}
	return docs, nil
}

func (u *panelUsecaseImpl) Pages(ctx context.Context, query string) ([]entity.Hit, error) {
	docs, err := u.docs()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) != "" {
		return u.search.Search(ctx, docs, query)
	}
	slices.SortFunc(docs, func(a, b entity.Doc) int { return strings.Compare(a.Domain+a.Title, b.Domain+b.Title) })
	hits := make([]entity.Hit, len(docs))
	for i, d := range docs {
		hits[i].Doc = d
	}
	return hits, nil
}

func (u *panelUsecaseImpl) Page(id string) (entity.Doc, error) {
	docs, err := u.docs()
	if err != nil {
		return entity.Doc{}, err
	}
	i := slices.IndexFunc(docs, func(d entity.Doc) bool { return d.ID == id })
	if i < 0 {
		return entity.Doc{}, errorlist.ErrNoSuchPage
	}
	return docs[i], nil
}

func (u *panelUsecaseImpl) Agents() ([]entity.Agent, error) {
	list, err := u.agents.Agents()
	if err != nil {
		return nil, errorlist.ErrAgents
	}
	return list, nil
}

func (u *panelUsecaseImpl) Revoke(client string) error { return u.agents.Revoke(client) }
