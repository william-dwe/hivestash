// Package server wires the layers together and runs them.
package server

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/handler"
	"github.com/william-dwe/hivestash/server/internal/middleware"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
	"github.com/william-dwe/hivestash/templates"
)

// Config configures one address: sign-in in front of the MCP endpoint.
type Config struct {
	BaseURL      string // such as https://hivestash.example.com
	Password     string // owner password; only its hash is kept
	PasswordHash string // from hash-password; used instead of Password
	Database     string // SQLite file for sign-in records; empty keeps them in memory
	Public       bool   // reachable from the internet: no sensitive notes, rate limited

	// An optional client ID created by hand.
	ClientID, ClientRedirect string

	// Tools adds the knowledge base tools. Nil adds only whoami, as in the trial.
	Tools func(*mcp.Server)

	// MetadataClient fetches client ID metadata documents. Nil means the guarded client,
	// which refuses private and other special-use addresses. Tests replace it.
	MetadataClient *retryablehttp.Client
}

// Tools wires the knowledge base tools for the hivestash-db in dir, saving notes
// through the committer on socket.
func Tools(dir, socket string) func(*mcp.Server) {
	return handler.NewMCPHandler(handler.MCPHandlerConfig{
		KnowledgeUsecase: usecase.NewKnowledgeUsecase(usecase.KnowledgeUsecaseConfig{
			KnowledgeRepository: repository.NewKnowledgeRepository(dir),
			SearchRepository:    repository.NewSearchRepository(),
			Rules:               templates.Agents,
		}),
		CaptureUsecase: usecase.NewCaptureUsecase(repository.NewCommitterRepository(socket)),
	}).Register
}

// NewRouter builds the handler for one address.
func NewRouter(c Config) (http.Handler, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" {
		return nil, errors.New("base URL must look like https://host[:port]")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && usecase.IsLoopback(u.Hostname())) {
		return nil, errors.New("base URL must use https (http only on loopback)")
	}
	if c.Public && u.Scheme != "https" {
		return nil, errors.New("public mode needs https")
	}
	owner, err := usecase.NewOwnerUsecase(c.Password, c.PasswordHash)
	if err != nil {
		return nil, err
	}
	sessions, err := repository.OpenSessionRepository(c.Database)
	if err != nil {
		return nil, err
	}
	secret, err := sessions.Secret()
	if err != nil {
		return nil, err
	}
	provider, err := newProvider(c, sessions, secret)
	if err != nil {
		return nil, err
	}
	access := usecase.NewAccessUsecase(sessions, c.Public)
	if c.ClientID != "" {
		if err := access.Register(c.ClientID, "manual client", []string{c.ClientRedirect}); err != nil {
			return nil, err
		}
	}
	h := handler.NewOAuthHandler(handler.OAuthHandlerConfig{BaseURL: c.BaseURL, Public: c.Public, Provider: provider,
		OwnerUsecase: owner, AccessUsecase: access, ClientNames: sessions})

	mux := http.NewServeMux()
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		mux.HandleFunc("GET "+p, h.ResourceMetadata)
	}
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.ServerMetadata)
	mux.HandleFunc("POST /register", h.RegisterClient)
	mux.HandleFunc("/authorize", h.Authorize)
	mux.HandleFunc("POST /token", h.Token)
	mux.HandleFunc("POST /revoke", h.Revoke)

	tools := mcp.NewServer(&mcp.Implementation{Name: "hivestash", Version: "0.1.0"}, nil)
	mcp.AddTool(tools, &mcp.Tool{Name: "whoami", Description: "Say which client and scope this sign-in has. Reads no notes."}, handler.Whoami)
	if c.Tools != nil {
		c.Tools(tools)
	}
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return tools },
		// The localhost check would refuse requests from the HTTPS proxy; every request needs a token.
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})
	mux.Handle("/mcp", auth.RequireBearerToken(h.Verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: c.BaseURL + "/.well-known/oauth-protected-resource/mcp",
	})(mcpHandler))
	if c.Public {
		return middleware.Logged(middleware.Limited(mux, 5, 30)), nil
	}
	return middleware.Logged(mux), nil
}

// NewCommitterRouter builds the committer's handler for the clone in dir.
func NewCommitterRouter(dir string, push bool, alertURL string) http.Handler {
	h := handler.NewCommitterHandler(usecase.NewCommitUsecase(usecase.CommitUsecaseConfig{
		NoteRepository:  repository.NewNoteRepository(dir),
		AlertRepository: repository.NewAlertRepository(alertURL),
		Push:            push,
	}))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /capture", h.Save)
	return mux
}

// PanelConfig configures the API the web app uses.
type PanelConfig struct {
	Dir, Database          string // the hivestash-db and the private address's sign-in records
	Password, PasswordHash string
}

// NewPanelRouter builds the panel API.
func NewPanelRouter(c PanelConfig) (http.Handler, error) {
	owner, err := usecase.NewOwnerUsecase(c.Password, c.PasswordHash)
	if err != nil {
		return nil, err
	}
	h := handler.NewPanelHandler(usecase.NewPanelUsecase(usecase.PanelUsecaseConfig{
		OwnerUsecase:        owner,
		KnowledgeRepository: repository.NewKnowledgeRepository(c.Dir),
		SearchRepository:    repository.NewSearchRepository(),
		AgentRepository:     repository.NewAgentRepository(c.Database),
	}))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", h.Login)
	mux.HandleFunc("POST /logout", h.SignedIn(h.Logout))
	mux.HandleFunc("GET /pages", h.SignedIn(h.Pages))
	mux.HandleFunc("GET /page", h.SignedIn(h.Page))
	mux.HandleFunc("GET /agents", h.SignedIn(h.Agents))
	mux.HandleFunc("POST /revoke", h.SignedIn(h.Revoke))
	return mux, nil
}
