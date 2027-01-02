package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/secrets"
	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/templates"
)

func TestKeys(t *testing.T) {
	db, state := t.TempDir(), filepath.Join(t.TempDir(), "private.db")
	if err := templates.Init(db, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(db, "skills/tidy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(db, "skills/tidy/SKILL.md"), []byte("---\nname: tidy\ndescription: Made-up tidying\n---\nsweep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, db, "init", "-q")
	publish(t, db)
	config := server.Config{BaseURL: "http://127.0.0.1:1", Password: "correct horse battery", Database: state,
		Assets: assetsOf(db), Tools: server.Tools(db, filepath.Join(db, "none.sock"), "", "")}
	mcp, err := server.NewRouter(config)
	if err != nil {
		t.Fatal(err)
	}
	panel, err := server.NewAdminPanelRouter(server.AdminPanelConfig{Dir: db, Database: state, Password: config.Password,
		Approvals: approvals(db)})
	if err != nil {
		t.Fatal(err)
	}
	do := func(h http.Handler, method, path, token, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	_, out := do(panel, "POST", "/login", "", `{"password":"correct horse battery"}`)
	var in struct{ Session, Key string }
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		t.Fatal(out)
	}
	session := in.Session
	if code, _ := do(panel, "POST", "/keys", "guess", `{"name":"x","permission":"capture"}`); code != 401 {
		t.Error("made a key without signing in:", code)
	}
	if code, _ := do(panel, "POST", "/keys", session, `{"name":"x","permission":"root"}`); code != 400 {
		t.Error("made a key with an unknown permission:", code)
	}
	code, out := do(panel, "POST", "/keys", session, `{"name":"writer","roles":["writer"],"assets":["general"]}`)
	if code != 200 || json.Unmarshal([]byte(out), &in) != nil || in.Key == "" {
		t.Fatal(code, out)
	}
	if len(secrets.Scan([]byte("here "+in.Key))) == 0 {
		t.Error("the secret scan misses a key")
	}
	search := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search","arguments":{"query":"sweep"}}}`
	code, out = do(mcp, "POST", "/mcp", in.Key, search)
	if code != 200 || !strings.Contains(out, "may only save") {
		t.Error("a save-only key searched:", code, out)
	}
	if code, _ := do(mcp, "POST", "/mcp", in.Key+"A", search); code != 401 {
		t.Error("wrong key accepted:", code)
	}

	_, out = do(panel, "GET", "/agents", session, "")
	var list []struct {
		Client, Name string
		Key          bool
		Scopes       []string
	}
	if json.Unmarshal([]byte(out), &list) != nil || len(list) != 1 || !list[0].Key || list[0].Name != "writer" || !strings.Contains(out, in.Key) {
		t.Fatal(out)
	}
	id := list[0].Client
	do(panel, "POST", "/permission", session, `{"client":"`+id+`","permission":"capture"}`)
	if code, out := do(mcp, "POST", "/mcp", in.Key, search); code != 200 || strings.Contains(out, "may only save") {
		t.Error("new permission not applied:", code, out)
	}
	public := config
	public.BaseURL, public.Public = "https://example.com", true
	open, err := server.NewRouter(public)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := do(open, "POST", "/mcp", in.Key, search); code != 401 {
		t.Error("key accepted on the public address:", code)
	}
	do(panel, "POST", "/revoke", session, `{"client":"`+id+`"}`)
	if code, _ := do(mcp, "POST", "/mcp", in.Key, search); code != 401 {
		t.Error("revoked key accepted:", code)
	}
	if code, out := do(panel, "GET", "/pages?kind=skill", session, ""); code != 200 || !strings.Contains(out, "tidy") {
		t.Error("skills:", code, out)
	}
	if code, out := do(panel, "GET", "/page?id=skill-tidy", session, ""); code != 200 || !strings.Contains(out, "sweep") {
		t.Error("skill page:", code, out)
	}
}
