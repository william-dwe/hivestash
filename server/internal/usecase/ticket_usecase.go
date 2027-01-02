package usecase

import (
	"crypto/rand"
	"sync"
	"time"
)

const (
	ticketLife = 5 * time.Minute // how long the owner has to choose what an agent may do
	maxTickets = 100             // the oldest goes first
)

// TicketUsecase remembers that the owner proved who they are on the first step of the consent
// page, for one answer to the second. Only its random name leaves the server.
type TicketUsecase interface {
	// Issue returns a ticket for the request that bound stands for. BySession says what the
	// proof was: the dashboard session, and not the password.
	Issue(bound string, bySession bool) string
	// Take uses a ticket up, whatever comes of it. It is good once, until it expires, and for
	// the request it was issued for.
	Take(ticket, bound string) (bySession, ok bool)
}

type ticket struct {
	bound     string
	bySession bool
	until     time.Time
}

type ticketUsecaseImpl struct {
	life time.Duration

	mu      sync.Mutex
	tickets map[string]ticket
}

// NewConsentTickets returns the store the server runs with.
func NewConsentTickets() TicketUsecase { return NewTicketUsecase(ticketLife) }

// NewTicketUsecase returns an empty store. Tickets live in memory, so a restart ends them.
func NewTicketUsecase(life time.Duration) TicketUsecase {
	return &ticketUsecaseImpl{life: life, tickets: map[string]ticket{}}
}

func (u *ticketUsecaseImpl) Issue(bound string, bySession bool) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	oldest := ""
	for name, t := range u.tickets {
		if !now.Before(t.until) {
			delete(u.tickets, name)
		} else if oldest == "" || t.until.Before(u.tickets[oldest].until) {
			oldest = name
		}
	}
	if len(u.tickets) >= maxTickets {
		delete(u.tickets, oldest)
	}
	name := rand.Text()
	u.tickets[name] = ticket{bound, bySession, now.Add(u.life)}
	return name
}

func (u *ticketUsecaseImpl) Take(name, bound string) (bySession, ok bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	t, ok := u.tickets[name]
	delete(u.tickets, name)
	return t.bySession, ok && t.bound == bound && time.Now().Before(t.until)
}
