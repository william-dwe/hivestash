package server_test

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/templates"
)

func TestVerifyAndRaw(t *testing.T) {
	db := t.TempDir()
	if err := templates.Init(db, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		p := filepath.Join(db, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const page = "wiki/projects/lamp.md"
	write(page, "---\nid: 01J0000000000000000000000A\ntitle: Lamp\nverification_status: unverified\nsensitivity: normal\n---\nA lamp.\n")
	raw := "raw/" + strings.Repeat("ab", 32)
	write(raw+".md", "# Lamp notes\nbulbs\n")
	write(raw+".meta.json", `{"captures":[{"source":"chat","author":"tester","date":"2030-01-02","sensitivity":"normal"}]}`)
	git(t, db, "init", "-q")

	socket := filepath.Join(t.TempDir(), "c.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	writer := &http.Server{Handler: server.NewCommitterRouter(db, false, "")}
	go writer.Serve(l)
	defer writer.Close()
	panel, err := server.NewAdminPanelRouter(server.AdminPanelConfig{Dir: db, Password: password, Socket: socket})
	if err != nil {
		t.Fatal(err)
	}
	session := ""
	do := func(method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+session)
		w := httptest.NewRecorder()
		panel.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, _ := do("POST", "/verify", `{}`); code != 401 {
		t.Error("verified without signing in:", code)
	}
	login, err := json.Marshal(map[string]string{"password": password})
	if err != nil {
		t.Fatal(err)
	}
	_, out := do("POST", "/login", string(login))
	var in struct{ Session, Version string }
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		t.Fatal(out)
	}
	session = in.Session

	if code, out := do("GET", "/pages?kind=raw&q=bulbs", ""); code != 200 || !strings.Contains(out, "Lamp notes") || !strings.Contains(out, "tester") {
		t.Error("raw search:", code, out)
	}
	if code, out := do("GET", "/page?id="+strings.Repeat("ab", 8), ""); code != 200 || !strings.Contains(out, "bulbs") {
		t.Error("cited source:", code, out)
	}
	_, out = do("GET", "/page?id=01J0000000000000000000000A", "")
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		t.Fatal(out)
	}
	verify := func(id, version string) int {
		code, _ := do("POST", "/verify", `{"id":"`+id+`","version":"`+version+`","verified":true}`)
		return code
	}
	if code := verify("01J0000000000000000000000A", "stale"); code != 409 {
		t.Error("verified a version that was not read:", code)
	}
	if code := verify(strings.Repeat("ab", 8), in.Version); code == 200 {
		t.Error("verified a raw item")
	}
	if code := verify("01J0000000000000000000000A", in.Version); code != 200 {
		t.Fatal("verify:", code)
	}
	b, err := os.ReadFile(filepath.Join(db, page))
	if err != nil || !strings.Contains(string(b), "verification_status: verified\nverified_at: ") || !strings.Contains(string(b), "verified_by: me\n") {
		t.Fatal(err, string(b))
	}
	if files := git(t, db, "show", "--name-only", "--format=%s"); !strings.HasPrefix(files, "verify 01J") || strings.Count(files, "\n") != 3 {
		t.Error("commit:", files)
	}
}
