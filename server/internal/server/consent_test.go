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
	_, page, _ := consentPage(t, noFollow, base+"/authorize?"+query(base, register(t, base, consentCallback), consentCallback).Encode(), nil)
	for _, text := range []string{"Access", "What the agent may do with your notes.", "Read only", "Searches and reads notes.",
		"Read and write", "Also adds new notes.", "Include sensitive notes", "The agent's model provider will receive them."} {
		if !strings.Contains(page, text) {
			t.Error("does not say", text)
		}
	}
	if offered, _ := checked(page); offered != "read capture" {
		t.Error("offers", offered)
	}
	if box := inputs(page, "sensitive"); len(box) != 1 || strings.Contains(box[0], "checked") {
		t.Error("sensitive box:", box)
	}
	if len(inputs(page, "password")) != 1 {
		t.Error("no password field")
	}
	if strings.Contains(page, "<script") {
		t.Error("the page has a script")
	}
}

// Read and write is picked, unless the app asks to read and for nothing that writes.
func TestConsentPagePreselects(t *testing.T) {
	base := start(t, server.Config{})
	client := register(t, base, consentCallback)
	for scope, want := range map[string]string{
		"": "capture", "offline_access": "capture", "save": "capture", "capture": "capture", "maintain": "capture",
		"read capture": "capture", "read save": "capture", "read maintain": "capture",
		"read": "read", "read offline_access": "read",
	} {
		q := query(base, client, consentCallback)
		q.Set("scope", scope)
		status, page, _ := consentPage(t, noFollow, base+"/authorize?"+q.Encode(), nil)
		if _, picked := checked(page); picked != want {
			t.Errorf("asked for %q: picked %q, want %q (%d)", scope, picked, want, status)
		}
	}
}

// A page shown again keeps what the owner picked, whatever the app asked for.
func TestConsentPageKeepsTheChoice(t *testing.T) {
	base := start(t, server.Config{})
	client := register(t, base, consentCallback)
	send := func(name, asked, pw, grant string, status int, want string) {
		t.Helper()
		got, page, location := consentPage(t, noFollow, base+"/authorize?"+query(base, client, consentCallback).Encode()+asked,
			url.Values{"password": {pw}, "grant": {grant}, "sensitive": {"yes"}})
		if _, picked := checked(page); got != status || picked != want || location != "" {
			t.Errorf("%s: %d, picked %q, want %d and %q", name, got, picked, status, want)
		}
		// Sensitive notes are ticked anew each time: any site can post this form.
		if box := inputs(page, "sensitive"); len(box) != 1 || strings.Contains(box[0], "checked") {
			t.Error(name, "sensitive box:", box)
		}
	}
	send("wrong password", "", "wrong password!", "read", 401, "read")
	send("wrong password, app asks to read", "&scope=read", "wrong password!", "capture", 401, "capture")
	// Never another permission in place of one the page does not offer.
	send("save", "", "wrong password!", "save", 401, "")
	send("unknown", "", password, "admin", 400, "")
	for range 5 {
		consentPage(t, noFollow, base+"/authorize?"+query(base, client, consentCallback).Encode(),
			url.Values{"password": {"wrong password!"}, "grant": {"read"}})
	}
	send("locked out", "", password, "read", 429, "read")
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
	status, page, _ := consentPage(t, srv.Client(), srv.URL+"/authorize?"+query(srv.URL, out.ID, consentCallback).Encode(), nil)
	if offered, picked := checked(page); offered != "read capture" || picked != "capture" {
		t.Error(status, offered, picked)
	}
	if strings.Contains(page, "sensitive") {
		t.Error("a public page offers sensitive notes")
	}
	if len(inputs(page, "password")) != 1 {
		t.Error("no password field")
	}
}
