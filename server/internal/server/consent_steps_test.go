package server_test

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// names finds an asset's name.
var names = regexp.MustCompile(`client_\d`)

// The consent page has two steps: the password, then what the agent may do. The second answer
// carries the ticket the first one earned.

// choice is the owner's answer to the second step, for a permission by its old name.
func choice(grant string, assets ...string) url.Values {
	roles := map[string][]string{"read": {"reader"}, "save": {"writer"}, "capture": {"reader", "writer"}}[grant]
	if roles == nil {
		roles = []string{grant}
	}
	return url.Values{"role": roles, "asset": assets}
}

// postForm sends a form as a browser does from our own page.
func postForm(t *testing.T, c *http.Client, page string, headers map[string]string, form url.Values) (status int, body string, res *http.Response) {
	t.Helper()
	r, err := http.NewRequest("POST", page, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	res, err = c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b), res
}

// ticket is the one on a page of the second step, or "".
func ticket(page string) string {
	if in := inputs(page, "ticket"); len(in) == 1 {
		return value.FindStringSubmatch(in[0])[1]
	}
	return ""
}

func with(form url.Values, ticket string) url.Values {
	out := url.Values{"ticket": {ticket}}
	for k, v := range form {
		out[k] = v
	}
	return out
}

// consent answers both steps. It stops after the first if that did not lead to the second.
func consent(t *testing.T, page, pw string, form url.Values) *http.Response {
	t.Helper()
	_, body, res := postForm(t, noFollow, page, sameOrigin(), url.Values{"password": {pw}})
	if ticket := ticket(body); ticket != "" {
		_, _, res = postForm(t, noFollow, page, sameOrigin(), with(form, ticket))
	}
	return res
}

type steps struct {
	t    *testing.T
	page string
}

func newSteps(t *testing.T, tickets usecase.TicketUsecase) steps {
	t.Helper()
	db := t.TempDir()
	write(t, db, "config", threeAssets)
	base := start(t, server.Config{Assets: assetsOf(db), Tickets: tickets})
	return steps{t: t, page: base + "/authorize?" + query(base, register(t, base, back), back).Encode()}
}

func (s steps) proven() string {
	s.t.Helper()
	status, body, _ := postForm(s.t, noFollow, s.page, sameOrigin(), url.Values{"password": {password}})
	if status != 200 || ticket(body) == "" {
		s.t.Fatal("the password did not lead to the second step:", status, body)
	}
	return body
}

// refused checks that an answer gave no code, and named no asset.
func (s steps) refused(what string, status int, body string, res *http.Response) {
	s.t.Helper()
	if status != 401 || res.Header.Get("Location") != "" || !strings.Contains(body, `name="password"`) ||
		names.MatchString(body) || ticket(body) != "" {
		s.t.Error(what, status, res.Header.Get("Location"), body)
	}
}

func TestTicketWorksOnce(t *testing.T) {
	s := newSteps(t, nil)
	answer := with(choice("read", "client_1"), ticket(s.proven()))
	if status, _, res := postForm(t, noFollow, s.page, sameOrigin(), answer); status != 303 || !strings.Contains(res.Header.Get("Location"), "code=") {
		t.Fatal("first use:", status)
	}
	status, body, res := postForm(t, noFollow, s.page, sameOrigin(), answer)
	s.refused("second use", status, body, res)

	for name, forged := range map[string]string{"empty": "", "made up": strings.Repeat("A", 26)} {
		status, body, res := postForm(t, noFollow, s.page, sameOrigin(), with(choice("read", "general"), forged))
		s.refused(name, status, body, res)
	}
	// Guessing tickets is hopeless, and no reason to lock the owner out.
	for range 6 {
		postForm(t, noFollow, s.page, sameOrigin(), with(choice("read"), "x"))
	}
	s.proven()
}

func TestTicketExpires(t *testing.T) {
	s := newSteps(t, usecase.NewTicketUsecase(50*time.Millisecond))
	old := ticket(s.proven())
	time.Sleep(80 * time.Millisecond)
	status, body, res := postForm(t, noFollow, s.page, sameOrigin(), with(choice("read", "general"), old))
	s.refused("expired", status, body, res)
}

// A ticket is for the request the owner was shown, wherever the change is made.
func TestTicketIsForOneRequest(t *testing.T) {
	s := newSteps(t, nil)
	u, _ := url.Parse(s.page)
	other := sha256.Sum256([]byte("another verifier, just as long as the protocol asks for"))
	for name, change := range map[string]func(q, form url.Values){
		"scope":          func(q, _ url.Values) { q.Set("scope", "read offline_access") },
		"state":          func(q, _ url.Values) { q.Set("state", "state-87654321") },
		"challenge":      func(q, _ url.Values) { q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(other[:])) },
		"more":           func(q, _ url.Values) { q.Set("prompt", "x") },
		"scope in body":  func(_, form url.Values) { form.Set("scope", "offline_access") },
		"state in body":  func(_, form url.Values) { form.Set("state", "state-87654321") },
		"client":         func(q, _ url.Values) { q.Set("client_id", register(t, "http://"+u.Host, back)) },
		"client in body": func(_, form url.Values) { form.Set("client_id", register(t, "http://"+u.Host, back)) },
	} {
		first := ticket(s.proven())
		q, form := u.Query(), with(choice("capture", "client_1"), first)
		change(q, form)
		changed := *u
		changed.RawQuery = q.Encode()
		status, body, res := postForm(t, noFollow, changed.String(), sameOrigin(), form)
		if strings.Contains(res.Header.Get("Location"), "code=") || strings.Contains(body, "client_1") {
			t.Error(name, "was accepted:", status, res.Header.Get("Location"), body)
		}
		if name == "scope" { // the attempt used it up for the real request too
			status, body, res = postForm(t, noFollow, s.page, sameOrigin(), with(choice("read", "general"), first))
			s.refused("the real one afterwards", status, body, res)
		}
	}
}

// Another site cannot answer the second step, even with a ticket.
func TestSecondStepNeedsSameOrigin(t *testing.T) {
	s := newSteps(t, nil)
	for name, headers := range map[string]map[string]string{
		"no headers":        nil,
		"cross-site":        {"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		"sibling subdomain": {"Sec-Fetch-Site": "same-site", "Origin": "null"},
		"other Origin":      {"Sec-Fetch-Site": "same-origin", "Origin": "https://evil.example"},
	} {
		status, body, res := postForm(t, noFollow, s.page, headers, with(choice("read", "general"), ticket(s.proven())))
		s.refused(name, status, body, res)
	}
}

// No answer names an asset before the owner proved who they are, and the password page has no script.
func TestNoAssetBeforeProof(t *testing.T) {
	s := newSteps(t, nil)
	clean := func(what string, body string, res *http.Response) {
		t.Helper()
		if names.MatchString(body) || strings.Contains(strings.ToLower(body), "asset") || strings.Contains(body, "<script") {
			t.Error(what, body)
		}
		if csp := res.Header.Get("Content-Security-Policy"); csp != "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'" {
			t.Error(what, csp)
		}
	}
	get, err := noFollow.Get(s.page)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(get.Body)
	get.Body.Close()
	clean("first look", string(b), get)
	if len(inputs(string(b), "role")) != 0 || len(inputs(string(b), "password")) != 1 {
		t.Error("the first step is not only the password:", string(b))
	}
	_, body, res := postForm(t, noFollow, s.page, sameOrigin(), url.Values{"password": {"wrong password!"}})
	clean("wrong password", body, res)
	// Naming one in the answer is no way to find out whether it exists.
	_, one, res := postForm(t, noFollow, s.page, sameOrigin(), with(choice("read", "client_2"), "x"))
	_, two, _ := postForm(t, noFollow, s.page, sameOrigin(), with(choice("read", "client_99"), "x"))
	clean("no ticket", one, res)
	if one != two {
		t.Error("tells assets apart:", one, two)
	}
	for range 5 {
		postForm(t, noFollow, s.page, sameOrigin(), url.Values{"password": {"wrong password!"}})
	}
	status, body, res := postForm(t, noFollow, s.page, sameOrigin(), url.Values{"password": {password}})
	if status != 429 {
		t.Error("not locked out:", status)
	}
	clean("locked out", body, res)
}

var script = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

func TestSecondStep(t *testing.T) {
	s := newSteps(t, nil)
	_, body, res := postForm(t, noFollow, s.page, sameOrigin(), url.Values{"password": {password}})
	boxes := func(page, name string) string {
		var out []string
		for _, in := range inputs(page, name) {
			v := value.FindStringSubmatch(in)[1]
			if strings.Contains(in, " checked") {
				v += "*"
			}
			if !strings.Contains(in, `type="checkbox"`) {
				t.Error("not a checkbox:", in)
			}
			out = append(out, v)
		}
		return strings.Join(out, " ")
	}
	if got := boxes(body, "asset"); got != "general* client_1 client_2" {
		t.Error("assets:", got)
	}
	if got := boxes(body, "role"); got != "reader* writer*" {
		t.Error("roles:", got)
	}
	if got := boxes(body, "sensitive"); got != "yes" {
		t.Error("sensitive:", got)
	}
	if len(inputs(body, "password")) != 0 {
		t.Error("asks for the password again")
	}
	// The one script is allowed by its hash, and by nothing wider.
	found := script.FindAllStringSubmatch(body, -1)
	if len(found) != 1 || strings.Count(body, "<script") != 1 {
		t.Fatal("scripts:", len(found))
	}
	sum := sha256.Sum256([]byte(found[0][1]))
	want := "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	if got := res.Header.Get("Content-Security-Policy"); got != want {
		t.Errorf("policy %q, want %q", got, want)
	}
	for _, bad := range []string{"innerHTML", "fetch(", "XMLHttpRequest", "eval(", "client_", "general"} {
		if strings.Contains(found[0][1], bad) {
			t.Error("the script has", bad)
		}
	}
	for k, v := range map[string]string{"X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer", "Cache-Control": "no-store"} {
		if res.Header.Get(k) != v {
			t.Error(k, res.Header.Get(k))
		}
	}

	// An answer that cannot be used keeps what was picked, except the sensitive box, and needs
	// no second password.
	bad := with(choice("", "client_1"), ticket(body))
	bad["role"] = nil
	bad.Set("sensitive", "yes")
	status, again, _ := postForm(t, noFollow, s.page, sameOrigin(), bad)
	if status != 400 || boxes(again, "asset") != "general client_1* client_2" || boxes(again, "role") != "reader writer" || boxes(again, "sensitive") != "yes" {
		t.Error("no role:", status, again)
	}
	unknown := with(choice("read", "client_9"), ticket(again))
	status, again, res = postForm(t, noFollow, s.page, sameOrigin(), unknown)
	if status != 400 || res.Header.Get("Location") != "" || strings.Contains(again, "client_9") {
		t.Error("an asset there is not:", status, again)
	}
	admin := with(choice("admin", "general"), ticket(again))
	status, again, res = postForm(t, noFollow, s.page, sameOrigin(), admin)
	if status != 400 || res.Header.Get("Location") != "" {
		t.Error("a role there is not:", status)
	}
	if status, _, _ := postForm(t, noFollow, s.page, sameOrigin(), with(choice("save", "client_1", "general"), ticket(again))); status != 303 {
		t.Error("the corrected answer:", status)
	}
}

// The ticket a dashboard session earned is worth nothing without the session.
func TestSessionTicketNeedsTheSession(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	session := d.login(t)
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}
	first := ticket(d.send(t, "", session, same, nil).body)
	if first == "" {
		t.Fatal("no ticket")
	}
	d.call("/logout", session, "")
	if got := d.send(t, "", session, sameOrigin(), with(choice("read"), first)); got.code != "" || got.status != 401 || !asksPassword(got) {
		t.Error("signed out, but approved:", got.status)
	}
	if got := d.send(t, "", "", sameOrigin(), with(choice("read"), ticket(d.send(t, "", d.login(t), same, nil).body))); got.code != "" || got.status != 401 {
		t.Error("without the cookie:", got.status)
	}
}
