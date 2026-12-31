package adminpanel

import (
	"net/http"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// AgentHandler lists and revokes agents.
type AgentHandler struct{ panel usecase.AdminPanelUsecase }

// NewAgentHandler returns the handler.
func NewAgentHandler(panel usecase.AdminPanelUsecase) *AgentHandler { return &AgentHandler{panel} }

// Agents lists who is signed in.
func (h *AgentHandler) Agents(w http.ResponseWriter, _ *http.Request) {
	list, err := h.panel.Agents()
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, append([]entity.Agent{}, list...))
}

// Revoke signs an agent out.
func (h *AgentHandler) Revoke(w http.ResponseWriter, r *http.Request) {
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
