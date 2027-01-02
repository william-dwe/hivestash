package server_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/server/internal/vault"
	"github.com/william-dwe/hivestash/templates"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatal(string(out))
	}
	return string(out)
}

// agent signs in with the given scope, for what is in general, and returns its tokens.
func agent(t *testing.T, base, grant string, sensitive bool) (string, map[string]any) {
	t.Helper()
	redirect := "https://agent.example/cb"
	client := register(t, base, redirect)
	form := url.Values{"password": {password}, "grant": {grant}, "asset": {"general"}}
	if sensitive {
		form.Set("sensitive", "yes")
	}
	res, err := noFollow.PostForm(base+"/authorize?"+query(base, client, redirect).Encode(), form)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	loc, _ := url.Parse(res.Header.Get("Location"))
	status, out := token(t, base, url.Values{"grant_type": {"authorization_code"}, "client_id": {client},
		"code": {loc.Query().Get("code")}, "redirect_uri": {redirect}, "code_verifier": {verifier}})
	if status != 200 {
		t.Fatal(status, out)
	}
	return client, out
}

func call(t *testing.T, base string, tok map[string]any, tool string, args map[string]any) (string, bool) {
	t.Helper()
	ctx := context.Background()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: base + "/mcp", DisableStandaloneSSE: true,
		HTTPClient: &http.Client{Transport: bearer(tok["access_token"].(string))}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text, !res.IsError
}

func TestSaveRecallAndHiding(t *testing.T) {
	db := t.TempDir()
	if err := templates.Init(db, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	git(t, db, "init", "-q")
	socket := filepath.Join(t.TempDir(), "c.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	writer := &http.Server{Handler: committer(t, db)}
	go writer.Serve(l)
	defer writer.Close()

	state := filepath.Join(t.TempDir(), "signin.db")
	config := server.Config{Database: state, Assets: assetsOf(db), Tools: server.Tools(db, socket, "", "")}
	srv := httptest.NewUnstartedServer(nil)
	config.BaseURL, config.Password = "http://"+srv.Listener.Addr().String(), password
	first, err := server.NewRouter(config)
	if err != nil {
		t.Fatal(err)
	}
	current := first
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { current.ServeHTTP(w, r) })
	srv.Start()
	defer srv.Close()
	base := srv.URL

	_, saver := agent(t, base, "save", false)
	_, reader := agent(t, base, "capture", false)
	trustedID, trusted := agent(t, base, "capture", true)

	save := func(text, sensitivity, key string) string {
		out, ok := call(t, base, saver, "capture", map[string]any{"text": text, "source": "chat", "sensitivity": sensitivity, "request_key": key})
		if !ok {
			t.Fatal(out)
		}
		return strings.TrimPrefix(out, "Saved as ")
	}
	open := save("the lighthouse uses sqlite", "normal", "k1")
	if save("the lighthouse uses sqlite", "normal", "k1") != open {
		t.Error("a repeated request saved twice")
	}
	secret := save("the lighthouse budget is private", "", "") // missing sensitivity is sensitive
	if out, ok := call(t, base, saver, "capture", map[string]any{"text": "AKIA" + strings.Repeat("A", 16), "source": "chat"}); ok {
		t.Error("saved a key:", out)
	}
	for _, tool := range []string{"search", "read_page", "get_rules"} {
		args := map[string]map[string]any{"search": {"query": "lighthouse"}, "read_page": {"page": open}, "get_rules": {}}[tool]
		if out, ok := call(t, base, saver, tool, args); ok {
			t.Error("save scope could use", tool, out)
		}
	}

	page := "---\nid: " + secret + "X\ntitle: Ledger\naliases: [Cash Book]\nasset: general\nsensitivity: sensitive\ndomain: projects\n---\nlighthouse money\n"
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(db, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("wiki/projects/ledger.md", page)
	write("wiki/projects/open.md", "---\nid: open\ntitle: Open\nasset: general\nsensitivity: normal\ndomain: projects\nrelations:\n  uses: [Ledger]\n---\nSee [[Ledger]] about the lighthouse.\n\n## Part\n\ndetail\n")

	out, _ := call(t, base, reader, "search", map[string]any{"query": "lighthouse"})
	if !strings.Contains(out, open) || strings.Contains(out, secret) || strings.Contains(out, "Ledger") || !strings.Contains(out, "UNPROCESSED") {
		t.Error("search:", out)
	}
	for _, name := range []string{secret, "Ledger", "wiki/projects/ledger.md", "nothing"} {
		if out, ok := call(t, base, reader, "read_page", map[string]any{"page": name}); ok || out != "no such page" {
			t.Error("read hidden:", name, out)
		}
	}
	if out, ok := call(t, base, reader, "read_page", map[string]any{"page": "Open"}); !ok || strings.Contains(out, "Ledger") {
		t.Error("link leak:", out)
	}
	// Every form of link the validator accepts.
	for _, link := range []string{"[[Ledger]]", "[[ledger]]", "[[ Ledger ]]", "[[Cash Book]]", "[[cash book|label]]", "[[Ledger#Part]]",
		"[[Cash Book#Part|label]]", "[[Cash Book|two\nlines]]", "[[" + secret + "X]]", "[[" + secret + "X#Part|label]]", "**[[Cash Book]]**"} {
		write("wiki/projects/links.md", "---\nid: links\ntitle: Links\nasset: general\nsensitivity: normal\n---\nbefore "+link+" after\n")
		if out, ok := call(t, base, reader, "read_page", map[string]any{"page": "Links"}); !ok || !strings.Contains(strings.ReplaceAll(out, "*", ""), "before [[hidden]] after") {
			t.Errorf("link %q is not masked: %s", link, out)
		}
	}
	if out, ok := call(t, base, reader, "read_page", map[string]any{"page": "Open", "section": "Part"}); !ok || !strings.Contains(out, "detail") || strings.Contains(out, "See ") {
		t.Error("section:", out)
	}
	if out, _ := call(t, base, trusted, "search", map[string]any{"query": "lighthouse"}); !strings.Contains(out, secret) || !strings.Contains(out, "Ledger") {
		t.Error("permission did not show sensitive notes:", out)
	}

	if log := git(t, db, "log", "--oneline"); strings.Count(log, "capture ") != 2 {
		t.Error(log)
	}
	// ingest keeps what capture recorded and cannot lower it
	id, err := vault.Add(db, filepath.Join(db, "inbox", secret+".md"), vault.Capture{Sensitivity: "normal"})
	if err != nil || id == "" {
		t.Fatal(err)
	}
	meta, err := os.ReadFile(filepath.Join(db, "raw", id+".meta.json"))
	if err != nil || !strings.Contains(string(meta), `"sensitive"`) {
		t.Error(string(meta), err)
	}

	// the owner revokes one agent; the others keep working
	readerID, victim := agent(t, base, "capture", false)
	if err := repository.Revoke(state, readerID); err != nil {
		t.Fatal(err)
	}
	if status, _ := token(t, base, url.Values{"grant_type": {"refresh_token"}, "client_id": {readerID}, "refresh_token": {victim["refresh_token"].(string)}}); status == 200 {
		t.Error("a revoked agent refreshed")
	}
	res, err := (&http.Client{Transport: bearer(victim["access_token"].(string))}).Post(base+"/mcp", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Error("a revoked token still works:", res.StatusCode)
	}
	list, err := repository.Agents(state)
	listed := func(id string) bool {
		return slices.ContainsFunc(list, func(a entity.Agent) bool { return a.ClientID == id })
	}
	if err != nil || listed(readerID) || !listed(trustedID) {
		t.Error(list, err)
	}

	// restart: tokens and refresh tokens survive
	if current, err = server.NewRouter(config); err != nil {
		t.Fatal(err)
	}
	if out, ok := call(t, base, trusted, "search", map[string]any{"query": "lighthouse"}); !ok {
		t.Fatal("after restart:", out)
	}
	renew := url.Values{"grant_type": {"refresh_token"}, "client_id": {trustedID}, "refresh_token": {trusted["refresh_token"].(string)}}
	if status, out := token(t, base, renew); status != 200 {
		t.Fatal("refresh after restart:", status, out)
	}
	if current, err = server.NewRouter(config); err != nil {
		t.Fatal(err)
	}
	if status, _ := token(t, base, renew); status == 200 {
		t.Error("a used refresh token came back after a restart")
	}
}

func TestPublicNeedsHTTPS(t *testing.T) {
	if _, err := server.NewRouter(server.Config{BaseURL: "http://127.0.0.1:1", Password: password, Public: true}); err == nil {
		t.Fatal("public mode started without https")
	}
}
