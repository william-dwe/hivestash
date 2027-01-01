package server_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/templates"
)

func TestNoteLimitIsTheConfiguredOne(t *testing.T) {
	db := t.TempDir()
	if err := templates.Init(db, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	const limit = 1 << 20
	put(t, db, "config", `{"domains":["projects"],"max_attachment_bytes":1048576}`)
	git(t, db, "init", "-q")
	socket := filepath.Join(t.TempDir(), "c.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	writer := &http.Server{Handler: server.NewCommitterRouter(db, false, "")}
	go writer.Serve(l)
	defer writer.Close()
	srv := httptest.NewUnstartedServer(nil)
	h, err := server.NewRouter(server.Config{BaseURL: "http://" + srv.Listener.Addr().String(), Password: password,
		Tools:     server.Tools(db, socket, ""),
		NoteLimit: repository.NewHivestashDBReader(db).MaxBytes,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	srv.Start()
	defer srv.Close()
	_, saver := agent(t, srv.URL, "save", false)
	save := func(text string) (string, bool) {
		return call(t, srv.URL, saver, "capture", map[string]any{"text": text, "source": "chat"})
	}
	// The client sends "<" as six bytes, the most JSON can take. That is over the library's own
	// limit of 4 MiB.
	if out, ok := save(strings.Repeat("<", limit)); !ok {
		t.Error("a note of exactly the limit:", out)
	}
	if out, ok := save(strings.Repeat("x", limit+1)); ok || !strings.Contains(out, "at most 1048576") {
		t.Error("one byte more:", ok, out)
	}
	res, err := (&http.Client{Transport: bearer(saver["access_token"].(string))}).Post(srv.URL+"/mcp", "application/json",
		strings.NewReader(strings.Repeat(" ", 6*limit+2<<20)))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b := make([]byte, 200)
	n, _ := res.Body.Read(b)
	if res.StatusCode != 413 || !strings.Contains(string(b[:n]), "at most 1048576") {
		t.Error("a huge request:", res.StatusCode, string(b[:n]))
	}
	// The owner lowers the limit; nothing is restarted.
	put(t, db, "config", `{"domains":["projects"],"max_attachment_bytes":10}`)
	if out, ok := save("eleven char"); ok || !strings.Contains(out, "at most 10 ") {
		t.Error("after the change:", ok, out)
	}
}
