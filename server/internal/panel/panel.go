// Package panel is the owner's read-only view, served to the web app. It can read
// everything, sensitive pages included, and its one change is revoking an agent.
package panel

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/william-dwe/hivestash/server/internal/signin"
	"github.com/william-dwe/hivestash/server/internal/tools"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// Config says where the knowledge base and the private sign-in records are.
type Config struct {
	Dir, Database          string
	Password, PasswordHash string
}

type panel struct {
	Config
	check    func(string) bool
	mu       sync.Mutex
	sessions map[string]time.Time // expiry
	failures []time.Time
}

type page struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Domain    string `json:"domain"`
	Path      string `json:"path"`
	Verified  string `json:"verification"`
	Sensitive bool   `json:"sensitive"`
	Inbox     bool   `json:"inbox"`
	Snippet   string `json:"snippet,omitempty"`
	Text      string `json:"text,omitempty"`
}

func view(d vault.Doc) page {
	return page{ID: d.ID, Title: d.Title, Type: d.Type, Domain: d.Domain, Path: d.Path,
		Verified: d.Verification, Sensitive: d.Sensitive, Inbox: d.Inbox}
}

// New returns the API. Its sessions live in memory, so a restart signs the owner out.
func New(c Config) (http.Handler, error) {
	check, err := signin.PasswordChecker(c.Password, c.PasswordHash)
	if err != nil {
		return nil, err
	}
	p := &panel{Config: c, check: check, sessions: map[string]time.Time{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", p.login)
	mux.HandleFunc("POST /logout", p.signedIn(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		delete(p.sessions, bearer(r))
		p.mu.Unlock()
		reply(w, struct{}{})
	}))
	mux.HandleFunc("GET /pages", p.signedIn(p.pages))
	mux.HandleFunc("GET /page", p.signedIn(p.page))
	mux.HandleFunc("GET /agents", p.signedIn(func(w http.ResponseWriter, _ *http.Request) {
		list, err := signin.Agents(p.Database)
		if err != nil {
			http.Error(w, "cannot read sign-ins", http.StatusInternalServerError)
			return
		}
		reply(w, append([]signin.Agent{}, list...))
	}))
	mux.HandleFunc("POST /revoke", p.signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Client string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil || in.Client == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := signin.Revoke(p.Database, in.Client); err != nil {
			http.Error(w, "could not revoke", http.StatusInternalServerError)
			return
		}
		reply(w, struct{}{})
	}))
	return mux, nil
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func (p *panel) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		ok := time.Now().Before(p.sessions[bearer(r)])
		p.mu.Unlock()
		if !ok {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// login allows five wrong passwords in 15 minutes.
func (p *panel) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	p.failures = slices.DeleteFunc(p.failures, func(t time.Time) bool { return now.Sub(t) > 15*time.Minute })
	if len(p.failures) >= 5 {
		http.Error(w, "too many attempts", http.StatusTooManyRequests)
		return
	}
	if !p.check(in.Password) {
		p.failures = append(p.failures, now)
		http.Error(w, "wrong password", http.StatusUnauthorized)
		return
	}
	for s, until := range p.sessions {
		if now.After(until) {
			delete(p.sessions, s)
		}
	}
	session := rand.Text()
	p.sessions[session] = now.Add(12 * time.Hour)
	reply(w, map[string]string{"session": session})
}

func (p *panel) pages(w http.ResponseWriter, r *http.Request) {
	docs, err := vault.Docs(p.Dir)
	if err != nil {
		http.Error(w, "cannot read the knowledge base", http.StatusInternalServerError)
		return
	}
	out := []page{}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		hits, err := tools.Find(r.Context(), docs, q, nil)
		if err != nil {
			http.Error(w, "search failed", http.StatusInternalServerError)
			return
		}
		for _, h := range hits {
			v := view(h.Doc)
			v.Snippet = h.Snippet
			out = append(out, v)
		}
	} else {
		for _, d := range docs {
			out = append(out, view(d))
		}
		slices.SortFunc(out, func(a, b page) int { return strings.Compare(a.Domain+a.Title, b.Domain+b.Title) })
	}
	reply(w, out)
}

func (p *panel) page(w http.ResponseWriter, r *http.Request) {
	docs, err := vault.Docs(p.Dir)
	if err != nil {
		http.Error(w, "cannot read the knowledge base", http.StatusInternalServerError)
		return
	}
	id := r.URL.Query().Get("id")
	i := slices.IndexFunc(docs, func(d vault.Doc) bool { return d.ID == id })
	if i < 0 {
		http.Error(w, "no such page", http.StatusNotFound)
		return
	}
	v := view(docs[i])
	v.Text = docs[i].Text
	reply(w, v)
}
