package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/templates"
)

func TestPanelNeedsTheOwner(t *testing.T) {
	db := t.TempDir()
	if err := templates.Init(db, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	page := "---\nid: ledger\ntitle: Ledger\naliases: [Cash Book]\nasset: general\nsensitivity: sensitive\ndomain: projects\n---\nlighthouse money\n"
	if err := os.WriteFile(filepath.Join(db, "wiki/projects/ledger.md"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := server.NewAdminPanelRouter(server.AdminPanelConfig{Dir: db, Password: "correct horse battery"})
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, session, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != "" {
			r.Header.Set("Authorization", "Bearer "+session)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	for _, path := range []string{"/pages?kind=wiki", "/page?id=ledger", "/agents"} {
		for _, session := range []string{"", "guess"} {
			if code, out := do("GET", path, session, ""); code != http.StatusUnauthorized || strings.Contains(out, "lighthouse") {
				t.Error(path, code, out)
			}
		}
	}
	code, out := do("POST", "/login", "", `{"password":"correct horse battery"}`)
	var in struct{ Session string }
	if code != 200 || json.Unmarshal([]byte(out), &in) != nil || in.Session == "" {
		t.Fatal(code, out)
	}
	if code, out := do("GET", "/pages?kind=wiki&q=lighthouse", in.Session, ""); code != 200 || !strings.Contains(out, "Ledger") {
		t.Error("search:", code, out)
	}
	if code, out := do("GET", "/pages?kind=wiki", in.Session, ""); code != 200 || !strings.Contains(out, `"aliases":["Cash Book"]`) {
		t.Error("aliases, which links may use:", code, out)
	}
	if code, out := do("GET", "/page?id=ledger", in.Session, ""); code != 200 || !strings.Contains(out, "lighthouse money") {
		t.Error("read:", code, out)
	}
	do("POST", "/logout", in.Session, "")
	if code, _ := do("GET", "/pages?kind=wiki", in.Session, ""); code != 401 {
		t.Error("still signed in after logout:", code)
	}
	for range 5 {
		do("POST", "/login", "", `{"password":"wrong"}`)
	}
	if code, _ := do("POST", "/login", "", `{"password":"correct horse battery"}`); code != 429 {
		t.Error("no lockout:", code)
	}
}
