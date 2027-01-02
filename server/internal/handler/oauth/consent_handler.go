package oauth

import (
	"errors"
	"html/template"
	"net/http"

	"authelia.com/provider/oauth2"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// ConsentHandler shows the owner who is asking and records the answer.
type ConsentHandler struct {
	origin   string
	resource string
	public   bool
	provider oauth2.Provider
	owner    usecase.OwnerUsecase
	access   usecase.AccessUsecase
	clients  ClientNames

	dashboard DashboardSessions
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
}

// NewConsentHandler returns the handler.
func NewConsentHandler(c ConsentHandlerConfig) *ConsentHandler {
	if c.Public {
		c.Dashboard = nil
	}
	return &ConsentHandler{origin: c.BaseURL, resource: c.BaseURL + "/mcp", public: c.Public, provider: c.Provider,
		owner: c.OwnerUsecase, access: c.AccessUsecase, clients: c.ClientNames, dashboard: c.Dashboard}
}

// The page has no scripts, and its content policy allows none.
var page = template.Must(template.New("").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Hivestash sign-in</title>
<style>
:root{color-scheme:light dark;--bg:#fdfaf6;--card:#fff;--line:rgba(15,23,42,.12);--text:#0a0a0a;--sub:#4b5563;--bad:#b91c1c;--off:#f6f6f6;--on:#fff8e3;--focus:#9a6700}
@media (prefers-color-scheme:dark){:root{--bg:#1a1a1a;--card:#262626;--line:rgba(255,255,255,.14);--text:#ededed;--sub:#b4bac4;--bad:#f87171;--off:#2e2e2e;--on:#3d3420;--focus:#f5c542}}
body{margin:0;padding:8vh 1rem;background:var(--bg);color:var(--text);font:14px/1.45 -apple-system,BlinkMacSystemFont,'SF Pro Text',Inter,system-ui,sans-serif;overflow-wrap:anywhere}
main{max-width:26rem;margin:0 auto;padding:1.5rem;background:var(--card);border:1px solid var(--line);border-radius:18px}
h1{font-size:1.4rem;margin:0 0 1rem}small,.sub{color:var(--sub)}
hr{margin:1.5rem 0;border:0;border-top:1px solid var(--line)}
fieldset{min-width:0;margin:0;padding:0;border:0}legend{padding:0;font-size:15px;font-weight:600}fieldset>p{margin:0 0 .85rem}
.cards{display:grid;grid-template-columns:1fr 1fr;gap:.6rem;margin-bottom:1.25rem}
fieldset label{display:flex;align-items:flex-start;gap:.65rem;cursor:pointer}
fieldset label b,fieldset label span span{display:block}
.card{padding:.75rem;border:2px solid var(--line);border-radius:14px;background:var(--off)}
.card:has(input:checked){border-color:#f5b301;background:var(--on)}
.check{padding:0 calc(.75rem + 2px)}
fieldset input{flex:none;width:16px;height:16px;margin:.15rem 0 0}input{accent-color:#f5b301}
input[type=password]{box-sizing:border-box;width:100%;height:2.5rem;margin-top:.3rem;padding:0 1rem;border:1px solid var(--line);border-radius:14px;background:rgba(127,127,127,.08);color:inherit;font:inherit}
button{width:100%;height:36px;margin-top:.5rem;border:0;border-radius:99px;background:#f5b301;color:#231900;font:inherit;font-weight:600;cursor:pointer}
input:focus-visible,button:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
[role=alert]{color:var(--bad)}
@media (max-width:30rem){.cards{grid-template-columns:1fr}}
</style>
<main>
<h1>Connect an agent</h1>
{{if .Error}}<p role="alert"><b>{{.Error}}</b></p>{{end}}
<p>Client: <b>{{.Name}}</b><br><small>{{.ID}}</small></p>
<p>Returns to: <b>{{.Redirect}}</b></p>
<p>The name is chosen by the client. Approve only if you started this connection.</p>
<form method="post" action="{{.Action}}">
<hr>
<fieldset>
<legend>Access</legend>
<p class="sub">What the agent may do with your notes.</p>
<div class="cards">
<label class="card"><input type="radio" name="grant" value="read" required{{if eq .Grant "read"}} checked{{end}}><span><b>Read only</b><span class="sub">Searches and reads notes.</span></span></label>
<label class="card"><input type="radio" name="grant" value="capture" required{{if eq .Grant "capture"}} checked{{end}}><span><b>Read and write</b><span class="sub">Also adds new notes.</span></span></label>
</div>
{{if .Private}}<label class="check"><input type="checkbox" name="sensitive" value="yes"><span><b>Include sensitive notes</b><span class="sub">The agent's model provider will receive them.</span></span></label>{{end}}
</fieldset>
<hr>
{{if .SignedIn}}<p>You are signed in to the dashboard. No password is needed.</p>{{else}}<p><label>Owner password<input type="password" name="password" required autocomplete="new-password"></label></p>{{end}}
<button>Approve</button>
</form>
</main>`))

var errNoPassword = errors.New("no password")

// preselect is the access the page starts with: read and write, unless the app asks to
// read and for nothing that writes. Without the condition it is always read and write.
func preselect(asked oauth2.Arguments) string {
	if asked.Has(entity.ScopeRead) && !asked.HasOneOf(entity.ScopeSave, entity.ScopeCapture, entity.ScopeMaintain) {
		return entity.ScopeRead
	}
	return entity.ScopeCapture
}

// Authorize shows the consent page and takes the owner's answer.
func (h *ConsentHandler) Authorize(w http.ResponseWriter, r *http.Request) {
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
	signedIn := h.signedIn(r)
	// Take the owner's fields out so the library never stores the password.
	typed := r.PostForm.Has("password")
	password, choice := r.PostForm.Get("password"), r.PostForm.Get("grant")
	sensitive := r.PostForm.Get("sensitive") == "yes"
	picked := r.PostForm["asset"] // never from the address, which the app writes
	for _, k := range []string{"password", "grant", "sensitive", "asset"} {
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
	view := struct {
		Error, Name, ID, Redirect, Action string
		Private, SignedIn                 bool
		Grant                             string // the access picked on the page
	}{
		Private: !h.public, ID: ar.GetClient().GetID(), Redirect: ar.GetRedirectURI().String(), Action: "/authorize?" + r.URL.RawQuery,
		Grant: preselect(ar.GetRequestedScopes()),
	}
	view.Name = h.clients.ClientName(view.ID)
	if view.Name == "" {
		view.Name = "unnamed client"
	}
	// A browser that sends no Sec-Fetch-Site could not approve without the password.
	view.SignedIn = local && signedIn && r.Header.Get("Sec-Fetch-Site") != ""
	status := http.StatusOK
	if r.Method == http.MethodPost {
		// Shown again, the page keeps the owner's pick. A choice it does not offer picks none.
		view.Grant = choice
		var err error
		view.SignedIn = local && signedIn && password == "" && h.fromThisPage(r)
		switch {
		case view.SignedIn: // the session stands in for the password
		case h.dashboard != nil && !typed: // nothing was guessed, so it does not count towards the lockout
			err = errNoPassword
		default:
			err = h.owner.Check(password)
		}
		scopes, chosen := h.access.Grant(choice, sensitive, ar.GetRequestedScopes().Has(entity.ScopeOffline))
		assets, known := h.access.GrantAssets(picked)
		switch {
		case errors.Is(err, errNoPassword):
			view.Error, status = "Enter the owner password.", http.StatusUnauthorized
		case errors.Is(err, errorlist.ErrLocked):
			view.Error, status = "Too many failed attempts. Try again later.", http.StatusTooManyRequests
		case err != nil:
			view.Error, status = "Wrong password.", http.StatusUnauthorized
		case !chosen || !known:
			view.Error, status = "Choose a scope.", http.StatusBadRequest
		default:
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
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	page.Execute(w, view)
}
