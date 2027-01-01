package server_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/server"
)

const password = "correct horse battery"

var (
	verifier  = strings.Repeat("v", 50)
	challenge = func() string {
		s := sha256.Sum256([]byte(verifier))
		return base64.RawURLEncoding.EncodeToString(s[:])
	}()
	noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

func start(t *testing.T, c server.Config) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	c.BaseURL, c.Password = "http://"+srv.Listener.Addr().String(), password
	if c.Tools == nil {
		c.Tools = identify
	}
	h, err := server.NewRouter(c)
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.URL
}

func register(t *testing.T, base, redirect string) string {
	t.Helper()
	res, err := http.Post(base+"/register", "application/json",
		strings.NewReader(`{"client_name":"test","redirect_uris":["`+redirect+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		ID string `json:"client_id"`
	}
	json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != 201 {
		t.Fatalf("register: %d", res.StatusCode)
	}
	return out.ID
}

func query(base, client, redirect string) url.Values {
	return url.Values{
		"response_type": {"code"}, "client_id": {client}, "redirect_uri": {redirect},
		"state": {"state-12345678"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
		"resource": {base + "/mcp"},
	}
}

func approve(t *testing.T, base string, q url.Values, pw string) (int, url.Values) {
	t.Helper()
	res, err := noFollow.PostForm(base+"/authorize?"+q.Encode(), url.Values{"password": {pw}, "grant": {"capture"}})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	loc, _ := url.Parse(res.Header.Get("Location"))
	return res.StatusCode, loc.Query()
}

func token(t *testing.T, base string, form url.Values) (int, map[string]any) {
	t.Helper()
	res, err := http.PostForm(base+"/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// identify is a tool for these tests only: it says which client and scopes a token has.
func identify(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "identify"}, func(_ context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		text := req.Extra.TokenInfo.UserID + " " + strings.Join(req.Extra.TokenInfo.Scopes, " ")
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})
}

func callIdentify(t *testing.T, base, access string) string {
	t.Helper()
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: base + "/mcp", HTTPClient: &http.Client{Transport: bearer(access)}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "identify"})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

// signIn runs the whole flow and checks refresh token rotation.
func signIn(t *testing.T, base, client, redirect string) {
	t.Helper()
	status, got := approve(t, base, query(base, client, redirect), password)
	if got.Get("code") == "" || got.Get("iss") != base {
		t.Fatalf("authorize: %d %v", status, got)
	}
	exchange := url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "code": {got.Get("code")},
		"redirect_uri": {redirect}, "code_verifier": {verifier}, "resource": {base + "/mcp"}}
	status, out := token(t, base, exchange)
	if status != 200 {
		t.Fatalf("token: %d %v", status, out)
	}
	access, refresh := out["access_token"].(string), out["refresh_token"].(string)
	if text := callIdentify(t, base, access); !strings.Contains(text, client) || !strings.Contains(text, "capture") {
		t.Fatal(text)
	}
	renew := url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {refresh}}
	status, out = token(t, base, renew)
	if status != 200 || out["refresh_token"] == refresh {
		t.Fatalf("refresh: %d %v", status, out)
	}
	callIdentify(t, base, out["access_token"].(string))
	if status, _ = token(t, base, renew); status == 200 {
		t.Fatal("a used refresh token was accepted again")
	}
}

func TestRegisteredClient(t *testing.T) {
	base := start(t, server.Config{})
	for _, redirect := range []string{"http://127.0.0.1:4567/callback", "http://localhost:4567/callback", "https://agent.example/cb"} {
		signIn(t, base, register(t, base, redirect), redirect)
	}
}

func TestManualClient(t *testing.T) {
	base := start(t, server.Config{ClientID: "by-hand", ClientRedirect: "https://agent.example/cb"})
	signIn(t, base, "by-hand", "https://agent.example/cb")
}

func TestMetadataDocumentClient(t *testing.T) {
	var id string
	doc := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"client_id": id, "client_name": "doc",
			"redirect_uris": []string{"https://agent.example/cb"}, "token_endpoint_auth_method": "none",
			"grant_types": []string{"authorization_code", "refresh_token"}})
	}))
	defer doc.Close()
	id = doc.URL + "/client.json"
	fetch := retryablehttp.NewClient()
	fetch.HTTPClient, fetch.RetryMax, fetch.Logger = doc.Client(), 0, nil
	signIn(t, start(t, server.Config{MetadataClient: fetch}), id, "https://agent.example/cb")

	// The real fetcher must refuse a document on a private address.
	base := start(t, server.Config{})
	if _, got := approve(t, base, query(base, id, "https://agent.example/cb"), password); got.Get("code") != "" {
		t.Fatal("fetched a metadata document from loopback")
	}
}

// The shape of Claude Code's document: a native app that lists localhost without a port.
func TestNativeMetadataDocument(t *testing.T) {
	var id string
	var redirects []string
	doc := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]any{"client_id": id + r.URL.Path, "application_type": "native",
			"redirect_uris": redirects, "token_endpoint_auth_method": "none",
			"grant_types": []string{"authorization_code", "refresh_token"}})
	}))
	defer doc.Close()
	id = doc.URL
	fetch := retryablehttp.NewClient()
	fetch.HTTPClient, fetch.RetryMax, fetch.Logger = doc.Client(), 0, nil
	base := start(t, server.Config{MetadataClient: fetch})

	redirects = []string{"http://localhost/callback", "http://127.0.0.1/callback"}
	signIn(t, base, id+"/native.json", "http://localhost:55457/callback")

	for _, bad := range []string{"http://evil.example/cb", "http://localhost.evil.example/cb"} {
		redirects = []string{bad}
		if _, got := approve(t, base, query(base, id+"/bad.json", bad), password); got.Get("code") != "" {
			t.Error("accepted " + bad)
		}
	}
}

func TestRefusals(t *testing.T) {
	base := start(t, server.Config{})
	redirect := "https://agent.example/cb"
	client := register(t, base, redirect)
	for name, change := range map[string]func(url.Values){
		"no PKCE":        func(q url.Values) { q.Del("code_challenge"); q.Del("code_challenge_method") },
		"plain PKCE":     func(q url.Values) { q.Set("code_challenge_method", "plain") },
		"other resource": func(q url.Values) { q.Set("resource", "https://other.example/mcp") },
		"other redirect": func(q url.Values) { q.Set("redirect_uri", "https://evil.example/cb") },
	} {
		q := query(base, client, redirect)
		change(q)
		if _, got := approve(t, base, q, password); got.Get("code") != "" {
			t.Error(name + ": issued a code")
		}
	}
	for _, r := range []string{"http://evil.example/cb", "javascript://x"} {
		res, err := http.Post(base+"/register", "application/json", strings.NewReader(`{"redirect_uris":["`+r+`"]}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 400 {
			t.Error("registered " + r)
		}
	}
	res, err := http.Post(base+"/mcp", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if res.StatusCode != 401 || !strings.Contains(res.Header.Get("WWW-Authenticate"), "oauth-protected-resource") {
		t.Error("mcp without a token:", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
	for range 5 {
		if status, _ := approve(t, base, query(base, client, redirect), "wrong password!"); status != 401 {
			t.Fatal("wrong password:", status)
		}
	}
	if status, got := approve(t, base, query(base, client, redirect), password); status != 429 || got.Get("code") != "" {
		t.Error("not locked out:", status)
	}
}

// current-password lets a browser fill the owner password, so a stray double click could approve.
func TestConsentPageAsksBrowserNotToFillPassword(t *testing.T) {
	base := start(t, server.Config{})
	redirect := "https://agent.example/cb"
	res, err := http.Get(base + "/authorize?" + query(base, register(t, base, redirect), redirect).Encode())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	page, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	const field = `<input type="password" name="password" required autocomplete="new-password">`
	if !strings.Contains(string(page), field) {
		t.Errorf("status %d, no %s in:\n%s", res.StatusCode, field, page)
	}
}
