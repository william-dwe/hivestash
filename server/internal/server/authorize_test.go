package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// An app on the owner's own computer, and one elsewhere.
const (
	callback = "http://127.0.0.1:4567/callback"
	remote   = "https://agent.example/cb"
)

// dashboard is the private address and the panel, sharing sessions as Serve wires them.
type dashboard struct {
	base, client, redirect string
	panel                  http.Handler
}

func startDashboard(t *testing.T, life time.Duration, c server.Config) dashboard {
	t.Helper()
	c.Dashboard = usecase.NewSessionUsecase(life)
	panel, err := server.NewAdminPanelRouter(server.AdminPanelConfig{Dir: t.TempDir(), Password: password, Sessions: c.Dashboard})
	if err != nil {
		t.Fatal(err)
	}
	base := start(t, c)
	return dashboard{base, register(t, base, callback), callback, panel}
}

func (d dashboard) call(path, session, body string) string {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	if session != "" {
		r.Header.Set("Authorization", "Bearer "+session)
	}
	w := httptest.NewRecorder()
	d.panel.ServeHTTP(w, r)
	return w.Body.String()
}

func (d dashboard) login(t *testing.T) string {
	t.Helper()
	_, session, _ := strings.Cut(d.call("/login", "", `{"password":"`+password+`"}`), `"session":"`)
	session, _, _ = strings.Cut(session, `"`)
	if session == "" {
		t.Fatal("no session")
	}
	return session
}

type answer struct {
	status int
	body   string
	code   string
	header http.Header
}

// A browser's form POST from our own page: Referrer-Policy no-referrer makes Origin "null".
func sameOrigin() map[string]string {
	return map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "null"}
}

// send makes a GET, or a POST if form is not nil.
func (d dashboard) send(t *testing.T, extra, session string, headers map[string]string, form url.Values) answer {
	t.Helper()
	method, body := "GET", io.Reader(nil)
	if form != nil {
		method, body = "POST", strings.NewReader(form.Encode())
	}
	r, err := http.NewRequest(method, d.base+"/authorize?"+query(d.base, d.client, d.redirect).Encode()+extra, body)
	if err != nil {
		t.Fatal(err)
	}
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	if session != "" {
		r.AddCookie(&http.Cookie{Name: "hivestash_session", Value: session})
	}
	res, err := noFollow.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := url.Parse(res.Header.Get("Location"))
	return answer{res.StatusCode, string(b), loc.Query().Get("code"), res.Header}
}

func grant() url.Values { return choice("capture") }

// approve looks at the page as the signed-in owner, and answers its second step.
func (d dashboard) approve(t *testing.T, extra, session string, headers map[string]string, form url.Values) answer {
	t.Helper()
	page := d.send(t, extra, session, map[string]string{"Sec-Fetch-Site": "same-origin"}, nil)
	return d.send(t, extra, session, headers, with(form, ticket(page.body)))
}

// typed answers the first step with the password, and then the second.
func (d dashboard) typed(t *testing.T, extra, session string) answer {
	t.Helper()
	page := d.send(t, extra, session, sameOrigin(), url.Values{"password": {password}})
	if ticket(page.body) == "" {
		return page
	}
	return d.send(t, extra, session, sameOrigin(), with(grant(), ticket(page.body)))
}

func asksPassword(a answer) bool { return strings.Contains(a.body, `name="password"`) }

const signedInText = "signed in to the dashboard"

func TestDashboardSessionApproves(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	dir := t.TempDir()
	d := startDashboard(t, time.Hour, server.Config{Database: filepath.Join(dir, "private.db")})
	session := d.login(t)

	page := d.send(t, "", session, map[string]string{"Sec-Fetch-Site": "none"}, nil)
	if page.status != 200 || asksPassword(page) || !strings.Contains(page.body, signedInText) {
		t.Fatal("signed in, but:", page.status, page.body)
	}
	for k, v := range map[string]string{
		"X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer", "Cache-Control": "no-store",
	} {
		if page.header.Get(k) != v {
			t.Error(k, page.header.Get(k))
		}
	}
	got := d.approve(t, "", session, sameOrigin(), grant())
	if got.code == "" {
		t.Fatal("not approved:", got.status, got.body)
	}
	status, out := token(t, d.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {d.client},
		"code": {got.code}, "redirect_uri": {d.redirect}, "code_verifier": {verifier}, "resource": {d.base + "/mcp"}})
	if status != 200 {
		t.Fatal(status, out)
	}
	if strings.Contains(logs.String(), session) {
		t.Error("the session was logged")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil || len(files) == 0 {
		t.Fatal("no database", err)
	}
	for _, f := range files {
		if b, err := os.ReadFile(f); err != nil || bytes.Contains(b, []byte(session)) {
			t.Error("the session was stored in", f, err)
		}
	}
}

func TestDashboardSessionRefused(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	loggedOut := d.login(t)
	d.call("/logout", loggedOut, "")

	expired := startDashboard(t, time.Nanosecond, server.Config{})
	for name, c := range map[string]struct {
		d       dashboard
		session string
	}{
		"signed out": {d, ""}, "forged": {d, strings.Repeat("0", 26)}, "logged out": {d, loggedOut},
		"expired": {expired, expired.login(t)},
	} {
		// More than the lockout allows: a request with no password is not a guess.
		for range 6 {
			got := c.d.send(t, "", c.session, sameOrigin(), grant())
			if got.code != "" || got.status != 401 || !asksPassword(got) {
				t.Fatal(name, got.status, got.code)
			}
		}
		page := c.d.send(t, "", c.session, map[string]string{"Sec-Fetch-Site": "same-origin"}, nil)
		if !asksPassword(page) || strings.Contains(page.body, signedInText) {
			t.Error(name, "was not asked for the password")
		}
	}
	if got := d.typed(t, "", ""); got.code == "" {
		t.Error("password sign-in stopped working:", got.status)
	}
}

func TestDashboardSessionNeedsSameOrigin(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	session := d.login(t)
	for name, headers := range map[string]map[string]string{
		"no headers":             nil,
		"cross-site":             {"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		"sibling subdomain":      {"Sec-Fetch-Site": "same-site", "Origin": "null"},
		"user initiated":         {"Sec-Fetch-Site": "none"},
		"only a null Origin":     {"Origin": "null"},
		"only a matching Origin": {"Origin": d.base},
		"other Origin":           {"Sec-Fetch-Site": "same-origin", "Origin": "https://evil.example"},
		"cross-site, matching":   {"Sec-Fetch-Site": "cross-site", "Origin": d.base},
	} {
		got := d.approve(t, "", session, headers, grant())
		if got.code != "" || got.status != 401 || !asksPassword(got) {
			t.Error(name, got.status, got.code)
		}
	}
	for name, headers := range map[string]map[string]string{
		"no Origin":       {"Sec-Fetch-Site": "same-origin"},
		"matching Origin": {"Sec-Fetch-Site": "same-origin", "Origin": d.base},
	} {
		d.client = register(t, d.base, callback) // a client may not reuse a PKCE challenge
		if got := d.approve(t, "", session, headers, grant()); got.code == "" {
			t.Error(name, got.status)
		}
	}
}

// Without Sec-Fetch-Site the POST would be refused, so the page asks for the password.
func TestDashboardOldBrowser(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	if page := d.send(t, "", d.login(t), nil, nil); !asksPassword(page) {
		t.Error("no password field")
	}
}

// claude.ai or ChatGPT sends the browser here, and a Strict cookie stays behind. One step
// from our own page brings it along. It must happen once at most.
func TestDashboardCrossSiteArrival(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	cross := map[string]string{"Sec-Fetch-Site": "cross-site"}
	first := d.send(t, "", "", cross, nil)
	if first.status != 200 || !strings.Contains(first.body, `http-equiv="refresh"`) ||
		!strings.Contains(first.body, "hs_step=1") || strings.Contains(first.body, "<form") {
		t.Fatal(first.status, first.body)
	}
	if first.header.Get("X-Frame-Options") != "DENY" || first.header.Get("Referrer-Policy") != "no-referrer" {
		t.Error("headers", first.header)
	}
	// Signed out, whatever the browser says about the next request, there is no second step.
	for _, headers := range []map[string]string{cross, {"Sec-Fetch-Site": "same-origin"}} {
		next := d.send(t, "&hs_step=1", "", headers, nil)
		if strings.Contains(next.body, "refresh") || !asksPassword(next) {
			t.Error("looped:", next.body)
		}
	}
	next := d.send(t, "&hs_step=1", d.login(t), map[string]string{"Sec-Fetch-Site": "same-origin"}, nil)
	if asksPassword(next) {
		t.Error("signed in after the step, but asked for the password")
	}
	// A cross-site POST is an answer, not an arrival.
	if got := d.send(t, "", "", cross, grant()); strings.Contains(got.body, "refresh") || got.code != "" {
		t.Error("post:", got.body)
	}
}

func TestDashboardSessionNotOnPublic(t *testing.T) {
	sessions := usecase.NewSessionUsecase(time.Hour)
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)
	h, err := server.NewRouter(server.Config{BaseURL: srv.URL, Password: password, Public: true, Dashboard: sessions})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	res, err := srv.Client().Post(srv.URL+"/register", "application/json", strings.NewReader(`{"redirect_uris":["`+callback+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID string `json:"client_id"`
	}
	decode(t, res, &out)
	session := sessions.Start()
	client := srv.Client()
	client.CheckRedirect = noFollow.CheckRedirect
	for _, method := range []string{"GET", "POST"} {
		for _, site := range []string{"same-origin", "cross-site"} {
			r, _ := http.NewRequest(method, srv.URL+"/authorize?"+query(srv.URL, out.ID, callback).Encode(),
				strings.NewReader(grant().Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Sec-Fetch-Site", site)
			r.AddCookie(&http.Cookie{Name: "hivestash_session", Value: session})
			res, err := client.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.Header.Get("Location") != "" || !strings.Contains(string(b), `name="password"`) ||
				strings.Contains(string(b), signedInText) {
				t.Error(method, site, res.StatusCode, string(b))
			}
		}
	}
}

func TestDashboardSessionKeepsLockout(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	session := d.login(t)
	wrong := grant()
	wrong.Set("password", "wrong password!")
	for range 5 {
		if got := d.send(t, "", session, sameOrigin(), wrong); got.status != 401 || got.code != "" {
			t.Fatal("a wrong password, even when signed in:", got.status)
		}
	}
	if got := d.typed(t, "", ""); got.status != 429 || got.code != "" {
		t.Error("not locked out:", got.status)
	}
	// The session is proof of its own; someone else's guesses do not take it away.
	if got := d.approve(t, "", session, sameOrigin(), grant()); got.code == "" {
		t.Error("signed in, but locked out:", got.status)
	}
	if got := d.approve(t, "", session, sameOrigin(), url.Values{}); got.status != 400 || got.code != "" || asksPassword(got) {
		t.Error("no scope:", got.status)
	}
}

func decode(t *testing.T, res *http.Response, v any) {
	t.Helper()
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

// use points the dashboard's client at another app.
func (d dashboard) use(t *testing.T, registered, used string) dashboard {
	t.Helper()
	d.client, d.redirect = register(t, d.base, registered), used
	return d
}

func TestDashboardSessionOnlyForAppsOnThisComputer(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	session := d.login(t)
	for _, redirect := range []string{
		"http://localhost/callback", "http://localhost:4567/callback", "http://127.0.0.1/callback",
		"http://127.0.0.1:4567/callback", "http://[::1]/callback", "http://[::1]:4567/callback",
	} {
		app := d.use(t, redirect, redirect)
		if page := app.send(t, "", session, map[string]string{"Sec-Fetch-Site": "none"}, nil); asksPassword(page) {
			t.Error(redirect, "asks for the password")
		}
		if got := app.approve(t, "", session, sameOrigin(), grant()); got.code == "" {
			t.Error(redirect, "not approved:", got.status)
		}
	}
	for _, redirect := range []string{
		"https://agent.example/cb", "https://localhost/cb", "https://127.0.0.1/cb",
		"https://localhost.example.com/cb", "https://127.0.0.1.example.com/cb",
	} {
		app := d.use(t, redirect, redirect)
		page := app.send(t, "", session, map[string]string{"Sec-Fetch-Site": "none"}, nil)
		if page.status != 200 || !asksPassword(page) || strings.Contains(page.body, signedInText) {
			t.Error(redirect, "no password form:", page.status)
		}
		// More than the lockout allows: a request with no password is not a guess.
		for range 6 {
			got := app.send(t, "", session, sameOrigin(), grant())
			if got.code != "" || got.header.Get("Location") != "" || got.status != 401 || !asksPassword(got) {
				t.Fatal(redirect, got.status, got.code)
			}
		}
		arrival := app.send(t, "", "", map[string]string{"Sec-Fetch-Site": "cross-site"}, nil)
		if strings.Contains(arrival.body, "refresh") || !asksPassword(arrival) {
			t.Error(redirect, "took the reload step for nothing")
		}
	}
	app := d.use(t, remote, remote)
	if got := app.typed(t, "", session); got.code == "" {
		t.Error("the password stopped working when signed in:", got.status)
	}
}

// What counts is the address this request will be sent to, not what else is registered.
func TestDashboardSessionJudgesTheRedirectUsed(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	session := d.login(t)
	res, err := http.Post(d.base+"/register", "application/json",
		strings.NewReader(`{"redirect_uris":["`+callback+`","`+remote+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID string `json:"client_id"`
	}
	decode(t, res, &out)
	d.client, d.redirect = out.ID, remote
	if got := d.send(t, "", session, sameOrigin(), grant()); got.code != "" || !asksPassword(got) {
		t.Error("https, though it also has a loopback address:", got.status)
	}
	// A second address in the body cannot hide behind the loopback one shown in the query.
	d.redirect = callback
	form := grant()
	form.Set("redirect_uri", remote)
	if got := d.approve(t, "", session, sameOrigin(), form); got.status != 400 || got.code != "" {
		t.Error("redirect_uri in the body:", got.status, got.header.Get("Location"))
	}
	if got := d.approve(t, "", session, sameOrigin(), grant()); got.code == "" {
		t.Error("loopback:", got.status)
	}
}
