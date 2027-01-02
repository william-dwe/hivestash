package oauth

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"slices"

	"authelia.com/provider/oauth2"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// ConsentHandler shows the owner who is asking and records the answer, in two steps: first the
// owner proves who they are, then they choose what the agent may do. Nothing before the second
// step names an asset.
type ConsentHandler struct {
	origin   string
	resource string
	public   bool
	provider oauth2.Provider
	owner    usecase.OwnerUsecase
	access   usecase.AccessUsecase
	clients  ClientNames

	dashboard DashboardSessions
	tickets   usecase.TicketUsecase
}

// ConsentHandlerConfig wires a ConsentHandler.
type ConsentHandlerConfig struct {
	BaseURL       string
	Public        bool
	Provider      oauth2.Provider
	OwnerUsecase  usecase.OwnerUsecase
	AccessUsecase usecase.AccessUsecase
	ClientNames   ClientNames
	// Dashboard lets a signed-in owner approve an app on their own computer without the
	// password. Nil, or Public, always asks for it.
	Dashboard DashboardSessions
	Tickets   usecase.TicketUsecase
}

// NewConsentHandler returns the handler.
func NewConsentHandler(c ConsentHandlerConfig) *ConsentHandler {
	if c.Public {
		c.Dashboard = nil
	}
	return &ConsentHandler{origin: c.BaseURL, resource: c.BaseURL + "/mcp", public: c.Public, provider: c.Provider,
		owner: c.OwnerUsecase, access: c.AccessUsecase, clients: c.ClientNames, dashboard: c.Dashboard, tickets: c.Tickets}
}

// The page's one script, for the second step only.
//
//go:embed consent.js
var script string

const passwordPolicy = "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'"

// choicePolicy allows that script by its hash, and no other.
var choicePolicy = func() string {
	sum := sha256.Sum256([]byte(script))
	return passwordPolicy + "; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

var page = template.Must(template.New("").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Hivestash sign-in</title>
<style>
:root{color-scheme:light dark;--bg:#fdfaf6;--card:#fff;--line:rgba(15,23,42,.12);--text:#0a0a0a;--sub:#4b5563;--bad:#b91c1c;--off:#f6f6f6;--on:#fff8e3;--focus:#9a6700}
@media (prefers-color-scheme:dark){:root{--bg:#1a1a1a;--card:#262626;--line:rgba(255,255,255,.14);--text:#ededed;--sub:#b4bac4;--bad:#f87171;--off:#2e2e2e;--on:#3d3420;--focus:#f5c542}}
body{margin:0;padding:8vh 1rem;background:var(--bg);color:var(--text);font:14px/1.45 -apple-system,BlinkMacSystemFont,'SF Pro Text',Inter,system-ui,sans-serif;overflow-wrap:anywhere}
main{max-width:26rem;margin:0 auto;padding:1.5rem;background:var(--card);border:1px solid var(--line);border-radius:18px}
h1{font-size:1.4rem;margin:0 0 1rem}small,.sub{color:var(--sub)}
hr{margin:1.5rem 0;border:0;border-top:1px solid var(--line)}[hidden]{display:none!important}
fieldset{min-width:0;margin:0 0 1.25rem;padding:0;border:0}legend{padding:0;font-size:15px;font-weight:600}fieldset>p{margin:0 0 .85rem}
.cards{display:grid;grid-template-columns:1fr 1fr;gap:.6rem}
label.card,label.check{display:flex;align-items:flex-start;gap:.65rem;cursor:pointer}
label b,label span span{display:block}
.card{padding:.75rem;border:2px solid var(--line);border-radius:14px;background:var(--off)}
.card:has(input:checked){border-color:#f5b301;background:var(--on)}
.check{padding:.3rem calc(.75rem + 2px)}
[type=checkbox]{flex:none;width:16px;height:16px;margin:.15rem 0 0;accent-color:#f5b301}
input[type=password]{box-sizing:border-box;width:100%;height:2.5rem;margin-top:.3rem;padding:0 1rem;border:1px solid var(--line);border-radius:14px;background:rgba(127,127,127,.08);color:inherit;font:inherit}
main>form>button{width:100%;height:36px;margin-top:.5rem;border:0;border-radius:99px;background:#f5b301;color:#231900;font:inherit;font-weight:600;cursor:pointer}
input:focus-visible,button:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
.combo{position:relative}
.field{display:flex;flex-wrap:wrap;gap:.35rem;align-items:center;padding:.45rem .6rem;border:1px solid var(--line);border-radius:14px;background:rgba(127,127,127,.08)}
.field:focus-within{outline:2px solid var(--focus);outline-offset:1px}
.field input{flex:1;min-width:7rem;height:1.75rem;padding:0 .25rem;border:0;outline:0;background:none;color:inherit;font:inherit}
.chip{display:inline-flex;align-items:center;padding-left:.65rem;border-radius:99px;background:var(--on);font-size:13px;font-weight:500}
.chip button{width:1.75rem;height:1.75rem;padding:0;border:0;border-radius:99px;background:none;color:inherit;font:inherit;font-size:16px;cursor:pointer}
.options{position:absolute;z-index:1;left:0;right:0;max-height:13rem;overflow:auto;margin:.3rem 0 0;padding:.3rem;border:1px solid var(--line);border-radius:14px;background:var(--card);box-shadow:0 10px 30px -12px rgba(15,23,42,.45);list-style:none}
p.options{padding:.6rem .9rem}
.options li{display:flex;justify-content:space-between;gap:.5rem;padding:.5rem .6rem;border-radius:9px;cursor:pointer}
.options li:hover{background:var(--off)}.options li.active{background:var(--on);outline:2px solid var(--focus);outline-offset:-2px}
.options [aria-selected=true]::after{content:"\2713" / "";font-weight:600}
[role=alert]{color:var(--bad)}
@media (max-width:30rem){.cards{grid-template-columns:1fr}}
@media (max-width:30rem){.field input{font-size:16px}}
</style>
<main>
<small>Step {{if .Ticket}}2{{else}}1{{end}} of 2</small>
<h1>{{if .Ticket}}Allow {{.Name}}?{{else}}Sign in to Hivestash{{end}}</h1>
{{if .Error}}<p role="alert"><b>{{.Error}}</b></p>{{end}}
<p>Client: <b>{{.Name}}</b><br><small>{{.ID}}</small></p>
<p>Returns to: <b>{{.Redirect}}</b></p>
<p>The name is chosen by the client. Approve only if you started this connection.</p>
<form method="post" action="{{.Action}}">
<hr>
{{if .Ticket}}<input type="hidden" name="ticket" value="{{.Ticket}}">
<fieldset>
<legend>Roles</legend>
<p class="sub">What the agent may do. Choose at least one.</p>
<div class="cards">
<label class="card"><input type="checkbox" name="role" value="reader"{{if .Reader}} checked{{end}}><span><b>Reader</b><span class="sub">Search and read</span></span></label>
<label class="card"><input type="checkbox" name="role" value="writer"{{if .Writer}} checked{{end}}><span><b>Writer</b><span class="sub">Add notes</span></span></label>
</div>
</fieldset>
<fieldset>
<legend>Assets</legend>
<p class="sub">{{if .Assets}}Whose notes the agent works with. Without one it finds nothing.{{else}}The config of your hivestash-db lists no assets, so the agent will find nothing.{{end}}</p>
{{if .Assets}}<div id="asset-list">
{{range .Assets}}<label class="check"><input type="checkbox" name="asset" value="{{.Name}}"{{if .On}} checked{{end}}><span>{{.Name}}</span></label>
{{end}}</div>{{end}}
</fieldset>
{{if .Private}}<label class="check"><input type="checkbox" name="sensitive" value="yes"><span><b>Include sensitive notes</b><span class="sub">The agent's model provider will receive them.</span></span></label>{{end}}
<hr>
{{if .SignedIn}}<p>You are signed in to the dashboard. No password is needed.</p>{{end}}
<button>Allow</button>
{{else}}<p><label>Owner password<input type="password" name="password" required autocomplete="new-password"></label></p>
<button>Continue</button>
{{end}}</form>
</main>
{{if .Ticket}}<script>{{.Script}}</script>{{end}}`))

type pickable struct {
	Name string
	On   bool
}

type consentView struct {
	Error, Name, ID, Redirect, Action string
	// Ticket makes it the second step. It and what follows stay empty until the owner has
	// proved who they are.
	Ticket         string
	SignedIn       bool // proved by the dashboard session
	Private        bool
	Reader, Writer bool
	Assets         []pickable
	Script         template.JS
}

var errNoPassword = errors.New("no password")

// answer is what the owner chose on the second step.
type answer struct {
	roles, assets []string
	sensitive     bool
}

// preselect is how the second step starts: general, and both roles unless the app asks to read
// and for nothing that writes.
func preselect(asked oauth2.Arguments) answer {
	start := answer{roles: []string{entity.RoleReader, entity.RoleWriter}, assets: []string{entity.AssetGeneral}}
	if asked.Has(entity.ScopeRead) && !asked.HasOneOf(entity.ScopeSave, entity.ScopeCapture, entity.ScopeMaintain) {
		start.roles = start.roles[:1]
	}
	return start
}

// bound stands for exactly the request the owner is shown: every parameter, in the address or
// the body, and what the library made of them.
func bound(params string, ar oauth2.AuthorizeRequester) string {
	h := sha256.New()
	for _, part := range []string{params, ar.GetClient().GetID(), ar.GetRedirectURI().String(), string(ar.GetResponseMode())} {
		sum := sha256.Sum256([]byte(part))
		h.Write(sum[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Authorize shows the consent page and takes the owner's answer.
func (h *ConsentHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	header := w.Header()
	header.Set("Content-Security-Policy", passwordPolicy)
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	signedIn := h.signedIn(r)
	// Take the owner's fields out so the library never stores the password. Only the body counts:
	// the app writes the address.
	typed, answered := r.PostForm.Has("password"), r.PostForm.Has("ticket")
	password, ticket := r.PostForm.Get("password"), r.PostForm.Get("ticket")
	picked := answer{roles: r.PostForm["role"], assets: r.PostForm["asset"], sensitive: r.PostForm.Get("sensitive") == "yes"}
	for _, k := range []string{"password", "ticket", "role", "asset", "sensitive"} {
		r.PostForm.Del(k)
		r.Form.Del(k)
	}
	params := r.Form.Encode()
	ctx := r.Context()
	ar, err := h.provider.NewAuthorizeRequest(ctx, r)
	if err != nil {
		logError("authorize", err)
		h.provider.WriteAuthorizeError(ctx, w, ar, err)
		return
	}
	// Where and how this request will really be answered decides whether the session counts.
	local := onThisComputer(ar.GetRedirectURI()) && answersInQuery(ar.GetResponseMode())
	// Only after the request proved good, so that errors still go back to the client.
	if query := r.URL.Query(); h.dashboard != nil && local && !signedIn && r.Method == http.MethodGet &&
		r.Header.Get("Sec-Fetch-Site") == "cross-site" && !query.Has(stepParam) {
		query.Set(stepParam, "1")
		header.Set("Content-Type", "text/html; charset=utf-8")
		step.Execute(w, "/authorize?"+query.Encode())
		return
	}
	view := consentView{ID: ar.GetClient().GetID(), Redirect: ar.GetRedirectURI().String(), Action: "/authorize?" + r.URL.RawQuery}
	view.Name = h.clients.ClientName(view.ID)
	if view.Name == "" {
		view.Name = "unnamed client"
	}
	request, start := bound(params, ar), preselect(ar.GetRequestedScopes())
	// A browser that sends no Sec-Fetch-Site could not approve without the password.
	bySession := local && signedIn && r.Header.Get("Sec-Fetch-Site") != ""
	if r.Method == http.MethodGet {
		if bySession {
			h.choose(w, http.StatusOK, view, request, true, start)
		} else {
			h.show(w, http.StatusOK, view)
		}
		return
	}
	bySession = bySession && password == "" && h.fromThisPage(r)
	if answered {
		earned, ok := h.tickets.Take(ticket, request)
		if !ok || !h.fromThisPage(r) || earned && !bySession {
			view.Error = "This page was used already, is too old, or the answer did not come from it. Start again."
			if bySession {
				h.choose(w, http.StatusBadRequest, view, request, true, start)
			} else {
				h.show(w, http.StatusUnauthorized, view)
			}
			return
		}
		scopes, allowed := h.access.Grant(entity.ScopeOf(picked.roles), picked.sensitive, ar.GetRequestedScopes().Has(entity.ScopeOffline))
		assets, known := h.access.GrantAssets(picked.assets)
		if !allowed || !known {
			view.Error = "Choose at least one role."
			if allowed {
				view.Error = "Choose assets from the list."
			}
			h.choose(w, http.StatusBadRequest, view, request, earned, picked)
			return
		}
		for _, scope := range scopes {
			ar.GrantScope(scope)
		}
		ar.GrantResource(h.resource)
		res, err := h.provider.NewAuthorizeResponse(ctx, ar, &oauth2.DefaultSession{Subject: "owner", Extra: entity.SessionAssets(assets)})
		if err != nil {
			logError("authorize", err)
			h.provider.WriteAuthorizeError(ctx, w, ar, err)
			return
		}
		h.provider.WriteAuthorizeResponse(ctx, w, ar, res)
		return
	}
	switch {
	case bySession: // the session stands in for the password
	case h.dashboard != nil && !typed: // nothing was guessed, so it does not count towards the lockout
		err = errNoPassword
	default:
		err = h.owner.Check(password)
	}
	status := http.StatusUnauthorized
	switch {
	case errors.Is(err, errNoPassword):
		view.Error = "Enter the owner password."
	case errors.Is(err, errorlist.ErrLocked):
		view.Error, status = "Too many failed attempts. Try again later.", http.StatusTooManyRequests
	case err != nil:
		view.Error = "Wrong password."
	default:
		h.choose(w, http.StatusOK, view, request, bySession, start)
		return
	}
	h.show(w, status, view)
}

// show writes the page: the first step, unless the view has a ticket.
func (h *ConsentHandler) show(w http.ResponseWriter, status int, view consentView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	page.Execute(w, view)
}

// choose shows the second step. Only an owner who just proved who they are gets here. The
// sensitive box is ticked anew each time.
func (h *ConsentHandler) choose(w http.ResponseWriter, status int, view consentView, request string, bySession bool, picked answer) {
	view.Ticket, view.SignedIn, view.Private, view.Script = h.tickets.Issue(request, bySession), bySession, !h.public, template.JS(script)
	view.Reader, view.Writer = slices.Contains(picked.roles, entity.RoleReader), slices.Contains(picked.roles, entity.RoleWriter)
	for _, a := range h.access.Assets() {
		view.Assets = append(view.Assets, pickable{a, slices.Contains(picked.assets, a)})
	}
	w.Header().Set("Content-Security-Policy", choicePolicy)
	h.show(w, status, view)
}
