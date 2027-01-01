package usecase

import (
	"crypto/rand"
	"sync"
	"time"
)

const sessionLife = 12 * time.Hour // how long a dashboard sign-in lasts

// SessionUsecase holds the owner's dashboard sessions. The panel makes them, and the
// private address accepts them on its consent page.
type SessionUsecase interface {
	Start() string
	End(session string)
	SignedIn(session string) bool
}

type sessionUsecaseImpl struct {
	life time.Duration

	mu       sync.Mutex
	sessions map[string]time.Time // expiry
}

// NewDashboardSessions returns the store the server runs with.
func NewDashboardSessions() SessionUsecase { return NewSessionUsecase(sessionLife) }

// NewSessionUsecase returns an empty store. Sessions live in memory, so a restart signs
// the owner out.
func NewSessionUsecase(life time.Duration) SessionUsecase {
	return &sessionUsecaseImpl{life: life, sessions: map[string]time.Time{}}
}

func (u *sessionUsecaseImpl) Start() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	for s, until := range u.sessions {
		if now.After(until) {
			delete(u.sessions, s)
		}
	}
	session := rand.Text()
	u.sessions[session] = now.Add(u.life)
	return session
}

func (u *sessionUsecaseImpl) End(session string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.sessions, session)
}

func (u *sessionUsecaseImpl) SignedIn(session string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return time.Now().Before(u.sessions[session])
}
