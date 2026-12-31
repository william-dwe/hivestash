package oauth

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// AgentHandler registers new agents.
type AgentHandler struct{ access usecase.AccessUsecase }

// NewAgentHandler returns the handler.
func NewAgentHandler(access usecase.AccessUsecase) *AgentHandler { return &AgentHandler{access} }

// Register is dynamic client registration (RFC 7591) for public clients only.
func (h *AgentHandler) Register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name      string   `json:"client_name"`
		Redirects []string `json:"redirect_uris"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in)
	id := strings.ToLower(rand.Text())
	if err == nil {
		err = h.access.Register(id, in.Name, in.Redirects)
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid_client_metadata", "error_description": err.Error()})
		return
	}
	writeJSON(w, 201, map[string]any{
		"client_id": id, "client_id_issued_at": time.Now().Unix(), "client_name": in.Name,
		"redirect_uris": in.Redirects, "token_endpoint_auth_method": "none",
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
	})
}
