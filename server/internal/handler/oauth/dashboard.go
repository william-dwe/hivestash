package oauth

import (
	"html/template"
	"net/http"
	"net/url"

	"authelia.com/provider/oauth2"
)

// DashboardSessions says whether a session of the web app is still good.
type DashboardSessions interface{ SignedIn(session string) bool }

const (
	// The web app sets this cookie (web/lib.ts). It is HttpOnly, Secure and SameSite=Strict,
	// and reaches this page only when both are served from one hostname.
	dashboardCookie = "hivestash_session"
	// stepParam marks the second load after arriving from another site, so there is no third.
	stepParam = "hs_step"
)

// A Strict cookie is left behind when another site, such as claude.ai, sends the browser
// here. A load started by our own page brings it along.
var step = template.Must(template.New("").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta http-equiv="refresh" content="0; url={{.}}"><title>Hivestash sign-in</title>
<style>:root{color-scheme:light dark}body{padding:8vh 1rem;text-align:center;font:14px/1.45 system-ui,sans-serif}</style>
<p><a href="{{.}}">Continue to sign-in</a></p>`))

// onThisComputer reports that the browser will be sent to an app on the owner's own
// computer, the only kind the dashboard session may approve: a stray or hurried click
// then cannot hand a code to another machine. Names and addresses must match exactly.
func onThisComputer(redirect *url.URL) bool {
	if redirect == nil || redirect.Scheme != "http" || redirect.User != nil {
		return false
	}
	switch redirect.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// answersInQuery reports that the code goes in the query of that address, the default for
// the one flow served here. A browser carries a fragment along a redirect, and a form_post
// page holds the code itself, so either could take it on from this computer to another.
func answersInQuery(mode oauth2.ResponseModeType) bool {
	return mode == oauth2.ResponseModeDefault || mode == oauth2.ResponseModeQuery
}

// signedIn reads the owner's dashboard session and removes the cookie from the request,
// so that nothing after this sees it.
func (h *ConsentHandler) signedIn(r *http.Request) bool {
	cookie, err := r.Cookie(dashboardCookie)
	r.Header.Del("Cookie")
	return h.dashboard != nil && err == nil && h.dashboard.SignedIn(cookie.Value)
}

// fromThisPage reports that the browser says our own origin sent the request. A sibling
// subdomain is "same-site" and gets the Strict cookie too, so only "same-origin" counts.
// Origin alone cannot tell: this page's Referrer-Policy makes browsers send "null".
func (h *ConsentHandler) fromThisPage(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return r.Header.Get("Sec-Fetch-Site") == "same-origin" && (origin == "" || origin == "null" || origin == h.origin)
}
