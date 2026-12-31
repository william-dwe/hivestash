package oauth

import (
	"net/http"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// MetadataHandler describes the server to agents that are about to sign in.
type MetadataHandler struct{ base, resource string }

// NewMetadataHandler returns the handler for the address base.
func NewMetadataHandler(base string) *MetadataHandler {
	return &MetadataHandler{base: base, resource: base + "/mcp"}
}

// ResourceMetadata describes the protected resource.
func (h *MetadataHandler) ResourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"resource": h.resource, "authorization_servers": []string{h.base},
		"scopes_supported": usecase.Permissions(), "bearer_methods_supported": []string{"header"},
	})
}

// ServerMetadata describes the authorization server.
func (h *MetadataHandler) ServerMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"issuer":                                         h.base,
		"authorization_endpoint":                         h.base + "/authorize",
		"token_endpoint":                                 h.base + "/token",
		"registration_endpoint":                          h.base + "/register",
		"revocation_endpoint":                            h.base + "/revoke",
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"scopes_supported":                               append([]string{entity.ScopeOffline}, usecase.Permissions()...),
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}
