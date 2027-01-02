package server_test

import (
	"fmt"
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
	put(t, db, "config", `{"domains":["projects"],"assets":["general"],"max_attachment_bytes":1048576}`)
	git(t, db, "init", "-q")
	socket := filepath.Join(t.TempDir(), "c.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	writer := &http.Server{Handler: committer(t, db)}
	go writer.Serve(l)
	defer writer.Close()
	srv := httptest.NewUnstartedServer(nil)
	h, err := server.NewRouter(server.Config{BaseURL: "http://" + srv.Listener.Addr().String(), Password: password,
		Assets:    assetsOf(db),
		Tools:     server.Tools(db, socket, "", ""),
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
	// The fields beside the text have limits of their own, checked before the slow secret scan.
	for field, most := range map[string]int{"source": 2000, "request_key": 200} {
		args := map[string]any{"text": "small", "source": "chat", field: strings.Repeat("s", most)}
		if out, ok := call(t, srv.URL, saver, "capture", args); !ok {
			t.Error(field, "of the limit:", out)
		}
		args[field] = strings.Repeat("s", most+1) + "AKIA" + strings.Repeat("A", 16)
		if out, ok := call(t, srv.URL, saver, "capture", args); ok || !strings.Contains(out, fmt.Sprintf("%s is %d bytes and at most %d fit", field, most+21, most)) {
			t.Error(field, "over the limit:", ok, out)
		}
	}
	// The owner lowers the limit; nothing is restarted.
	put(t, db, "config", `{"domains":["projects"],"assets":["general"],"max_attachment_bytes":10}`)
	if out, ok := save("eleven char"); ok || !strings.Contains(out, "at most 10 ") {
		t.Error("after the change:", ok, out)
	}
	// A broken configuration stops saving. No asset is known then, so that nothing is anybody's.
	_, reader := agent(t, srv.URL, "capture", false)
	put(t, db, "config", `{"domains":`)
	if out, ok := call(t, srv.URL, reader, "search", map[string]any{"query": "small"}); ok || !isNotSet(out) {
		t.Error("search with a broken config:", out)
	}
	if out, ok := save("text"); ok {
		t.Error("saved with a broken config:", out)
	}
}
