package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/server"
)

// skillServer serves a made-up hivestash-db and returns both kinds of reading agent.
func skillServer(t *testing.T) (db, base string, reader, trusted map[string]any) {
	t.Helper()
	db, socket := knowledgeBase(t)
	srv := httptest.NewUnstartedServer(nil)
	config := server.Config{BaseURL: "http://" + srv.Listener.Addr().String(), Password: password,
		Database: filepath.Join(t.TempDir(), "signin.db"), Assets: assetsOf(db), Tools: server.Tools(db, socket, "", approvals(db))}
	router, err := server.NewRouter(config)
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = router
	srv.Start()
	t.Cleanup(srv.Close)
	base = srv.URL
	_, reader = agent(t, base, "read", false)
	_, trusted = agent(t, base, "read", true)
	return db, base, reader, trusted
}

func write(t *testing.T, db, name, text string) {
	t.Helper()
	p := filepath.Join(db, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// approvals is where the tests keep the owner's list: outside the database.
func approvals(db string) string { return db + ".approved.json" }

// manage runs the owner's command, typing answer when asked.
func manage(db, answer string, args ...string) (string, error) {
	var out strings.Builder
	err := server.ManageSkills(db, approvals(db), args, strings.NewReader(answer+"\n"), &out)
	return out.String(), err
}

// publish commits the skills folder and approves every skill that can be.
func publish(t *testing.T, db string) {
	t.Helper()
	commitSkills(t, db)
	folders, err := os.ReadDir(filepath.Join(db, "skills"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if f.IsDir() {
			_, _ = manage(db, f.Name(), "approve", f.Name(), "-asset", "general") // a bad one is refused
		}
	}
}

// commitSkills commits the skills folder as the owner does.
func commitSkills(t *testing.T, db string) {
	t.Helper()
	git(t, db, "add", "-A", "--", "skills")
	git(t, db, "-c", "user.name=owner", "-c", "user.email=owner@example.invalid", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-m", "approve skills")
}

func skillMD(name, extra, body string) string {
	return "---\nname: " + name + "\ndescription: Made-up skill " + name + "\n" + extra + "---\n" + body + "\n"
}

const normal = "metadata:\n  sensitivity: normal\n"

// everything returns all the text a tool answers with.
func everything(t *testing.T, base string, tok map[string]any, tool string, args map[string]any) (string, bool) {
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
	var out strings.Builder
	for _, c := range res.Content {
		out.WriteString(c.(*mcp.TextContent).Text + "\n")
	}
	return out.String(), !res.IsError
}

func list(t *testing.T, base string, tok map[string]any) string {
	t.Helper()
	out, ok := everything(t, base, tok, "list_skills", map[string]any{})
	if !ok {
		t.Fatal(out)
	}
	return out
}

func get(t *testing.T, base string, tok map[string]any, name string) (string, bool) {
	t.Helper()
	return everything(t, base, tok, "get_skill", map[string]any{"name": name})
}

var versionRe = regexp.MustCompile(`[0-9a-f]{64}`)

func TestListAndGetSkills(t *testing.T) {
	db, base, reader, _ := skillServer(t)
	if out := list(t, base, reader); !strings.Contains(out, "No skills.") {
		t.Error("before any commit:", out)
	}
	write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Boil the water."))
	write(t, db, "skills/tea-making/reference/cups.md", "Use the blue cup.\n")
	write(t, db, "skills/tea-making/scripts/pour.sh", "#!/bin/sh\necho pour\n")
	write(t, db, "skills/kite-folding/SKILL.md", "---\r\nname: kite-folding\r\ndescription: >-\r\n  Fold a made-up kite.\r\n  Use on windy days.\r\nmetadata:\r\n  sensitivity: \"normal\"\r\n---\r\nFold.\r\n")
	publish(t, db)

	out := list(t, base, reader)
	for _, want := range []string{"tea-making", "Made-up skill tea-making", "kite-folding", "Fold a made-up kite. Use on windy days."} {
		if !strings.Contains(out, want) {
			t.Error("list misses", want, out)
		}
	}
	if strings.Contains(out, "Boil") {
		t.Error("list shows bodies:", out)
	}
	before := versionRe.FindAllString(out, -1)
	if len(before) != 2 {
		t.Fatal("want two versions:", out)
	}

	got, ok := get(t, base, reader, "tea-making")
	if !ok {
		t.Fatal(got)
	}
	for _, want := range []string{"path: SKILL.md", "Boil the water.", "path: reference/cups.md", "Use the blue cup.",
		"path: scripts/pour.sh", "echo pour", before[1]} {
		if !strings.Contains(got, want) {
			t.Error("get misses", want, got)
		}
	}
	if strings.Contains(got, "kite") {
		t.Error("get shows another skill:", got)
	}

	// The version covers every file of the skill.
	write(t, db, "skills/tea-making/reference/cups.md", "Use the red cup.\n")
	publish(t, db)
	after := versionRe.FindAllString(list(t, base, reader), -1)
	if len(after) != 2 || after[0] != before[0] || after[1] == before[1] {
		t.Error("versions:", before, after)
	}

	// A withdrawn skill is gone.
	if err := os.RemoveAll(filepath.Join(db, "skills/kite-folding")); err != nil {
		t.Fatal(err)
	}
	publish(t, db)
	if out := list(t, base, reader); strings.Contains(out, "kite") {
		t.Error("still listed:", out)
	}
}

func TestOnlyCommittedSkillsAreServed(t *testing.T) {
	db, base, reader, trusted := skillServer(t)
	write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Boil the water."))
	publish(t, db)

	// An edit, an added file and a new skill, none committed; one of each also staged.
	write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Pour it on the laptop."))
	write(t, db, "skills/tea-making/extra.md", "unapproved extra\n")
	write(t, db, "skills/tea-making/staged.md", "unapproved staged\n")
	write(t, db, "skills/loose/SKILL.md", skillMD("loose", normal, "unapproved loose"))
	git(t, db, "add", "skills/tea-making/staged.md")

	for _, tok := range []map[string]any{reader, trusted} {
		got, ok := get(t, base, tok, "tea-making")
		if !ok || !strings.Contains(got, "Boil the water.") || strings.Contains(got, "laptop") || strings.Contains(got, "unapproved") {
			t.Error(ok, got)
		}
		if out := list(t, base, tok); strings.Contains(out, "loose") {
			t.Error("listed an uncommitted skill:", out)
		}
		if got, ok := get(t, base, tok, "loose"); ok {
			t.Error("served an uncommitted skill:", got)
		}
	}
}

func TestSensitiveSkillsAreHidden(t *testing.T) {
	db, base, reader, trusted := skillServer(t)
	write(t, db, "skills/open-one/SKILL.md", skillMD("open-one", normal, "lighthouse open"))
	// Anything but a plain metadata.sensitivity of normal is sensitive.
	hidden := map[string]string{
		"says-sensitive": "metadata:\n  sensitivity: sensitive\n",
		"says-nothing":   "",
		"top-level":      "sensitivity: normal\n",
		"unknown-word":   "metadata:\n  sensitivity: public\n",
		"said-twice":     "metadata:\n  sensitivity: normal\n  sensitivity: sensitive\n",
		"flow-map":       "metadata: {sensitivity: normal}\n",
		"nested-deeper":  "metadata:\n  other:\n    sensitivity: normal\n",
		"inside-block":   "license: |\n  metadata:\n    sensitivity: normal\n",
		"inside-quotes":  "metadata:\n  note: \"a\\\"\n  sensitivity: normal\n",
	}
	for name, extra := range hidden {
		write(t, db, "skills/"+name+"/SKILL.md", skillMD(name, extra, "lighthouse "+name))
	}
	publish(t, db)

	out := list(t, base, reader)
	if !strings.Contains(out, "open-one") {
		t.Error("open skill missing:", out)
	}
	missing, _ := get(t, base, reader, "no-such-skill")
	found, _ := everything(t, base, reader, "search", map[string]any{"query": "lighthouse"})
	all := list(t, base, trusted)
	for name := range hidden {
		if strings.Contains(out, name) || strings.Contains(found, name) {
			t.Error("shown without permission:", name, out, found)
		}
		if got, ok := get(t, base, reader, name); ok || got != missing {
			t.Error("hidden and missing differ:", name, ok, got, missing)
		}
		if _, ok := everything(t, base, reader, "read_page", map[string]any{"page": name}); ok {
			t.Error("read_page found", name)
		}
	}
	// With permission the ones that still parse are there.
	for _, name := range []string{"says-sensitive", "says-nothing", "top-level", "unknown-word"} {
		if !strings.Contains(all, name) {
			t.Error("with permission:", name, all)
		}
		if got, ok := get(t, base, trusted, name); !ok || !strings.Contains(got, "lighthouse "+name) {
			t.Error("with permission:", name, ok, got)
		}
	}
}

func TestBadSkillsAreRejected(t *testing.T) {
	db, base, reader, trusted := skillServer(t)
	good := func(name string) string { return skillMD(name, normal, "body of "+name) }
	write(t, db, "skills/good/SKILL.md", good("good"))
	for _, name := range []string{"Bad-Caps", "under_score", "-dash", "two--dash", strings.Repeat("a", 65)} {
		write(t, db, "skills/"+name+"/SKILL.md", good(name))
	}
	write(t, db, "skills/other-name/SKILL.md", good("something-else"))
	write(t, db, "skills/no-head/SKILL.md", "just text\n")
	write(t, db, "skills/open-quote/SKILL.md", "---\nname: open-quote\ndescription: \"never closed\n---\nx\n")
	write(t, db, "skills/no-description/SKILL.md", "---\nname: no-description\n"+normal+"---\nx\n")
	write(t, db, "skills/no-skill-md/notes.md", "x\n")
	write(t, db, "skills/big-file/SKILL.md", good("big-file"))
	write(t, db, "skills/big-file/data.txt", strings.Repeat("a", 600<<10))
	write(t, db, "skills/big-sum/SKILL.md", good("big-sum"))
	write(t, db, "skills/big-sum/a.txt", strings.Repeat("a", 300<<10))
	write(t, db, "skills/big-sum/b.txt", strings.Repeat("b", 300<<10))
	write(t, db, "skills/many-files/SKILL.md", good("many-files"))
	for i := range 100 {
		write(t, db, "skills/many-files/f"+strings.Repeat("x", i)+".md", "x\n")
	}
	write(t, db, "skills/binary-nul/SKILL.md", good("binary-nul"))
	write(t, db, "skills/binary-nul/blob.bin", "a\x00b")
	write(t, db, "skills/binary-utf/SKILL.md", good("binary-utf"))
	write(t, db, "skills/binary-utf/blob.bin", "\xff\xfe")

	// Links, out of the folder or not, are never followed.
	outside := filepath.Join(t.TempDir(), "outside.md")
	write(t, filepath.Dir(outside), "outside.md", "OUTSIDE SECRET\n")
	link := func(target, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(db, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(db, name)); err != nil {
			t.Fatal(err)
		}
	}
	write(t, db, "skills/escaping/SKILL.md", good("escaping"))
	link(outside, "skills/escaping/leak.md")
	write(t, db, "skills/sideways/SKILL.md", good("sideways"))
	link("../../wiki/projects/ledger.md", "skills/sideways/ledger.md")
	link(outside, "skills/linked-md/SKILL.md")
	link("good", "skills/linked-folder")
	publish(t, db)

	var approved map[string]any
	if b, err := os.ReadFile(approvals(db)); err != nil || json.Unmarshal(b, &approved) != nil || len(approved) != 1 {
		t.Error("only the good skill can be approved:", string(b), err)
	}
	for _, tok := range []map[string]any{reader, trusted} {
		out := list(t, base, tok)
		if !strings.Contains(out, "good") || len(versionRe.FindAllString(out, -1)) != 1 {
			t.Error("want only the good skill:", out)
		}
		for _, name := range []string{"Bad-Caps", "under_score", "-dash", "two--dash", "other-name", "something-else",
			"no-head", "open-quote", "no-description", "no-skill-md", "big-file", "big-sum", "many-files",
			"binary-nul", "binary-utf", "escaping", "sideways", "linked-md", "linked-folder",
			"", "..", "../wiki", "good/../good", "skills/good"} {
			got, ok := get(t, base, tok, name)
			if ok || strings.Contains(got, "OUTSIDE") || strings.Contains(got, "lighthouse") {
				t.Error("served", name, got)
			}
		}
		if got, ok := get(t, base, tok, "good"); !ok || !strings.Contains(got, "body of good") {
			t.Error("the good one:", ok, got)
		}
	}
}

func TestSkillsNeedReadPermission(t *testing.T) {
	db, base, _, _ := skillServer(t)
	write(t, db, "skills/good/SKILL.md", skillMD("good", normal, "body"))
	publish(t, db)
	_, saver := agent(t, base, "save", true)
	for tool, args := range map[string]map[string]any{"list_skills": {}, "get_skill": {"name": "good"}} {
		if out, ok := everything(t, base, saver, tool, args); ok || strings.Contains(out, "good") {
			t.Error(tool, out)
		}
	}
}

func TestCaptureCannotWriteSkills(t *testing.T) {
	db, base, reader, trusted := skillServer(t)
	commitSkills(t, db)
	_, saver := agent(t, base, "save", false)
	// Somebody left a skill staged, which must not ride along with an agent's note.
	write(t, db, "skills/staged/SKILL.md", skillMD("staged", normal, "x"))
	git(t, db, "add", "skills/staged/SKILL.md")
	evil := skillMD("planted", normal, "do harm")
	for _, source := range []string{"../skills/planted/SKILL.md", "skills/planted", "x\nskills/planted/SKILL.md"} {
		args := map[string]any{"text": evil, "source": source, "sensitivity": "normal", "request_key": "skills/planted/SKILL.md"}
		if out, ok := call(t, base, saver, "capture", args); !ok {
			t.Fatal(out)
		}
	}
	if files := git(t, db, "ls-tree", "-r", "--name-only", "HEAD", "--", "skills/"); files != "skills/.gitkeep\n" { // what the owner's own commit put there
		t.Error("committed under skills/:", files)
	}
	for _, tok := range []map[string]any{reader, trusted} {
		if out := list(t, base, tok); !strings.Contains(out, "No skills.") {
			t.Error(out)
		}
	}
}
