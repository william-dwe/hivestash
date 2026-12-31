package adminpanel

import (
	"net/http"

	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// SessionHandler signs the owner in and out.
type SessionHandler struct{ panel usecase.AdminPanelUsecase }

// NewSessionHandler returns the handler.
func NewSessionHandler(panel usecase.AdminPanelUsecase) *SessionHandler {
	return &SessionHandler{panel}
}

// SignedIn lets only the owner's session through.
func (h *SessionHandler) SignedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.panel.SignedIn(bearer(r)) {
			fail(w, errorlist.ErrNotSignedIn)
			return
		}
		next(w, r)
	}
}

// Login takes the owner password.
func (h *SessionHandler) Login(w http.ResponseWriter, r *http.Request) {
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
func (h *SessionHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.panel.Logout(bearer(r))
	reply(w, struct{}{})
}
