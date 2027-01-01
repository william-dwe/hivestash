package server_test

import (
	"io"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/william-dwe/hivestash/server/internal/server"
)

var input = regexp.MustCompile(`<input[^>]*>`)

// inputs returns the page's inputs of one name.
func inputs(page, name string) (all []string) {
	for _, in := range input.FindAllString(page, -1) {
		if strings.Contains(in, `name="`+name+`"`) {
			all = append(all, in)
		}
	}
	return all
}

var value = regexp.MustCompile(`value="([^"]*)"`)

// checked returns the permissions the page offers, and the one that is picked.
func checked(page string) (offered, picked string) {
	var values, on []string
	for _, in := range inputs(page, "grant") {
		v := value.FindStringSubmatch(in)[1]
		values = append(values, v)
		if strings.Contains(in, " checked") {
			on = append(on, v)
		}
	}
	return strings.Join(values, " "), strings.Join(on, " ")
}

func TestConsentPageChoices(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	for name, session := range map[string]string{"signed out": "", "signed in": d.login(t)} {
		page := d.send(t, "", session, map[string]string{"Sec-Fetch-Site": "same-origin"}, nil)
		for _, text := range []string{"Access", "What the agent may do with your notes.", "Read only", "Searches and reads notes.",
			"Read and write", "Also adds new notes.", "Include sensitive notes", "The agent's model provider will receive them."} {
			if !strings.Contains(page.body, text) {
				t.Error(name, "does not say", text)
			}
		}
		if offered, _ := checked(page.body); offered != "read capture" {
			t.Error(name, "offers", offered)
		}
		if box := inputs(page.body, "sensitive"); len(box) != 1 || strings.Contains(box[0], "checked") {
			t.Error(name, "sensitive box:", box)
		}
		if asksPassword(page) != (session == "") {
			t.Error(name, "password field:", asksPassword(page))
		}
		if strings.Contains(page.body, "<script") {
			t.Error("the page has a script")
		}
	}
}

// Read and write is picked, unless the app asks to read and for nothing that writes.
func TestConsentPagePreselects(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	for scope, want := range map[string]string{
		"": "capture", "offline_access": "capture", "save": "capture", "capture": "capture", "maintain": "capture",
		"read capture": "capture", "read save": "capture", "read maintain": "capture",
		"read": "read", "read offline_access": "read",
	} {
		q := query(d.base, d.client, callback)
		q.Set("scope", scope)
		res, err := noFollow.Get(d.base + "/authorize?" + q.Encode())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if _, picked := checked(string(b)); picked != want {
			t.Errorf("asked for %q: picked %q, want %q (%d)", scope, picked, want, res.StatusCode)
		}
	}
}

// A page shown again keeps what the owner picked, whatever the app asked for.
func TestConsentPageKeepsTheChoice(t *testing.T) {
	d := startDashboard(t, time.Hour, server.Config{})
	session := d.login(t)
	send := func(name, asked, session, password, grant string, status int, want string) {
		t.Helper()
		form := url.Values{"grant": {grant}, "sensitive": {"yes"}}
		if password != "" {
			form.Set("password", password)
		}
		got := d.send(t, asked, session, sameOrigin(), form)
		if _, picked := checked(got.body); got.status != status || picked != want || got.code != "" {
			t.Errorf("%s: %d, picked %q, want %d and %q", name, got.status, picked, status, want)
		}
		// Sensitive notes are ticked anew each time: any site can post this form.
		if box := inputs(got.body, "sensitive"); len(box) != 1 || strings.Contains(box[0], "checked") {
			t.Error(name, "sensitive box:", box)
		}
	}
	send("no password", "", "", "", "read", 401, "read")
	send("wrong password", "", "", "wrong password!", "read", 401, "read")
	send("wrong password, app asks to read", "&scope=read", "", "wrong password!", "capture", 401, "capture")
	// Never another permission in place of one the page does not offer.
	send("save", "", "", "wrong password!", "save", 401, "")
	send("unknown", "", session, "", "admin", 400, "")
	for range 5 {
		d.send(t, "", "", sameOrigin(), url.Values{"grant": {"read"}, "password": {"wrong password!"}})
	}
	send("locked out", "", "", password, "read", 429, "read")
}

func TestPublicConsentPage(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)
	h, err := server.NewRouter(server.Config{BaseURL: srv.URL, Password: password, Public: true})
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
	res, err = srv.Client().Get(srv.URL + "/authorize?" + query(srv.URL, out.ID, callback).Encode())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if offered, picked := checked(string(b)); offered != "read capture" || picked != "capture" {
		t.Error(res.StatusCode, offered, picked)
	}
	if strings.Contains(string(b), "sensitive") {
		t.Error("a public page offers sensitive notes")
	}
}
