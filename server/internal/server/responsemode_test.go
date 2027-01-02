package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/william-dwe/hivestash/server/internal/server"
)

// A browser carries a fragment along a redirect, and a form_post page holds the code in
// its body. Either could take it from this computer to another, so only an answer in the
// query may be approved without the password. Only metadata documents can ask for these.
func TestDashboardSessionOnlyForQueryResponses(t *testing.T) {
	var id string
	doc := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"client_id": id + r.URL.Path, "application_type": "native",
			"redirect_uris": []string{callback}, "response_modes": []string{"query", "fragment", "form_post"},
			"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"}})
	}))
	defer doc.Close()
	id = doc.URL
	fetch := retryablehttp.NewClient()
	fetch.HTTPClient, fetch.RetryMax, fetch.Logger = doc.Client(), 0, nil
	d := startDashboard(t, time.Hour, server.Config{MetadataClient: fetch})
	session := d.login(t)

	for name, extra := range map[string]string{"default": "", "query": "&response_mode=query"} {
		d.client = id + "/" + name + ".json" // a client may not reuse a PKCE challenge
		if page := d.send(t, extra, session, map[string]string{"Sec-Fetch-Site": "none"}, nil); asksPassword(page) {
			t.Error(name, "asks for the password")
		}
		if got := d.approve(t, extra, session, sameOrigin(), grant()); got.code == "" {
			t.Error(name, "not approved:", got.status, got.body)
		}
	}
	for _, mode := range []string{"fragment", "form_post"} {
		d.client = id + "/" + mode + ".json"
		extra := "&response_mode=" + mode
		page := d.send(t, extra, session, map[string]string{"Sec-Fetch-Site": "none"}, nil)
		if page.status != 200 || !asksPassword(page) || strings.Contains(page.body, signedInText) {
			t.Error(mode, "no password form:", page.status, page.body)
		}
		arrival := d.send(t, extra, "", map[string]string{"Sec-Fetch-Site": "cross-site"}, nil)
		if strings.Contains(arrival.body, "refresh") {
			t.Error(mode, "took the reload step for nothing")
		}
		inBody := grant()
		inBody.Set("response_mode", mode)
		for where, got := range map[string]answer{
			"in the address": d.send(t, extra, session, sameOrigin(), grant()),
			"in the body":    d.send(t, "", session, sameOrigin(), inBody),
			"once shown":     d.approve(t, "", session, sameOrigin(), inBody),
		} {
			if got.status != 401 || !asksPassword(got) || got.header.Get("Location") != "" ||
				strings.Contains(got.body, `name="code"`) {
				t.Error(mode, where, "answered without the password:", got.status, got.header.Get("Location"))
			}
		}
		got := d.typed(t, extra, session)
		if mode == "fragment" {
			to, _ := url.Parse(got.header.Get("Location"))
			if !strings.Contains(to.Fragment, "code=") {
				t.Error("fragment with the password:", got.status)
			}
		} else if !strings.Contains(got.body, `name="code"`) {
			t.Error("form_post with the password:", got.status)
		}
	}
}
