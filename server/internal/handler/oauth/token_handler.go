package oauth

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"authelia.com/provider/oauth2"
	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// TokenHandler issues, checks and revokes tokens.
type TokenHandler struct {
	resource string
	provider oauth2.Provider
	access   usecase.AccessUsecase
	clients  ClientNames
}

// TokenHandlerConfig wires a TokenHandler.
type TokenHandlerConfig struct {
	BaseURL       string
	Provider      oauth2.Provider
	AccessUsecase usecase.AccessUsecase
	ClientNames   ClientNames
}

// NewTokenHandler returns the handler.
func NewTokenHandler(c TokenHandlerConfig) *TokenHandler {
	return &TokenHandler{resource: c.BaseURL + "/mcp", provider: c.Provider, access: c.AccessUsecase, clients: c.ClientNames}
}

func withName(extra map[string]any, name string) map[string]any {
	extra["name"] = name
	return extra
}

// Verify checks an access token or a key for the MCP endpoint.
func (h *TokenHandler) Verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	if strings.HasPrefix(token, usecase.KeyPrefix) {
		a, ok := h.access.Key(token)
		if !ok {
			return nil, auth.ErrInvalidToken
		}
		// A key is checked on every request, so this only has to outlast the request.
		return &auth.TokenInfo{Extra: withName(entity.SessionAssets(a.Assets), a.Name), UserID: a.ClientID, Scopes: a.Scopes,
			Expiration: time.Now().Add(time.Minute)}, nil
	}
	use, ar, err := h.provider.IntrospectToken(ctx, token, oauth2.AccessToken, &oauth2.DefaultSession{})
	if err != nil || use != oauth2.AccessToken || !slices.Contains(ar.GetGrantedResource(), h.resource) {
		return nil, auth.ErrInvalidToken
	}
	var assets []string // a sign-in from before there were assets holds none
	if s, ok := ar.GetSession().(*oauth2.DefaultSession); ok && s != nil {
		assets = entity.AssetsIn(s.Extra)
	}
	return &auth.TokenInfo{
		Extra:      withName(entity.SessionAssets(assets), h.clients.ClientName(ar.GetClient().GetID())),
		UserID:     ar.GetClient().GetID(),
		Scopes:     h.access.Effective(ar.GetGrantedScopes()),
		Expiration: ar.GetSession().GetExpiresAt(oauth2.AccessToken),
	}, nil
}

// Token exchanges codes and refresh tokens.
func (h *TokenHandler) Token(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ar, err := h.provider.NewAccessRequest(ctx, r, &oauth2.DefaultSession{})
	if err == nil {
		var res oauth2.AccessResponder
		if res, err = h.provider.NewAccessResponse(ctx, ar); err == nil {
			h.provider.WriteAccessResponse(ctx, w, ar, res)
			return
		}
	}
	logError("token", err)
	h.provider.WriteAccessError(ctx, w, ar, err)
}

// Revoke ends a token.
func (h *TokenHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	err := h.provider.NewRevocationRequest(r.Context(), r)
	h.provider.WriteRevocationResponse(r.Context(), w, err)
}
