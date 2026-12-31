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

// AdminPanelUsecase is the owner's view. It can read everything, sensitive pages included.
// It changes nothing in the knowledge base; it manages who may reach it.
type AdminPanelUsecase interface {
	// Login returns a session for the owner password, or ErrWrongPassword or ErrLocked.
	Login(password string) (string, error)
	Logout(session string)
	SignedIn(session string) bool
	// Pages lists everything, or the best matches for query.
	Pages(ctx context.Context, query string) ([]entity.Hit, error)
	Page(id string) (entity.Document, error)
	Skills() ([]entity.Document, error)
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

	mu       sync.Mutex
	sessions map[string]time.Time // expiry
}

// AdminPanelUsecaseConfig wires a AdminPanelUsecase.
type AdminPanelUsecaseConfig struct {
	OwnerUsecase          OwnerUsecase
	HivestashDBReader     repository.HivestashDBReader
	SearchIndexRepository repository.SearchIndexRepository
	AgentRepository       repository.AgentRepository
}

// NewAdminPanelUsecase returns the usecase. Sessions live in memory, so a restart signs
// the owner out.
func NewAdminPanelUsecase(c AdminPanelUsecaseConfig) AdminPanelUsecase {
	return &adminPanelUsecaseImpl{owner: c.OwnerUsecase, knowledge: c.HivestashDBReader, search: c.SearchIndexRepository,
		agents: c.AgentRepository, sessions: map[string]time.Time{}}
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

func (u *adminPanelUsecaseImpl) docs() ([]entity.Document, error) {
	docs, err := u.knowledge.Docs()
	if err != nil {
		return nil, errorlist.ErrKnowledgeBase
	}
	return docs, nil
}

func (u *adminPanelUsecaseImpl) Pages(ctx context.Context, query string) ([]entity.Hit, error) {
	docs, err := u.docs()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) != "" {
		return u.search.Search(ctx, docs, query)
	}
	slices.SortFunc(docs, func(a, b entity.Document) int { return strings.Compare(a.Domain+a.Title, b.Domain+b.Title) })
	hits := make([]entity.Hit, len(docs))
	for i, d := range docs {
		hits[i].Document = d
	}
	return hits, nil
}

func (u *adminPanelUsecaseImpl) Page(id string) (entity.Document, error) {
	docs, err := u.docs()
	if err != nil {
		return entity.Document{}, err
	}
	skills, err := u.Skills()
	if err != nil {
		return entity.Document{}, err
	}
	docs = append(docs, skills...)
	i := slices.IndexFunc(docs, func(d entity.Document) bool { return d.ID == id })
	if i < 0 {
		return entity.Document{}, errorlist.ErrNoSuchPage
	}
	return docs[i], nil
}

// Skills lists the skill folders. Their approval flow is not built yet.
func (u *adminPanelUsecaseImpl) Skills() ([]entity.Document, error) {
	skills, err := u.knowledge.Skills()
	if err != nil {
		return nil, errorlist.ErrKnowledgeBase
	}
	return skills, nil
}

func (u *adminPanelUsecaseImpl) Agents() ([]entity.Agent, error) {
	list, err := u.agents.Agents()
	if err != nil {
		return nil, errorlist.ErrAgents
	}
	return list, nil
}

func (u *adminPanelUsecaseImpl) Revoke(client string) error { return u.agents.Revoke(client) }
