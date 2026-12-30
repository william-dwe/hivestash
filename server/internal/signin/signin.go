// Package signin is the phase 2 sign-in trial: Hivestash's own OAuth 2.1 login in
// front of an MCP endpoint with one harmless tool. It reads no notes and keeps
// everything in memory, so a restart signs every agent out.
package signin

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/compose"
	"authelia.com/provider/oauth2/handler/cimd"
	"authelia.com/provider/oauth2/handler/rfc7591"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxClients  = 100
	maxFailures = 5
	lockout     = 15 * time.Minute
	iterations  = 600_000
)

var (
	// permissions are what the owner picks from; offline_access only asks for a refresh token.
	permissions = []string{"save", "capture", "maintain"}
	allScopes   = append([]string{"offline_access"}, permissions...)
	// clientScopes adds "sensitive", which is never advertised: only the owner's tick grants it.
	clientScopes = append([]string{"sensitive"}, allScopes...)
)

// Config configures the trial server.
type Config struct {
	BaseURL  string // public address, such as https://hivestash.example.com
	Password string // owner password; only its hash is kept

	// An optional client ID created by hand.
	ClientID, ClientRedirect string

	PasswordHash string // from HashPassword; used instead of Password
	Database     string // SQLite file for sign-in records; empty keeps them in memory
	Public       bool   // reachable from the internet: no sensitive notes, rate limited

	// Tools adds the MCP tools. Nil adds only whoami, as in the trial.
	Tools func(*mcp.Server)

	// MetadataClient fetches client ID metadata documents. Nil means the guarded client,
	// which refuses private and other special-use addresses. Tests replace it.
	MetadataClient *retryablehttp.Client
}

// documentScopes lets every metadata document client ask for any scope. Such documents
// rarely list scopes, and the owner picks what is actually granted.
type documentScopes struct{}

func (documentScopes) FilterClientRegistrationMetadata(_ context.Context, _ oauth2.Client, m *oauth2.ClientRegistrationMetadata) error {
	m.Scope = strings.Join(clientScopes, " ")
	return nil
}

// localhostAsLoopback checks a metadata document with http://localhost redirects read as
// http://127.0.0.1. The library's validator refuses the name, but Claude Code's document
// lists it and the library's redirect matching already accepts it.
type localhostAsLoopback struct {
	next oauth2.ClientRegistrationValidator
}

func (v localhostAsLoopback) ValidateClientRegistrationMetadata(ctx context.Context, c oauth2.Client, m *oauth2.ClientRegistrationMetadata) error {
	checked := *m
	checked.RedirectURIs = slices.Clone(m.RedirectURIs)
	for i, raw := range checked.RedirectURIs {
		if u, err := url.Parse(raw); err == nil && u.Scheme == "http" && u.Hostname() == "localhost" {
			u.Host = strings.Replace(u.Host, "localhost", "127.0.0.1", 1)
			checked.RedirectURIs[i] = u.String()
		}
	}
	return v.next.ValidateClientRegistrationMetadata(ctx, c, &checked)
}

type server struct {
	base, resource string
	provider       oauth2.Provider
	store          *journal
	public         bool
	salt, hash     []byte

	mu       sync.Mutex
	names    map[string]string // registered client names
	failures []time.Time
}

// New returns the trial server's handler.
func New(c Config) (http.Handler, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" {
		return nil, errors.New("base URL must look like https://host[:port]")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, errors.New("base URL must use https (http only on loopback)")
	}
	if c.Public && u.Scheme != "https" {
		return nil, errors.New("public mode needs https")
	}
	s := &server{base: c.BaseURL, resource: c.BaseURL + "/mcp", public: c.Public, names: map[string]string{}}
	if c.PasswordHash == "" {
		if c.PasswordHash, err = HashPassword(c.Password); err != nil {
			return nil, err
		}
	}
	if s.salt, s.hash, err = parseHash(c.PasswordHash); err != nil {
		return nil, err
	}
	if s.store, err = openJournal(c.Database, s.names); err != nil {
		return nil, err
	}
	secret, err := s.store.secret()
	if err != nil {
		return nil, err
	}

	config := &oauth2.Config{
		Issuer:                s.base,
		GlobalSecret:          secret,
		AccessTokenLifespan:   time.Hour,
		RefreshTokenLifespan:  30 * 24 * time.Hour,
		AuthorizeCodeLifespan: 5 * time.Minute,
		RefreshTokenScopes:    []string{}, // every grant gets a refresh token
		ScopeStrategy:         oauth2.ExactScopeStrategy,
		// This server has one resource, so every client may ask for it and nothing else.
		ResourceStrategy: func(_, requested []string) error {
			for _, r := range requested {
				if r != s.resource {
					return oauth2.ErrInvalidTarget.WithHintf("The only resource here is %s.", s.resource)
				}
			}
			return nil
		},
	}
	compose.ApplyOAuth21Profile(config)
	fetch := c.MetadataClient
	if fetch == nil {
		fetch = oauth2.NewSpecialUseAddressGuardedHTTPClient()
	}
	resolver, err := cimd.NewResolver(cimd.Config{
		Storage:                  s.store,
		HTTPClient:               fetch,
		ValidatorConfig:          config,
		Scopes:                   clientScopes,
		TokenEndpointAuthMethods: []string{"none"},
		Filter:                   documentScopes{},
		Validators:               []oauth2.ClientRegistrationValidator{localhostAsLoopback{rfc7591.NewLocalMetadataDocumentValidator(config)}},
	})
	if err != nil {
		return nil, err
	}
	config.ClientIDMetadataDocumentResolver = resolver
	s.provider = compose.Compose(config, s.store, compose.NewOAuth2HMACStrategy(config),
		compose.OAuth2AuthorizeExplicitFactory,
		compose.OAuth2RefreshTokenGrantFactory,
		compose.OAuth2PKCEFactory,
		compose.OAuth2TokenIntrospectionFactory,
		compose.OAuth2TokenRevocationFactory,
	)
	if c.ClientID != "" {
		if err := s.addClient(c.ClientID, "manual client", []string{c.ClientRedirect}); err != nil {
			return nil, err
		}
	}
	return s.routes(c.Tools), nil
}

func (s *server) routes(register func(*mcp.Server)) http.Handler {
	mux := http.NewServeMux()
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		mux.HandleFunc("GET "+p, s.resourceMetadata)
	}
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.serverMetadata)
	mux.HandleFunc("POST /register", s.register)
	mux.HandleFunc("/authorize", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("POST /revoke", s.revoke)

	tools := mcp.NewServer(&mcp.Implementation{Name: "hivestash-signin-trial", Version: "0.1.0"}, nil)
	mcp.AddTool(tools, &mcp.Tool{Name: "whoami", Description: "Say which client and scope this sign-in has. Reads no notes."}, whoami)
	if register != nil {
		register(tools)
	}
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return tools },
		// The localhost check would refuse requests from the HTTPS proxy; every request needs a token.
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})
	mux.Handle("/mcp", auth.RequireBearerToken(s.verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: s.base + "/.well-known/oauth-protected-resource/mcp",
	})(handler))
	if s.public {
		return logged(limited(mux, 5, 30))
	}
	return logged(mux)
}

func whoami(_ context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	info := req.Extra.TokenInfo
	text := "client " + info.UserID + ", scope " + strings.Join(info.Scopes, " ")
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

func (s *server) verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	use, ar, err := s.provider.IntrospectToken(ctx, token, oauth2.AccessToken, &oauth2.DefaultSession{})
	if err != nil || use != oauth2.AccessToken || !slices.Contains(ar.GetGrantedResource(), s.resource) {
		return nil, auth.ErrInvalidToken
	}
	scopes := slices.Clone([]string(ar.GetGrantedScopes()))
	if s.public { // whatever was granted, public connections get neither
		scopes = slices.DeleteFunc(scopes, func(v string) bool { return v == "sensitive" })
		for i := range scopes {
			if scopes[i] == "maintain" {
				scopes[i] = "capture"
			}
		}
	}
	s.mu.Lock()
	name := s.names[ar.GetClient().GetID()]
	s.mu.Unlock()
	return &auth.TokenInfo{
		Extra:      map[string]any{"name": name},
		UserID:     ar.GetClient().GetID(),
		Scopes:     scopes,
		Expiration: ar.GetSession().GetExpiresAt(oauth2.AccessToken),
	}, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *server) resourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"resource": s.resource, "authorization_servers": []string{s.base},
		"scopes_supported": permissions, "bearer_methods_supported": []string{"header"},
	})
}

func (s *server) serverMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"issuer":                                         s.base,
		"authorization_endpoint":                         s.base + "/authorize",
		"token_endpoint":                                 s.base + "/token",
		"registration_endpoint":                          s.base + "/register",
		"revocation_endpoint":                            s.base + "/revoke",
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"scopes_supported":                               allScopes,
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// addClient stores a public client. Redirects must be HTTPS, or HTTP on loopback.
func (s *server) addClient(id, name string, redirects []string) error {
	if len(redirects) == 0 || len(redirects) > 10 {
		return errors.New("give between 1 and 10 redirect URIs")
	}
	for _, r := range redirects {
		u, err := url.Parse(r)
		if err != nil || u.Fragment != "" || u.User != nil || u.Host == "" ||
			u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
			return errors.New("redirect URIs must be https, or http on loopback")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.names) >= maxClients {
		return errors.New("too many registered clients")
	}
	s.names[id] = name
	return s.store.saveClient(id, name, redirects)
}

// register is dynamic client registration (RFC 7591) for public clients only.
func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name      string   `json:"client_name"`
		Redirects []string `json:"redirect_uris"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in)
	id := strings.ToLower(rand.Text())
	if err == nil {
		err = s.addClient(id, in.Name, in.Redirects)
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

// checkPassword counts failures and locks sign-in after too many.
func (s *server) checkPassword(password string) (ok, locked bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures = slices.DeleteFunc(s.failures, func(t time.Time) bool { return time.Since(t) > lockout })
	if len(s.failures) >= maxFailures {
		return false, true
	}
	got, err := pbkdf2.Key(sha256.New, password, s.salt, iterations, 32)
	if err != nil || subtle.ConstantTimeCompare(got, s.hash) != 1 {
		s.failures = append(s.failures, time.Now())
		return false, false
	}
	return true, false
}

func (s *server) authorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// Take the owner's fields out so the library never stores the password.
	password, grant := r.PostForm.Get("password"), r.PostForm.Get("grant")
	sensitive := r.PostForm.Get("sensitive") == "yes" && !s.public
	for _, k := range []string{"password", "grant", "sensitive"} {
		r.PostForm.Del(k)
		r.Form.Del(k)
	}
	ctx := r.Context()
	ar, err := s.provider.NewAuthorizeRequest(ctx, r)
	if err != nil {
		logError("authorize", err)
		s.provider.WriteAuthorizeError(ctx, w, ar, err)
		return
	}
	view := struct {
		Error, Name, ID, Redirect, Action string
		Private                           bool
	}{
		Private: !s.public, ID: ar.GetClient().GetID(), Redirect: ar.GetRedirectURI().String(), Action: "/authorize?" + r.URL.RawQuery,
	}
	s.mu.Lock()
	view.Name = s.names[view.ID]
	s.mu.Unlock()
	if view.Name == "" {
		view.Name = "unnamed client"
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		switch ok, locked := s.checkPassword(password); {
		case locked:
			view.Error, status = "Too many failed attempts. Try again later.", http.StatusTooManyRequests
		case !ok:
			view.Error, status = "Wrong password.", http.StatusUnauthorized
		case !slices.Contains(permissions, grant):
			view.Error, status = "Choose a scope.", http.StatusBadRequest
		default:
			ar.GrantScope(grant)
			if sensitive {
				ar.GrantScope("sensitive")
			}
			if ar.GetRequestedScopes().Has("offline_access") {
				ar.GrantScope("offline_access")
			}
			ar.GrantResource(s.resource)
			res, err := s.provider.NewAuthorizeResponse(ctx, ar, &oauth2.DefaultSession{Subject: "owner"})
			if err != nil {
				logError("authorize", err)
				s.provider.WriteAuthorizeError(ctx, w, ar, err)
				return
			}
			s.provider.WriteAuthorizeResponse(ctx, w, ar, res)
			return
		}
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	page.Execute(w, view)
}

func (s *server) token(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ar, err := s.provider.NewAccessRequest(ctx, r, &oauth2.DefaultSession{})
	if err == nil {
		var res oauth2.AccessResponder
		if res, err = s.provider.NewAccessResponse(ctx, ar); err == nil {
			s.provider.WriteAccessResponse(ctx, w, ar, res)
			return
		}
	}
	logError("token", err)
	s.provider.WriteAccessError(ctx, w, ar, err)
}

func (s *server) revoke(w http.ResponseWriter, r *http.Request) {
	err := s.provider.NewRevocationRequest(r.Context(), r)
	s.provider.WriteRevocationResponse(r.Context(), w, err)
}

// logError records why a client failed, which the trial needs. It holds no tokens or passwords.
func logError(where string, err error) {
	e := oauth2.ErrorToRFC6749Error(err)
	log.Printf("%s error: %s: %s %s", where, e.ErrorField, e.HintField, e.DebugField)
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// logged records method, path and status. Never the query, which can carry codes.
func logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{w, 200}
		next.ServeHTTP(rec, r)
		log.Printf("%s %q %d %q", r.Method, r.URL.Path, rec.status, r.UserAgent())
	})
}
