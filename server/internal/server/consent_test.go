package server_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/server"
)

const consentCallback = "https://agent.example/cb"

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

// checked returns the roles the page offers, and those that are ticked.
func checked(page string) (offered, picked string) {
	var values, on []string
	for _, in := range inputs(page, "role") {
		v := value.FindStringSubmatch(in)[1]
		values = append(values, v)
		if strings.Contains(in, " checked") {
			on = append(on, v)
		}
	}
	return strings.Join(values, " "), strings.Join(on, " ")
}

// consentPage gets the consent page, or posts the owner's answer if form is not nil.
func consentPage(t *testing.T, c *http.Client, page string, form url.Values) (status int, body, location string) {
	t.Helper()
	res, err := c.Get(page)
	if form != nil {
		res, err = c.PostForm(page, form)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b), res.Header.Get("Location")
}

func TestConsentPageChoices(t *testing.T) {
	base := start(t, server.Config{})
	address := base + "/authorize?" + query(base, register(t, base, consentCallback), consentCallback).Encode()
	_, first, _ := consentPage(t, noFollow, address, nil)
	_, page, _ := consentPage(t, noFollow, address, url.Values{"password": {password}})
	for _, text := range []string{"Step 1 of 2", "test", consentCallback, "Approve only if you started this connection."} {
		if !strings.Contains(first, text) {
			t.Error("the first step does not say", text)
		}
	}
	for _, text := range []string{"Step 2 of 2", "test", consentCallback, "Roles", "Reader", "Search and read", "Writer", "Add notes", "Assets",
		"Include sensitive notes", "The agent's model provider will receive them."} {
		if !strings.Contains(page, text) {
			t.Error("does not say", text)
		}
	}
	if strings.Contains(strings.ToLower(page), "edit notes") {
		t.Error("says that a writer edits, which nothing allows yet")
	}
	if offered, _ := checked(page); offered != "reader writer" {
		t.Error("offers", offered)
	}
	if box := inputs(page, "sensitive"); len(box) != 1 || strings.Contains(box[0], "checked") {
		t.Error("sensitive box:", box)
	}
	if len(inputs(first, "password")) != 1 || len(inputs(first, "role")) != 0 {
		t.Error("the first step is the password alone:", first)
	}
}

// Both roles are ticked, unless the app asks to read and for nothing that writes.
func TestConsentPagePreselects(t *testing.T) {
	base := start(t, server.Config{})
	client := register(t, base, consentCallback)
	const both = "reader writer"
	for scope, want := range map[string]string{
		"": both, "offline_access": both, "save": both, "capture": both, "maintain": both,
		"read capture": both, "read save": both, "read maintain": both,
		"read": "reader", "read offline_access": "reader",
	} {
		q := query(base, client, consentCallback)
		q.Set("scope", scope)
		status, page, _ := consentPage(t, noFollow, base+"/authorize?"+q.Encode(), url.Values{"password": {password}})
		if _, picked := checked(page); picked != want {
			t.Errorf("asked for %q: picked %q, want %q (%d)", scope, picked, want, status)
		}
	}
}

func TestPublicConsentPage(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)
	h, err := server.NewRouter(server.Config{BaseURL: srv.URL, Password: password, Public: true})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	res, err := srv.Client().Post(srv.URL+"/register", "application/json", strings.NewReader(`{"redirect_uris":["`+consentCallback+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID string `json:"client_id"`
	}
	err = json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	address := srv.URL + "/authorize?" + query(srv.URL, out.ID, consentCallback).Encode()
	_, first, _ := consentPage(t, srv.Client(), address, nil)
	status, page, _ := consentPage(t, srv.Client(), address, url.Values{"password": {password}})
	if offered, picked := checked(page); offered != "reader writer" || picked != "reader writer" {
		t.Error(status, offered, picked)
	}
	if strings.Contains(page, "sensitive") {
		t.Error("a public page offers sensitive notes")
	}
	if len(inputs(first, "password")) != 1 {
		t.Error("no password field")
	}
}
