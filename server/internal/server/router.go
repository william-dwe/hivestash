// Package server wires the layers together and runs them.
package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"path/filepath"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/handler/adminpanel"
	"github.com/william-dwe/hivestash/server/internal/handler/mcptool"
	"github.com/william-dwe/hivestash/server/internal/handler/oauth"
	"github.com/william-dwe/hivestash/server/internal/handler/socket"
	"github.com/william-dwe/hivestash/server/internal/middleware"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
	"github.com/william-dwe/hivestash/server/internal/vault"
	"github.com/william-dwe/hivestash/templates"
)

// Config configures one address: sign-in in front of the MCP endpoint.
type Config struct {
	BaseURL      string // such as https://hivestash.example.com
	Password     string // owner password; only its hash is kept
	PasswordHash string // from hash-password; used instead of Password
	Database     string // SQLite file for sign-in records; empty keeps them in memory
	Public       bool   // reachable from the internet: no sensitive notes, rate limited

	// Dashboard holds the panel's sessions, which approve a client without the password.
	// Nil, or a public address, always asks for the password.
	Dashboard usecase.SessionUsecase

	// Tickets ties the two steps of the consent page together. Nil makes the usual store.
	Tickets usecase.TicketUsecase

	// An optional client ID created by hand.
	ClientID, ClientRedirect string

	// Tools adds the knowledge base tools. Nil adds none.
	Tools func(*mcp.Server)
	// NoteLimit is the most bytes one note may hold. Nil leaves requests to the library's limit.
	NoteLimit func() (int64, error)

	// Assets says which assets a sign-in may be approved for. Nil knows none.
	Assets func() []string

	// MetadataClient fetches client ID metadata documents. Nil means the guarded client,
	// which refuses private and other special-use addresses. Tests replace it.
	MetadataClient *retryablehttp.Client
}

// approvedSkills is the owner's list, in the state folder of serve.
const approvedSkills = "approved-skills.json"

// proposedSkills is the folder beside it for the proposals that wait for the owner.
const proposedSkills = "skill-proposals"

// Tools wires the knowledge base tools for the hivestash-db in dir, saving notes
// through the committer on socket. Failures to save go to alertURL, if set.
func Tools(dir, socket, alertURL, approvals string) func(*mcp.Server) {
	proposals := "" // beside the owner's list, where only serve writes
	if approvals != "" {
		proposals = filepath.Join(filepath.Dir(approvals), proposedSkills)
	}
	reader := repository.NewHivestashDBReader(dir)
	proposer := mcptool.NewProposalHandler(usecase.NewSkillProposalUsecase(repository.NewSkillProposalRepository(proposals), reader))
	documents := mcptool.NewDocumentHandler(usecase.NewKnowledgeUsecase(usecase.KnowledgeUsecaseConfig{
		HivestashDBReader:     reader,
		SearchIndexRepository: repository.NewSearchIndexRepository(),
		Rules:                 templates.Agents,
		EarlierRules:          templates.EarlierAgents,
		SkillApprovals:        repository.NewSkillApprovalRepository(approvals),
	}))
	submissions := mcptool.NewSubmissionHandler(usecase.NewCaptureUsecase(client.NewCommitterClient(socket),
		client.NewAlertClient(alertURL), reader))
	return func(s *mcp.Server) {
		documents.Register(s)
		submissions.Register(s)
		proposer.Register(s)
	}
}

// assetList makes a usecase.AssetList of a function.
type assetList func() []string

func (f assetList) Assets() []string {
	if f == nil {
		return nil
	}
	return f()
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
	access := usecase.NewAccessUsecase(sessions, c.Public, assetList(c.Assets))
	if c.ClientID != "" {
		if err := access.Register(c.ClientID, "manual client", []string{c.ClientRedirect}); err != nil {
			return nil, err
		}
	}
	if c.Tickets == nil {
		c.Tickets = usecase.NewConsentTickets()
	}
	metadata := oauth.NewMetadataHandler(c.BaseURL)
	agents := oauth.NewAgentHandler(access)
	consent := oauth.NewConsentHandler(oauth.ConsentHandlerConfig{BaseURL: c.BaseURL, Public: c.Public, Provider: provider,
		OwnerUsecase: owner, AccessUsecase: access, ClientNames: sessions, Dashboard: c.Dashboard, Tickets: c.Tickets})
	tokens := oauth.NewTokenHandler(oauth.TokenHandlerConfig{BaseURL: c.BaseURL, Provider: provider,
		AccessUsecase: access, ClientNames: sessions})

	mux := http.NewServeMux()
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		mux.HandleFunc("GET "+p, metadata.ResourceMetadata)
	}
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", metadata.ServerMetadata)
	mux.HandleFunc("POST /register", agents.Register)
	mux.HandleFunc("/authorize", consent.Authorize)
	mux.HandleFunc("POST /token", tokens.Token)
	mux.HandleFunc("POST /revoke", tokens.Revoke)

	tools := mcp.NewServer(&mcp.Implementation{Name: "hivestash", Version: "0.1.0"}, nil)
	if c.Tools != nil {
		c.Tools(tools)
	}
	options := &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true}
	if c.NoteLimit != nil {
		options.MaxRequestBodyBytes = -1 // NoteSized limits it instead
	}
	// The localhost check would refuse requests from the HTTPS proxy; every request needs a token.
	var mcpHandler http.Handler = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return tools }, options)
	if c.NoteLimit != nil {
		mcpHandler = middleware.NoteSized(mcpHandler, func() (int64, int64, error) {
			note, err := c.NoteLimit()
			// A skill proposal is the other large request.
			return note, max(entity.RequestBytes(note), entity.RequestBytes(vault.MaxSkillBytes)), err
		})
	}
	mux.Handle("/mcp", auth.RequireBearerToken(tokens.Verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: c.BaseURL + "/.well-known/oauth-protected-resource/mcp",
	})(mcpHandler))
	if c.Public {
		return middleware.Logged(middleware.Limited(mux, 5, 30)), nil
	}
	return middleware.Logged(mux), nil
}

// NewCommitterRouter builds the committer's handler for an open hivestash-db.
func NewCommitterRouter(notes repository.HivestashDBWriter, push bool, alertURL string) http.Handler {
	// Finish what a crash cut off. If that fails now, the next save tries again before writing.
	if err := notes.Recover(context.Background()); err != nil {
		log.Print(err)
	}
	h := socket.NewCommitHandler(usecase.NewCommitUsecase(usecase.CommitUsecaseConfig{
		HivestashDBWriter: notes,
		AlertClient:       client.NewAlertClient(alertURL),
		Push:              push,
	}))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /capture", h.Save)
	mux.HandleFunc("POST /verify", h.Verify)
	mux.HandleFunc("POST /skill", h.Skill)
	mux.HandleFunc("POST /assign", h.Assign)
	return mux
}

// AdminPanelConfig configures the API the web app uses.
type AdminPanelConfig struct {
	Dir, Database          string // the hivestash-db and the private address's sign-in records
	Password, PasswordHash string
	URL                    string                 // the private address agents connect to
	Socket                 string                 // the committer's socket
	Approvals              string                 // the owner's list of approved skills
	Sessions               usecase.SessionUsecase // shared with the private address; nil keeps them to the panel
}

// NewAdminPanelRouter builds the panel API.
func NewAdminPanelRouter(c AdminPanelConfig) (http.Handler, error) {
	owner, err := usecase.NewOwnerUsecase(c.Password, c.PasswordHash)
	if err != nil {
		return nil, err
	}
	reader := repository.NewHivestashDBReader(c.Dir)
	approvals := repository.NewSkillApprovalRepository(c.Approvals)
	proposals := ""
	if c.Approvals != "" {
		proposals = filepath.Join(filepath.Dir(c.Approvals), proposedSkills)
	}
	skills := adminpanel.NewSkillHandler(usecase.NewSkillPanelUsecase(usecase.SkillPanelUsecaseConfig{
		HivestashDBReader:       reader,
		SearchIndexRepository:   repository.NewSearchIndexRepository(),
		SkillApprovalRepository: approvals,
		SkillProposalRepository: repository.NewSkillProposalRepository(proposals),
		CommitterClient:         client.NewCommitterClient(c.Socket),
	}))
	assets := adminpanel.NewAssetHandler(usecase.NewAssetPanelUsecase(usecase.AssetPanelUsecaseConfig{
		HivestashDBReader:       reader,
		SkillApprovalRepository: approvals,
		AgentRepository:         repository.NewAgentRepository(c.Database),
		CommitterClient:         client.NewCommitterClient(c.Socket),
	}))
	panel := usecase.NewAdminPanelUsecase(usecase.AdminPanelUsecaseConfig{
		SkillApprovalRepository: approvals,
		OwnerUsecase:            owner,
		HivestashDBReader:       reader,
		SearchIndexRepository:   repository.NewSearchIndexRepository(),
		AgentRepository:         repository.NewAgentRepository(c.Database),
		CommitterClient:         client.NewCommitterClient(c.Socket),
		Sessions:                c.Sessions,
	})
	sessions := adminpanel.NewSessionHandler(panel)
	documents := adminpanel.NewDocumentHandler(panel)
	agents := adminpanel.NewAgentHandler(panel)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", sessions.Login)
	mux.HandleFunc("POST /logout", sessions.SignedIn(sessions.Logout))
	mux.HandleFunc("GET /pages", sessions.SignedIn(documents.Pages))
	mux.HandleFunc("GET /page", sessions.SignedIn(documents.Page))
	mux.HandleFunc("GET /agents", sessions.SignedIn(agents.Agents))
	mux.HandleFunc("POST /revoke", sessions.SignedIn(agents.Revoke))
	mux.HandleFunc("POST /verify", sessions.SignedIn(documents.Verify))
	mux.HandleFunc("POST /keys", sessions.SignedIn(agents.CreateKey))
	mux.HandleFunc("POST /permission", sessions.SignedIn(agents.SetPermission))
	mux.HandleFunc("GET /skills", sessions.SignedIn(skills.Skills))
	mux.HandleFunc("GET /skill", sessions.SignedIn(skills.Review))
	mux.HandleFunc("POST /skill/approve", sessions.SignedIn(skills.Approve))
	mux.HandleFunc("POST /skill/reject", sessions.SignedIn(skills.Reject))
	mux.HandleFunc("POST /skill/remove", sessions.SignedIn(skills.Remove))
	mux.HandleFunc("GET /assets", sessions.SignedIn(assets.Assets))
	mux.HandleFunc("GET /unassigned", sessions.SignedIn(assets.Unassigned))
	mux.HandleFunc("GET /move", sessions.SignedIn(assets.Movable))
	mux.HandleFunc("POST /assign", sessions.SignedIn(assets.Assign))
	mux.HandleFunc("GET /endpoint", sessions.SignedIn(agents.Endpoint(c.URL)))
	return mux, nil
}
