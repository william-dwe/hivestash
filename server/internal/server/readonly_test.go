package server_test

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/templates"
)

// knowledgeBase makes a hivestash-db with one normal and one sensitive page, and a committer for it.
func knowledgeBase(t *testing.T) (db, socket string) {
	t.Helper()
	db = t.TempDir()
	if err := templates.Init(db, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	for name, sensitivity := range map[string]string{"open": "normal", "ledger": "sensitive"} {
		page := "---\nid: " + name + "\ntitle: " + name + "\nasset: general\nsensitivity: " + sensitivity + "\ndomain: projects\n---\nlighthouse " + name + "\n"
		if err := os.WriteFile(filepath.Join(db, "wiki/projects", name+".md"), []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, db, "init", "-q")
	socket = filepath.Join(t.TempDir(), "c.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	writer := &http.Server{Handler: committer(t, db)}
	go writer.Serve(l)
	t.Cleanup(func() { writer.Close() })
	return db, socket
}

// reads reports whether tok can use all three reading tools, and whether it was shown the sensitive page.
func reads(t *testing.T, base string, tok map[string]any) (all, sensitive bool) {
	t.Helper()
	_, rules := call(t, base, tok, "get_rules", map[string]any{})
	found, search := call(t, base, tok, "search", map[string]any{"query": "lighthouse"})
	_, page := call(t, base, tok, "read_page", map[string]any{"page": "open"})
	_, hidden := call(t, base, tok, "read_page", map[string]any{"page": "ledger"})
	if strings.Contains(found, "ledger") != hidden {
		t.Error("search and read_page disagree on the sensitive page:", found)
	}
	return rules && search && page, hidden
}

func capture(t *testing.T, base string, tok map[string]any) (string, bool) {
	t.Helper()
	return call(t, base, tok, "capture", map[string]any{"text": "a new note", "source": "chat", "sensitivity": "normal"})
}

// readOnly checks that tok reads, and that capture is refused and writes nothing.
func readOnly(t *testing.T, base, db string, tok map[string]any, sensitive bool) {
	t.Helper()
	if all, shown := reads(t, base, tok); !all || shown != sensitive {
		t.Error("reading: all", all, "sensitive", shown, "want sensitive", sensitive)
	}
	if out, ok := capture(t, base, tok); ok || !strings.Contains(out, "read-only") {
		t.Error("capture was not refused:", ok, out)
	}
	if notes, _ := filepath.Glob(filepath.Join(db, "inbox", "*.md")); len(notes) != 0 {
		t.Error("a note was written:", notes)
	}
}

func TestReadOnlySignIn(t *testing.T) {
	db, socket := knowledgeBase(t)
	config := server.Config{Database: filepath.Join(t.TempDir(), "signin.db"), Assets: assetsOf(db), Tools: server.Tools(db, socket, "", "")}
	srv := httptest.NewUnstartedServer(nil)
	config.BaseURL, config.Password = "http://"+srv.Listener.Addr().String(), password
	current, err := server.NewRouter(config)
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { current.ServeHTTP(w, r) })
	srv.Start()
	defer srv.Close()
	base := srv.URL

	for _, sensitive := range []bool{false, true} {
		client, tok := agent(t, base, "read", sensitive)
		readOnly(t, base, db, tok, sensitive)

		renew := url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {tok["refresh_token"].(string)}}
		more := []string{"capture", "save", "maintain", "read capture", "read maintain", "read offline_access capture", "admin"}
		if !sensitive {
			more = append(more, "read sensitive", "sensitive")
		}
		for _, scope := range more {
			renew.Set("scope", scope)
			if status, out := token(t, base, renew); status != 400 || out["error"] != "invalid_scope" || out["access_token"] != nil {
				t.Error("renewal asking for", scope, "got", status, out)
			}
		}
		// A plain renewal, before and after a restart, is still read-only.
		renew.Del("scope")
		for range 2 {
			status, out := token(t, base, renew)
			if status != 200 {
				t.Fatal("renewal:", status, out)
			}
			readOnly(t, base, db, out, sensitive)
			renew.Set("refresh_token", out["refresh_token"].(string))
			if current, err = server.NewRouter(config); err != nil {
				t.Fatal(err)
			}
		}
		renew.Set("scope", "capture")
		if status, out := token(t, base, renew); status == 200 {
			t.Error("a renewed grant turned into more:", out)
		}
	}

	// What the client asks for never adds to what the owner picked.
	redirect := "https://agent.example/cb"
	client := register(t, base, redirect)
	q := query(base, client, redirect)
	q.Set("scope", "read capture maintain save offline_access")
	res, err := noFollow.PostForm(base+"/authorize?"+q.Encode(), url.Values{"password": {password}, "grant": {"read"}, "asset": {"general"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	loc, _ := url.Parse(res.Header.Get("Location"))
	status, out := token(t, base, url.Values{"grant_type": {"authorization_code"}, "client_id": {client},
		"code": {loc.Query().Get("code")}, "redirect_uri": {redirect}, "code_verifier": {verifier}})
	if status != 200 || out["scope"] != "read offline_access" {
		t.Fatal(status, out)
	}
	readOnly(t, base, db, out, false)

	// An unknown permission approves nothing.
	for _, grant := range []string{"admin", "Read", "read capture", ""} {
		res, err := noFollow.PostForm(base+"/authorize?"+query(base, client, redirect).Encode(),
			url.Values{"password": {password}, "grant": {grant}})
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 400 || res.Header.Get("Location") != "" {
			t.Errorf("approved %q: %d", grant, res.StatusCode)
		}
	}

	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"} {
		res, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if !strings.Contains(string(b), `"read"`) {
			t.Error(path, "does not name read:", string(b))
		}
	}
}

func TestReadOnlyKeys(t *testing.T) {
	db, socket := knowledgeBase(t)
	state := filepath.Join(t.TempDir(), "private.db")
	base := start(t, server.Config{Database: state, Assets: assetsOf(db), Tools: server.Tools(db, socket, "", "")})
	panel, err := server.NewAdminPanelRouter(server.AdminPanelConfig{Dir: db, Database: state, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	var session string
	do := func(path, body string) (int, string) {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+session)
		w := httptest.NewRecorder()
		panel.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	var in struct{ Session, Key string }
	_, out := do("/login", `{"password":"`+password+`"}`)
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		t.Fatal(out)
	}
	session = in.Session
	key := func(name, permission string, sensitive string) map[string]any {
		code, out := do("/keys", `{"name":"`+name+`","assets":["general"],"permission":"`+permission+`","sensitive":`+sensitive+`}`)
		if code != 200 || json.Unmarshal([]byte(out), &in) != nil {
			t.Fatal(code, out)
		}
		return map[string]any{"access_token": in.Key}
	}
	readOnly(t, base, db, key("plain", "read", "false"), false)
	readOnly(t, base, db, key("trusted", "read", "true"), true)

	writer := key("writer", "capture", "false")
	r := httptest.NewRequest("GET", "/agents", nil)
	r.Header.Set("Authorization", "Bearer "+session)
	w := httptest.NewRecorder()
	panel.ServeHTTP(w, r)
	var list []struct{ Client, Name string }
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(w.Body)
	}
	var id string
	for _, a := range list {
		if a.Name == "writer" {
			id = a.Client
		}
	}
	set := func(permission string, sensitive string) int {
		code, _ := do("/permission", `{"client":"`+id+`","assets":["general"],"permission":"`+permission+`","sensitive":`+sensitive+`}`)
		return code
	}

	if code := set("read", "false"); code != 200 {
		t.Fatal("to read-only:", code)
	}
	readOnly(t, base, db, writer, false)
	if code := set("read", "true"); code != 200 {
		t.Fatal("to read-only with sensitive:", code)
	}
	readOnly(t, base, db, writer, true)
	for _, bad := range []string{"admin", "Read", "read capture", "write", ""} {
		if code := set(bad, "false"); code != 400 {
			t.Errorf("set %q: %d", bad, code)
		}
		if code, _ := do("/keys", `{"name":"x","permission":"`+bad+`"}`); code != 400 {
			t.Errorf("made a key with %q: %d", bad, code)
		}
	}
	readOnly(t, base, db, writer, true) // a refused change changes nothing
	if code := set("capture", "false"); code != 200 {
		t.Fatal("to read and write:", code)
	}
	if out, ok := capture(t, base, writer); !ok {
		t.Error("read and write could not save:", out)
	}
	if all, shown := reads(t, base, writer); !all || shown {
		t.Error("read and write:", all, shown)
	}
}

func TestPublicReadOnlyNeverShowsSensitive(t *testing.T) {
	db, socket := knowledgeBase(t)
	const address = "https://hivestash.example.com" // as behind a proxy that ends TLS
	h, err := server.NewRouter(server.Config{BaseURL: address, Public: true, Password: password, Assets: assetsOf(db), Tools: server.Tools(db, socket, "", "")})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	redirect := "https://agent.example/cb"
	client := register(t, srv.URL, redirect)
	res, err := noFollow.PostForm(srv.URL+"/authorize?"+query(address, client, redirect).Encode(),
		url.Values{"password": {password}, "grant": {"read"}, "asset": {"general"}, "sensitive": {"yes"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	loc, _ := url.Parse(res.Header.Get("Location"))
	status, tok := token(t, srv.URL, url.Values{"grant_type": {"authorization_code"}, "client_id": {client},
		"code": {loc.Query().Get("code")}, "redirect_uri": {redirect}, "code_verifier": {verifier}})
	if status != 200 {
		t.Fatal(status, tok)
	}
	readOnly(t, srv.URL, db, tok, false)
}
