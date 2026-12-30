package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"authelia.com/provider/oauth2"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// ClientNames says what a registered client calls itself.
type ClientNames interface{ ClientName(id string) string }

// OAuthHandler serves sign-in.
type OAuthHandler struct {
	base, resource string
	public         bool
	provider       oauth2.Provider
	owner          usecase.OwnerUsecase
	access         usecase.AccessUsecase
	clients        ClientNames
}

// OAuthHandlerConfig wires an OAuthHandler.
type OAuthHandlerConfig struct {
	BaseURL       string
	Public        bool
	Provider      oauth2.Provider
	OwnerUsecase  usecase.OwnerUsecase
	AccessUsecase usecase.AccessUsecase
	ClientNames   ClientNames
}

// NewOAuthHandler returns the handler.
func NewOAuthHandler(c OAuthHandlerConfig) *OAuthHandler {
	return &OAuthHandler{base: c.BaseURL, resource: c.BaseURL + "/mcp", public: c.Public, provider: c.Provider,
		owner: c.OwnerUsecase, access: c.AccessUsecase, clients: c.ClientNames}
}

// Verify checks an access token for the MCP endpoint.
func (h *OAuthHandler) Verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	use, ar, err := h.provider.IntrospectToken(ctx, token, oauth2.AccessToken, &oauth2.DefaultSession{})
	if err != nil || use != oauth2.AccessToken || !slices.Contains(ar.GetGrantedResource(), h.resource) {
		return nil, auth.ErrInvalidToken
	}
	return &auth.TokenInfo{
		Extra:      map[string]any{"name": h.clients.ClientName(ar.GetClient().GetID())},
		UserID:     ar.GetClient().GetID(),
		Scopes:     h.access.Effective(ar.GetGrantedScopes()),
		Expiration: ar.GetSession().GetExpiresAt(oauth2.AccessToken),
	}, nil
}

// Whoami is a tool that reads no notes.
func Whoami(_ context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	info := req.Extra.TokenInfo
	text := "client " + info.UserID + ", scope " + strings.Join(info.Scopes, " ")
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// ResourceMetadata describes the protected resource.
func (h *OAuthHandler) ResourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"resource": h.resource, "authorization_servers": []string{h.base},
		"scopes_supported": usecase.Permissions(), "bearer_methods_supported": []string{"header"},
	})
}

// ServerMetadata describes the authorization server.
func (h *OAuthHandler) ServerMetadata(w http.ResponseWriter, _ *http.Request) {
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

// RegisterClient is dynamic client registration (RFC 7591) for public clients only.
func (h *OAuthHandler) RegisterClient(w http.ResponseWriter, r *http.Request) {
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

var page = template.Must(template.New("").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Hivestash sign-in</title>
<body style="font-family:sans-serif;max-width:32rem;margin:2rem auto;padding:0 1rem">
<h1>Connect an agent</h1>
{{if .Error}}<p role="alert"><b>{{.Error}}</b></p>{{end}}
<p>Client: <b>{{.Name}}</b><br><small>{{.ID}}</small></p>
<p>Returns to: <b>{{.Redirect}}</b></p>
<p>The name is chosen by the client. Approve only if you started this connection.</p>
<form method="post" action="{{.Action}}">
<p><label><input type="radio" name="grant" value="save"> save: add notes only</label><br>
<label><input type="radio" name="grant" value="capture" checked> capture: add and read</label><br>
<label><input type="radio" name="grant" value="maintain"> maintain: everything</label></p>
{{if .Private}}<p><label><input type="checkbox" name="sensitive" value="yes"> Also show <b>sensitive</b> notes. The agent's model provider will receive them.</label></p>{{end}}
<p><label>Owner password<br><input type="password" name="password" required autocomplete="current-password"></label></p>
<button>Approve</button>
</form>`))

// Authorize shows the consent page and takes the owner's answer.
func (h *OAuthHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	header := w.Header()
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// Take the owner's fields out so the library never stores the password.
	password, choice := r.PostForm.Get("password"), r.PostForm.Get("grant")
	sensitive := r.PostForm.Get("sensitive") == "yes"
	for _, k := range []string{"password", "grant", "sensitive"} {
		r.PostForm.Del(k)
		r.Form.Del(k)
	}
	ctx := r.Context()
	ar, err := h.provider.NewAuthorizeRequest(ctx, r)
	if err != nil {
		logError("authorize", err)
		h.provider.WriteAuthorizeError(ctx, w, ar, err)
		return
	}
	view := struct {
		Error, Name, ID, Redirect, Action string
		Private                           bool
	}{
		Private: !h.public, ID: ar.GetClient().GetID(), Redirect: ar.GetRedirectURI().String(), Action: "/authorize?" + r.URL.RawQuery,
	}
	view.Name = h.clients.ClientName(view.ID)
	if view.Name == "" {
		view.Name = "unnamed client"
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		err := h.owner.Check(password)
		scopes, chosen := h.access.Grant(choice, sensitive, ar.GetRequestedScopes().Has(entity.ScopeOffline))
		switch {
		case errors.Is(err, errorlist.ErrLocked):
			view.Error, status = "Too many failed attempts. Try again later.", http.StatusTooManyRequests
		case err != nil:
			view.Error, status = "Wrong password.", http.StatusUnauthorized
		case !chosen:
			view.Error, status = "Choose a scope.", http.StatusBadRequest
		default:
			for _, scope := range scopes {
				ar.GrantScope(scope)
			}
			ar.GrantResource(h.resource)
			res, err := h.provider.NewAuthorizeResponse(ctx, ar, &oauth2.DefaultSession{Subject: "owner"})
			if err != nil {
				logError("authorize", err)
				h.provider.WriteAuthorizeError(ctx, w, ar, err)
				return
			}
			h.provider.WriteAuthorizeResponse(ctx, w, ar, res)
			return
		}
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	page.Execute(w, view)
}

// Token exchanges codes and refresh tokens.
func (h *OAuthHandler) Token(w http.ResponseWriter, r *http.Request) {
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
func (h *OAuthHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	err := h.provider.NewRevocationRequest(r.Context(), r)
	h.provider.WriteRevocationResponse(r.Context(), w, err)
}

// logError records why a client failed, which the trial needs. It holds no tokens or passwords.
func logError(where string, err error) {
	e := oauth2.ErrorToRFC6749Error(err)
	log.Printf("%s error: %s: %s %s", where, e.ErrorField, e.HintField, e.DebugField)
}
