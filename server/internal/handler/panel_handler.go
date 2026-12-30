package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// PanelHandler is the JSON API the web app uses.
type PanelHandler struct{ panel usecase.PanelUsecase }

// NewPanelHandler returns the handler.
func NewPanelHandler(panel usecase.PanelUsecase) *PanelHandler { return &PanelHandler{panel} }

type panelPage struct {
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

func view(d entity.Doc) panelPage {
	return panelPage{ID: d.ID, Title: d.Title, Type: d.Type, Domain: d.Domain, Path: d.Path,
		Verified: d.Verification, Sensitive: d.Sensitive, Inbox: d.Inbox}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, errorlist.ErrWrongPassword), errors.Is(err, errorlist.ErrNotSignedIn):
		status = http.StatusUnauthorized
	case errors.Is(err, errorlist.ErrLocked):
		status = http.StatusTooManyRequests
	case errors.Is(err, errorlist.ErrNoSuchPage):
		status = http.StatusNotFound
	}
	http.Error(w, http.StatusText(status), status)
}

func input(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(v) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// SignedIn lets only the owner's session through.
func (h *PanelHandler) SignedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.panel.SignedIn(bearer(r)) {
			fail(w, errorlist.ErrNotSignedIn)
			return
		}
		next(w, r)
	}
}

// Login takes the owner password.
func (h *PanelHandler) Login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !input(w, r, &in) {
		return
	}
	session, err := h.panel.Login(in.Password)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, map[string]string{"session": session})
}

// Logout ends the session.
func (h *PanelHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.panel.Logout(bearer(r))
	reply(w, struct{}{})
}

// Pages lists or searches.
func (h *PanelHandler) Pages(w http.ResponseWriter, r *http.Request) {
	hits, err := h.panel.Pages(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		fail(w, err)
		return
	}
	out := []panelPage{}
	for _, hit := range hits {
		v := view(hit.Doc)
		v.Snippet = hit.Snippet
		out = append(out, v)
	}
	reply(w, out)
}

// Page returns one doc in full.
func (h *PanelHandler) Page(w http.ResponseWriter, r *http.Request) {
	d, err := h.panel.Page(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, err)
		return
	}
	v := view(d)
	v.Text = d.Text
	reply(w, v)
}

// Agents lists who is signed in.
func (h *PanelHandler) Agents(w http.ResponseWriter, _ *http.Request) {
	list, err := h.panel.Agents()
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, append([]entity.Agent{}, list...))
}

// Revoke signs an agent out.
func (h *PanelHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	var in struct{ Client string }
	if !input(w, r, &in) {
		return
	}
	if in.Client == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := h.panel.Revoke(in.Client); err != nil {
		fail(w, err)
		return
	}
	reply(w, struct{}{})
}
