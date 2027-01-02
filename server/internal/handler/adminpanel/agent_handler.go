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

type keyInput struct {
	Client, Name, Permission string
	Roles, Assets            []string
	Sensitive                bool
}

func (in keyInput) access() usecase.KeyInput {
	return usecase.KeyInput{Name: in.Name, Permission: in.Permission, Roles: in.Roles, Assets: in.Assets, Sensitive: in.Sensitive}
}

// CreateKey makes a key and returns it, this once.
func (h *AgentHandler) CreateKey(w http.ResponseWriter, r *http.Request) {
	var in keyInput
	if !input(w, r, &in) {
		return
	}
	key, err := h.panel.CreateKey(in.access())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, map[string]string{"key": key})
}

// SetPermission changes what a key may do.
func (h *AgentHandler) SetPermission(w http.ResponseWriter, r *http.Request) {
	var in keyInput
	if !input(w, r, &in) {
		return
	}
	if err := h.panel.SetAccess(in.Client, in.access()); err != nil {
		fail(w, err)
		return
	}
	reply(w, struct{}{})
}

// Endpoint tells the owner where agents connect.
func (h *AgentHandler) Endpoint(base string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		url := ""
		if base != "" {
			url = base + "/mcp"
		}
		reply(w, map[string]string{"url": url})
	}
}
