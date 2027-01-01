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
	resource string
	public   bool
	provider oauth2.Provider
	owner    usecase.OwnerUsecase
	access   usecase.AccessUsecase
	clients  ClientNames
}

// ConsentHandlerConfig wires a ConsentHandler.
type ConsentHandlerConfig struct {
	BaseURL       string
	Public        bool
	Provider      oauth2.Provider
	OwnerUsecase  usecase.OwnerUsecase
	AccessUsecase usecase.AccessUsecase
	ClientNames   ClientNames
}

// NewConsentHandler returns the handler.
func NewConsentHandler(c ConsentHandlerConfig) *ConsentHandler {
	return &ConsentHandler{resource: c.BaseURL + "/mcp", public: c.Public, provider: c.Provider,
		owner: c.OwnerUsecase, access: c.AccessUsecase, clients: c.ClientNames}
}

var page = template.Must(template.New("").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Hivestash sign-in</title>
<style>
:root{color-scheme:light dark;--bg:#fdfaf6;--card:#fff;--line:rgba(15,23,42,.09);--text:#0a0a0a;--muted:#6b7280;--bad:#b91c1c}
@media (prefers-color-scheme:dark){:root{--bg:#1a1a1a;--card:#262626;--line:rgba(255,255,255,.1);--text:#ededed;--muted:#9ca3af;--bad:#f87171}}
body{margin:0;padding:8vh 1rem;background:var(--bg);color:var(--text);font:14px/1.45 -apple-system,BlinkMacSystemFont,'SF Pro Text',Inter,system-ui,sans-serif;overflow-wrap:anywhere}
main{max-width:26rem;margin:0 auto;padding:1.5rem;background:var(--card);border:1px solid var(--line);border-radius:18px}
h1{font-size:1.4rem;margin:0 0 1rem}small{color:var(--muted)}label{display:block;margin:.35rem 0}input{accent-color:#f5b301}
input[type=password]{box-sizing:border-box;width:100%;height:2.5rem;margin-top:.3rem;padding:0 1rem;border:1px solid var(--line);border-radius:14px;background:rgba(127,127,127,.08);color:inherit;font:inherit}
button{width:100%;height:36px;margin-top:.5rem;border:0;border-radius:99px;background:#f5b301;color:#231900;font:inherit;font-weight:600;cursor:pointer}
[role=alert]{color:var(--bad)}
</style>
<main>
<h1>Connect an agent</h1>
{{if .Error}}<p role="alert"><b>{{.Error}}</b></p>{{end}}
<p>Client: <b>{{.Name}}</b><br><small>{{.ID}}</small></p>
<p>Returns to: <b>{{.Redirect}}</b></p>
<p>The name is chosen by the client. Approve only if you started this connection.</p>
<form method="post" action="{{.Action}}">
<p><label><input type="radio" name="grant" value="save"> save: add notes only</label>
<label><input type="radio" name="grant" value="capture" checked> capture: add and read</label>
<label><input type="radio" name="grant" value="maintain"> maintain: the same as capture for now</label></p>
{{if .Private}}<p><label><input type="checkbox" name="sensitive" value="yes"> Also show <b>sensitive</b> notes. The agent's model provider will receive them.</label></p>{{end}}
<p><label>Owner password<input type="password" name="password" required autocomplete="current-password"></label></p>
<button>Approve</button>
</form>
</main>`))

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
