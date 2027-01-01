package server_test

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/templates"
)

// The first version with agent keys made this table, without a token column.
const firstKeyTable = `CREATE TABLE IF NOT EXISTS keys(id TEXT PRIMARY KEY, name TEXT, hash TEXT UNIQUE, scopes TEXT,
	created INTEGER, used INTEGER NOT NULL DEFAULT 0)`

func TestKeysFromFirstVersion(t *testing.T) {
	const oldKey = "hsk_made-by-the-first-version"
	dir, state := t.TempDir(), filepath.Join(t.TempDir(), "private.db")
	if err := templates.Init(dir, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", state+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(firstKeyTable); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(oldKey))
	if _, err := raw.Exec("INSERT INTO keys(id, name, hash, scopes, created, used) VALUES('key-old', 'old', ?, '[\"capture\"]', 1700000000, 1700000060)",
		hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	// Everything the first version stored, for every key.
	stored := func() string {
		t.Helper()
		var s string
		if err := raw.QueryRow(`SELECT group_concat(concat_ws('|', id, name, hash, scopes, created, used), char(10))
			FROM (SELECT * FROM keys ORDER BY id)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	const password = "correct horse battery"
	open := func() http.Handler {
		t.Helper()
		h, err := server.NewRouter(server.Config{BaseURL: "http://127.0.0.1:1", Password: password, Database: state,
			Tools: server.Tools(dir, filepath.Join(dir, "none.sock"), "")})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	before := stored()
	mcp := open()
	if after := stored(); after != before {
		t.Errorf("opening changed the keys:\n%s\nto:\n%s", before, after)
	}
	panel, err := server.NewAdminPanelRouter(server.AdminPanelConfig{Dir: dir, Database: state, Password: password})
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
	_, out := do(panel, "POST", "/login", "", `{"password":"`+password+`"}`)
	var in struct{ Session, Key string }
	if err := json.Unmarshal([]byte(out), &in); err != nil || in.Session == "" {
		t.Fatal(out)
	}
	// The value of each listed key, by name.
	list := func() map[string]string {
		t.Helper()
		code, out := do(panel, "GET", "/agents", in.Session, "")
		var agents []struct{ Name, Token string }
		if err := json.Unmarshal([]byte(out), &agents); code != 200 || err != nil {
			t.Errorf("list: %d %s", code, out)
		}
		found := map[string]string{}
		for _, a := range agents {
			found[a.Name] = a.Token
		}
		return found
	}
	signsIn := func(h http.Handler, key string) {
		t.Helper()
		if code, out := do(h, "POST", "/mcp", key, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); code != 200 {
			t.Errorf("a key was refused: %d %s", code, out)
		}
	}

	if value, ok := list()["old"]; !ok || value != "" {
		t.Errorf("old key: listed %v, value %q", ok, value)
	}
	signsIn(mcp, oldKey)
	code, out := do(panel, "POST", "/keys", in.Session, `{"name":"new","permission":"capture"}`)
	if err := json.Unmarshal([]byte(out), &in); code != 200 || err != nil || in.Key == "" {
		t.Fatalf("create: %d %s", code, out)
	}

	before = stored()
	again := open()
	if after := stored(); after != before {
		t.Errorf("opening again changed the keys:\n%s\nto:\n%s", before, after)
	}
	if keys := list(); len(keys) != 2 || keys["old"] != "" || keys["new"] != in.Key {
		t.Errorf("after opening again: %d keys, the new one reads back: %v", len(keys), keys["new"] == in.Key)
	}
	signsIn(again, oldKey)
	signsIn(again, in.Key)
}
