package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/server"
)

type library struct {
	t                       *testing.T
	db, base, session       string
	socket                  string
	panel                   http.Handler
	writer, reader, trusted map[string]any // read and write; read; read with sensitive
	stop                    func()         // stops the committer
}

func newLibrary(t *testing.T) *library {
	t.Helper()
	db, socket := knowledgeBase(t)
	signins := filepath.Join(t.TempDir(), "private.db")
	srv := httptest.NewUnstartedServer(nil)
	router, err := server.NewRouter(server.Config{BaseURL: "http://" + srv.Listener.Addr().String(), Password: password,
		Database: signins, Assets: assetsOf(db), Tools: server.Tools(db, socket, "", approvals(db))})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = router
	srv.Start()
	t.Cleanup(srv.Close)
	panel, err := server.NewAdminPanelRouter(server.AdminPanelConfig{Dir: db, Database: signins, Password: password,
		Socket: socket, Approvals: approvals(db)})
	if err != nil {
		t.Fatal(err)
	}
	l := &library{t: t, db: db, socket: socket, base: srv.URL, panel: panel, stop: func() { os.Remove(socket) }}
	_, l.writer = agent(t, srv.URL, "capture", false)
	_, l.reader = agent(t, srv.URL, "read", false)
	_, l.trusted = agent(t, srv.URL, "read", true)
	var in struct{ Session string }
	login, _ := json.Marshal(map[string]string{"password": password})
	if code := l.do("POST", "/login", string(login), &in); code != 200 {
		t.Fatal("login:", code)
	}
	l.session = in.Session
	return l
}

// do sends a request to the panel as the owner's session, if there is one yet.
func (l *library) do(method, path, body string, out any) int {
	l.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+l.session)
	w := httptest.NewRecorder()
	l.panel.ServeHTTP(w, r)
	if out != nil && w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			l.t.Fatal(w.Body.String())
		}
	}
	return w.Code
}

type waitingSkill struct{ ID, Name, Description, Kind, From string }

type listedSkill struct {
	Name, Description, Date string
	Sensitive               bool
}

type skillsView struct {
	Waiting []waitingSkill
	Skills  []listedSkill
}

type reviewLine struct {
	Op, Text string
	NoEOL    bool
}

type reviewView struct {
	ID, Name, Kind, From, Source, Works, Needs, Replaces, Token, Note, Asset string
	Script, Sensitive                                                        bool
	Changed                                                                  int
	Files                                                                    []struct {
		Path, Status, Note string
		Lines              []reviewLine
	}
}

func (r reviewView) file(path string) string {
	for _, f := range r.Files {
		if f.Path == path {
			out := f.Status + "\n" + f.Note + "\n"
			for _, l := range f.Lines {
				out += l.Op + l.Text + "\n"
			}
			return out
		}
	}
	return ""
}

func (l *library) skills() (v skillsView) {
	l.t.Helper()
	if code := l.do("GET", "/skills", "", &v); code != 200 {
		l.t.Fatal("skills:", code)
	}
	return v
}

// review reads the first waiting proposal of a name.
func (l *library) review(name string) (v reviewView) {
	l.t.Helper()
	for _, w := range l.skills().Waiting {
		if w.Name == name {
			if code := l.do("GET", "/skill?id="+w.ID, "", &v); code != 200 {
				l.t.Fatal("review:", code)
			}
			return v
		}
	}
	l.t.Fatal("nothing waiting for", name, l.skills().Waiting)
	return v
}

func (l *library) approve(v reviewView, sensitive bool) int {
	l.t.Helper()
	return l.do("POST", "/skill/approve", fmt.Sprintf(`{"id":%q,"token":%q,"asset":"general","sensitive":%t}`, v.ID, v.Token, sensitive), nil)
}

func files(pairs ...string) []map[string]any {
	var out []map[string]any
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, map[string]any{"path": pairs[i], "content": pairs[i+1]})
	}
	return out
}

func proposal(name string, more map[string]any, pairs ...string) map[string]any {
	a := map[string]any{"name": name, "source": "made up for a test", "works_with": []string{"Claude"},
		"needs": []string{"a kettle"}, "sensitivity": "normal",
		"files": files(append([]string{"SKILL.md", skillMD(name, normal, "Boil the water.")}, pairs...)...)}
	for k, v := range more {
		if v == nil {
			delete(a, k)
		} else {
			a[k] = v
		}
	}
	return a
}

func (l *library) propose(a map[string]any) (string, bool) {
	l.t.Helper()
	return everything(l.t, l.base, l.writer, "propose_skill", a)
}

func (l *library) mustPropose(a map[string]any) {
	l.t.Helper()
	if out, ok := l.propose(a); !ok {
		l.t.Fatal("propose:", out)
	}
}

// publishNew proposes a skill and approves it as normal.
func (l *library) publishNew(name string, pairs ...string) {
	l.t.Helper()
	l.mustPropose(proposal(name, nil, pairs...))
	if code := l.approve(l.review(name), false); code != 200 {
		l.t.Fatal("approve:", code)
	}
}

func (l *library) commits() int {
	l.t.Helper()
	if strings.TrimSpace(git(l.t, l.db, "rev-list", "--all", "--count")) == "0" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(git(l.t, l.db, "rev-list", "--count", "HEAD")))
	if err != nil {
		l.t.Fatal(err)
	}
	return n
}

func (l *library) served(name string) (string, bool) { return get(l.t, l.base, l.trusted, name) }

func TestProposalIsNeverServed(t *testing.T) {
	l := newLibrary(t)
	out, ok := l.propose(proposal("tea-making", nil, "notes.md", "zanzibar\n"))
	if !ok {
		t.Fatal(out)
	}
	if out := list(t, l.base, l.trusted); !strings.Contains(out, "No skills.") {
		t.Error("listed:", out)
	}
	if got, ok := l.served("tea-making"); ok {
		t.Error("served:", got)
	}
	for tool, args := range map[string]map[string]any{
		"search": {"query": "zanzibar kettle Boil"}, "read_page": {"page": "tea-making"},
	} {
		if got, _ := everything(t, l.base, l.trusted, tool, args); strings.Contains(got, "zanzibar") || strings.Contains(got, "Boil") {
			t.Error(tool, "shows a proposal:", got)
		}
	}
	if _, err := os.Stat(filepath.Join(l.db, "skills/tea-making")); !os.IsNotExist(err) || l.commits() != 0 {
		t.Error("a proposal reached the database:", err)
	}
	v := l.skills()
	if len(v.Waiting) != 1 || v.Waiting[0].Kind != "new" || len(v.Skills) != 0 {
		t.Fatal(v)
	}
	// The author comes from the sign-in, never from what the agent writes.
	if !strings.Contains(v.Waiting[0].From, "(") {
		t.Error("from:", v.Waiting[0].From)
	}
	r := l.review("tea-making")
	if r.Source != "made up for a test" || r.Works != "Claude" || r.Needs != "a kettle" || r.Sensitive || r.Script ||
		!strings.Contains(r.file("notes.md"), "+zanzibar") {
		t.Error(r)
	}
}

func TestOnlyReadAndWriteMayPropose(t *testing.T) {
	l := newLibrary(t)
	_, saver := agent(t, l.base, "save", false)
	for name, tok := range map[string]map[string]any{"read": l.reader, "read sensitive": l.trusted, "save": saver} {
		if out, ok := everything(t, l.base, tok, "propose_skill", proposal("tea-making", nil)); ok {
			t.Error(name, "proposed:", out)
		}
	}
	var key struct{ Key string }
	l.do("POST", "/keys", `{"name":"ro","permission":"read"}`, &key)
	if out, ok := everything(t, l.base, map[string]any{"access_token": key.Key}, "propose_skill", proposal("tea-making", nil)); ok {
		t.Error("a read-only key proposed:", out)
	}
	if v := l.skills(); len(v.Waiting) != 0 {
		t.Error(v.Waiting)
	}
}

func TestAgentsCannotDecide(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("kite-folding")
	l.mustPropose(proposal("tea-making", nil))
	r := l.review("tea-making")
	var key struct{ Key string }
	if code := l.do("POST", "/keys", `{"name":"rw","permission":"capture","sensitive":true}`, &key); code != 200 {
		t.Fatal(code)
	}
	owner, before := l.session, l.commits()
	for _, credential := range []string{key.Key, l.writer["access_token"].(string), ""} {
		l.session = credential
		for _, q := range [][3]string{
			{"GET", "/skills", ""}, {"GET", "/skill?id=" + r.ID, ""},
			{"POST", "/skill/approve", fmt.Sprintf(`{"id":%q,"token":%q}`, r.ID, r.Token)},
			{"POST", "/skill/reject", fmt.Sprintf(`{"id":%q,"token":%q}`, r.ID, r.Token)},
			{"POST", "/skill/remove", `{"name":"kite-folding"}`},
		} {
			if code := l.do(q[0], q[1], q[2], nil); code != 401 {
				t.Error(q[1], "answered an agent:", code)
			}
			// Nor is there such a route where agents connect.
			req, _ := http.NewRequest(q[0], l.base+q[1], strings.NewReader(q[2]))
			req.Header.Set("Authorization", "Bearer "+credential)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 404 {
				t.Error(q[1], "on the agents' address:", res.StatusCode)
			}
		}
	}
	l.session = owner
	if v := l.skills(); len(v.Waiting) != 1 || len(v.Skills) != 1 || l.commits() != before {
		t.Error("something changed:", v)
	}
}

func TestApproveIsOneCommitAndThenServed(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("tea-making", "scripts/pour.sh", "echo pour\n", "reference/cups.md", "Use the blue cup.\n")
	got, ok := l.served("tea-making")
	if !ok || !strings.Contains(got, "echo pour") || !strings.Contains(got, "blue cup") {
		t.Fatal(got)
	}
	if n := l.commits(); n != 1 {
		t.Error("commits:", n)
	}
	if s := git(t, l.db, "status", "--porcelain", "--", "skills/tea-making"); s != "" {
		t.Error("the folder differs from the commit:", s)
	}
	v := l.skills()
	if len(v.Waiting) != 0 || len(v.Skills) != 1 || v.Skills[0].Sensitive || len(v.Skills[0].Date) != 10 {
		t.Error(v)
	}
}

func TestAnUpdateKeepsTheOldVersionAndShowsEveryChange(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("tea-making", "old.md", "This file goes away.\n", "same.md", "unchanged\n")
	l.mustPropose(proposal("tea-making", map[string]any{"files": files(
		"SKILL.md", skillMD("tea-making", normal, "Pour the water."), "same.md", "unchanged\n", "scripts/new.sh", "echo new\n")}))
	if got, ok := l.served("tea-making"); !ok || !strings.Contains(got, "Boil the water.") || !strings.Contains(got, "goes away") || strings.Contains(got, "Pour") {
		t.Error("the old version is not in use:", got)
	}
	r := l.review("tea-making")
	if r.Kind != "update" || !r.Script || r.Changed != 3 || len(r.Files) != 4 || r.Replaces == "" {
		t.Error(r)
	}
	for path, want := range map[string][]string{
		"SKILL.md":       {"changed", "-Boil the water.", "+Pour the water.", " name: tea-making"},
		"old.md":         {"deleted", "-This file goes away."},
		"same.md":        {"same", " unchanged"},
		"scripts/new.sh": {"new", "+echo new"},
	} {
		for _, w := range want {
			if !strings.Contains(r.file(path), w) {
				t.Error(path, "lacks", w, ":", r.file(path))
			}
		}
	}
	if code := l.approve(r, false); code != 200 {
		t.Fatal(code)
	}
	got, ok := l.served("tea-making")
	if !ok || !strings.Contains(got, "Pour") || strings.Contains(got, "goes away") || l.commits() != 2 {
		t.Error(got, l.commits())
	}
	if _, err := os.Stat(filepath.Join(l.db, "skills/tea-making/old.md")); !os.IsNotExist(err) {
		t.Error("the deleted file is still there:", err)
	}
}

func TestStaleApprovalIsRefused(t *testing.T) {
	l := newLibrary(t)
	l.mustPropose(proposal("tea-making", nil))
	shown := l.review("tea-making")
	// The same agent replaces its proposal after the owner opened it.
	l.mustPropose(proposal("tea-making", nil, "more.md", "slipped in\n"))
	if code := l.approve(shown, false); code != 409 {
		t.Error("approved a proposal that changed:", code)
	}
	if code := l.do("POST", "/skill/reject", fmt.Sprintf(`{"id":%q,"token":%q}`, shown.ID, shown.Token), nil); code != 409 {
		t.Error("rejected a proposal that changed:", code)
	}
	// Only what is beside the files changes.
	shown = l.review("tea-making")
	l.mustPropose(proposal("tea-making", map[string]any{"source": "another story"}, "more.md", "slipped in\n"))
	if code := l.approve(shown, false); code != 409 {
		t.Error("approved with another source:", code)
	}
	if _, ok := l.served("tea-making"); ok || l.commits() != 0 {
		t.Error("something was approved")
	}
	// The approved version changes after the owner opened the update.
	if code := l.approve(l.review("tea-making"), false); code != 200 {
		t.Fatal(code)
	}
	l.mustPropose(proposal("tea-making", nil, "update.md", "an update\n"))
	shown = l.review("tea-making")
	write(t, l.db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "By hand."))
	publish(t, l.db)
	if code := l.approve(shown, false); code != 409 {
		t.Error("approved over a version that was not shown:", code)
	}
	if got, ok := l.served("tea-making"); !ok || !strings.Contains(got, "By hand.") {
		t.Error(got)
	}
}

func TestSecretsAndBadProposalsAreRefused(t *testing.T) {
	l := newLibrary(t)
	secret := "AKIA" + strings.Repeat("A", 16)
	for why, a := range map[string]map[string]any{
		"secret in SKILL.md": proposal("a", map[string]any{"files": files("SKILL.md", skillMD("a", normal, secret))}),
		"secret in a script": proposal("a", nil, "scripts/x.sh", "k="+secret+"\n"),
		"secret in source":   proposal("a", map[string]any{"source": secret}),
		"secret in needs":    proposal("a", map[string]any{"needs": []string{secret}}),
		"secret in a path":   proposal("a", nil, secret+".md", "x"),
		"leading out":        proposal("a", nil, "../x.md", "x"),
		"absolute":           proposal("a", nil, "/etc/x", "x"),
		"not clean":          proposal("a", nil, "b//c.md", "x"),
		"hidden file":        proposal("a", nil, ".gitattributes", "x"),
		"git folder":         proposal("a", nil, "b/.git/config", "x"),
		"backslash":          proposal("a", nil, `b\c`, "x"),
		"newline in a path":  proposal("a", nil, "b\nc", "x"),
		"twice":              proposal("a", nil, "x.md", "x", "x.md", "y"),
		"file and folder":    proposal("a", nil, "x", "x", "x/y.md", "y"),
		"long path":          proposal("a", nil, strings.Repeat("p", 300), "x"),
		"not text":           proposal("a", nil, "x.bin", "a\x00b"),
		"too large":          proposal("a", nil, "big.md", strings.Repeat("x\n", 300<<10)),
		"bad name":           proposal("a", map[string]any{"name": "../a"}),
		"no SKILL.md":        proposal("a", map[string]any{"files": files("x.md", "x")}),
		"no source":          proposal("a", map[string]any{"source": ""}),
		"long source":        proposal("a", map[string]any{"source": strings.Repeat("s", 2001)}),
		"bad sensitivity":    proposal("a", map[string]any{"sensitivity": "public"}),
	} {
		out, ok := l.propose(a)
		if ok {
			t.Error(why, "was accepted")
		}
		if strings.Contains(out, secret) && why != "secret in a path" {
			t.Error(why, "echoes the secret:", out)
		}
	}
	if v := l.skills(); len(v.Waiting) != 0 {
		t.Fatal(v.Waiting)
	}
	// Only so many can wait. One that replaces its own still can.
	for i := range 20 {
		l.mustPropose(proposal(fmt.Sprintf("skill-%d", i), nil))
	}
	if out, ok := l.propose(proposal("one-more", nil)); ok {
		t.Error("over the limit:", out)
	}
	l.mustPropose(proposal("skill-3", nil, "x.md", "again\n"))
}

func TestSensitiveBoxStartsTickedAndDecides(t *testing.T) {
	l := newLibrary(t)
	bare := map[string]any{"sensitivity": nil, "files": files("SKILL.md", skillMD("trip-planner", "", "Plan."))}
	l.mustPropose(proposal("trip-planner", bare))
	r := l.review("trip-planner")
	if !r.Sensitive {
		t.Error("no sensitivity given, and the box is clear")
	}
	// The owner's box counts, whatever the file says.
	l.mustPropose(proposal("tea-making", nil))
	if code := l.approve(l.review("tea-making"), true); code != 200 {
		t.Fatal(code)
	}
	if code := l.approve(r, false); code != 200 {
		t.Fatal(code)
	}
	if out := list(t, l.base, l.reader); strings.Contains(out, "tea-making") || !strings.Contains(out, "trip-planner") {
		t.Error(out)
	}
	if _, ok := get(t, l.base, l.reader, "tea-making"); ok {
		t.Error("sensitive, and served to a plain reader")
	}
	// An update of a sensitive skill starts ticked, even if it says normal.
	l.mustPropose(proposal("tea-making", nil, "x.md", "x\n"))
	if !l.review("tea-making").Sensitive {
		t.Error("an update of a sensitive skill starts clear")
	}
}

func TestRejectAndRemove(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("tea-making")
	l.mustPropose(proposal("tea-making", nil, "x.md", "x\n"))
	r := l.review("tea-making")
	if code := l.do("POST", "/skill/reject", fmt.Sprintf(`{"id":%q,"token":%q}`, r.ID, r.Token), nil); code != 200 {
		t.Fatal(code)
	}
	if got, ok := l.served("tea-making"); !ok || strings.Contains(got, "x.md") || len(l.skills().Waiting) != 0 || l.commits() != 1 {
		t.Error(got)
	}
	if code := l.do("POST", "/skill/remove", `{"name":"tea-making"}`, nil); code != 200 {
		t.Fatal(code)
	}
	if _, ok := l.served("tea-making"); ok || l.commits() != 2 || len(l.skills().Skills) != 0 {
		t.Error("still there", l.commits())
	}
	// Committing the same files again does not bring the approval back.
	git(t, l.db, "-c", "user.name=owner", "-c", "user.email=owner@example.invalid", "revert", "--no-edit", "HEAD")
	if _, ok := l.served("tea-making"); ok {
		t.Error("a removed skill is served again")
	}
}

func TestCommittedByHandShowsAsNotApproved(t *testing.T) {
	l := newLibrary(t)
	write(t, l.db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Boil the water."))
	commitSkills(t, l.db)
	v := l.skills()
	if len(v.Waiting) != 1 || v.Waiting[0].Kind != "unapproved" || len(v.Skills) != 0 {
		t.Fatal(v)
	}
	r := l.review("tea-making")
	if !strings.Contains(r.file("SKILL.md"), "+Boil the water.") {
		t.Error(r)
	}
	if code := l.approve(r, false); code != 200 {
		t.Fatal(code)
	}
	if _, ok := l.served("tea-making"); !ok || l.commits() != 1 {
		t.Error("not served, or committed again", l.commits())
	}
	// A proposal against an unapproved commit marks nothing as already approved.
	write(t, l.db, "skills/tea-making/extra.md", "never reviewed\n")
	commitSkills(t, l.db)
	l.mustPropose(proposal("tea-making", nil, "extra.md", "never reviewed\n"))
	for _, w := range l.skills().Waiting {
		var u reviewView
		l.do("GET", "/skill?id="+w.ID, "", &u)
		if !strings.Contains(u.file("extra.md"), "+never reviewed") {
			t.Error("shown as unchanged:", u.file("extra.md"))
		}
	}
}

// A failure between the commit and the record serves nothing unapproved, and Approve again works.
func TestFailureBetweenCommitAndRecord(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("tea-making")
	l.mustPropose(proposal("tea-making", nil, "x.md", "new in the update\n"))
	good, err := os.ReadFile(approvals(l.db))
	if err != nil {
		t.Fatal(err)
	}
	r := l.review("tea-making")
	if err := os.Mkdir(approvals(l.db)+".new", 0o700); err != nil { // the list cannot be written
		t.Fatal(err)
	}
	write(t, l.db+".approved.json.new", "blocker", "x") // and stays so: the folder is not empty
	if code := l.approve(r, false); code != 502 {
		t.Error("want the half-done answer:", code)
	}
	if got, ok := l.served("tea-making"); ok {
		t.Error("served without a record of the approval:", got)
	}
	v := l.skills()
	if len(v.Waiting) != 1 || v.Waiting[0].Kind == "unapproved" {
		t.Error("want just the proposal, to retry:", v.Waiting)
	}
	if err := os.RemoveAll(approvals(l.db) + ".new"); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(approvals(l.db)); string(now) != string(good) {
		t.Error("the list changed")
	}
	if code := l.approve(l.review("tea-making"), false); code != 200 {
		t.Fatal(code)
	}
	if got, ok := l.served("tea-making"); !ok || !strings.Contains(got, "new in the update") || l.commits() != 2 {
		t.Error(got, l.commits())
	}
}

func TestRemoveWithoutACommitter(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("tea-making")
	l.stop()
	if code := l.do("POST", "/skill/remove", `{"name":"tea-making"}`, nil); code != 502 {
		t.Error("want the half-done answer:", code)
	}
	if _, ok := l.served("tea-making"); ok {
		t.Error("still served")
	}
	if v := l.skills(); len(v.Skills) != 0 || len(v.Waiting) != 1 || v.Waiting[0].Kind != "unapproved" {
		t.Error(v)
	}
}

func TestHiddenCharactersAreShown(t *testing.T) {
	l := newLibrary(t)
	sneaky := "a\u202eb\u200bc\rd\x1b[31m e\u00a0f"
	l.mustPropose(proposal("tea-making", map[string]any{"source": "x\u202ey", "needs": []string{"z\u200b"}}, "x.md", sneaky))
	r := l.review("tea-making")
	if want := "+a<U+202E>b<U+200B>c<U+000D>d<U+001B>[31m e<U+00A0>f"; !strings.Contains(r.file("x.md"), want) {
		t.Error(r.file("x.md"))
	}
	if r.Source != "x<U+202E>y" || r.Needs != "z<U+200B>" {
		t.Error(r.Source, r.Needs)
	}
	// What is approved is the text itself, not the way it was shown.
	if code := l.approve(r, false); code != 200 {
		t.Fatal(code)
	}
	if got, _ := l.served("tea-making"); !strings.Contains(got, sneaky) {
		t.Errorf("%q", got)
	}
}

// Other agents can write in the clone. Nothing there may send the committer's writes elsewhere
// or change the bytes that were shown.
func TestTheCloneCannotChangeWhatIsWritten(t *testing.T) {
	l := newLibrary(t)
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(l.db, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(l.db, "skills/tea-making")); err != nil {
		t.Fatal(err)
	}
	l.mustPropose(proposal("tea-making", nil))
	if code := l.approve(l.review("tea-making"), false); code == 200 {
		t.Error("approved through a link")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Error("written outside the database:", entries)
	}
	if err := os.Remove(filepath.Join(l.db, "skills/tea-making")); err != nil {
		t.Fatal(err)
	}
	// A setting of the clone that rewrites text on the way in does not apply.
	put(t, l.db, ".git/info/attributes", "* text eol=lf\n")
	git(t, l.db, "config", "core.autocrlf", "true")
	l.mustPropose(proposal("tea-making", nil, "x.md", "one\r\ntwo\r\n"))
	if code := l.approve(l.review("tea-making"), false); code != 200 {
		t.Fatal(code)
	}
	if got, _ := l.served("tea-making"); !strings.Contains(got, "one\r\ntwo\r\n") {
		t.Errorf("%q", got)
	}
}

func TestSearchAndTheSkillPageShowOnlyApproved(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("tea-making")
	write(t, l.db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Not committed."))
	var doc struct{ Text string }
	if code := l.do("GET", "/page?id=skill-tea-making", "", &doc); code != 200 || !strings.Contains(doc.Text, "Boil") {
		t.Error(code, doc.Text)
	}
	var v skillsView
	l.do("GET", "/skills?q=kettle-nothing", "", &v)
	if len(v.Skills) != 0 {
		t.Error(v.Skills)
	}
	l.do("GET", "/skills?q=Boil", "", &v)
	if names := slices.Collect(func(yield func(string) bool) {
		for _, s := range v.Skills {
			yield(s.Name)
		}
	}); !slices.Equal(names, []string{"tea-making"}) {
		t.Error(names)
	}
}

func TestAHandCommittedSecretIsNotApproved(t *testing.T) {
	l := newLibrary(t)
	write(t, l.db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "AKIA"+strings.Repeat("A", 16)))
	commitSkills(t, l.db)
	r := l.review("tea-making")
	if !strings.Contains(r.Note, "password or key") {
		t.Error("no warning:", r.Note)
	}
	if code := l.approve(r, false); code != 422 {
		t.Error("approved a secret:", code)
	}
	if _, ok := l.served("tea-making"); ok {
		t.Error("served")
	}
}

func TestTheBoxFollowsAFileThatSaysSensitive(t *testing.T) {
	l := newLibrary(t)
	l.mustPropose(proposal("tea-making", map[string]any{"files": files("SKILL.md",
		skillMD("tea-making", "metadata:\n  sensitivity: sensitive\n", "x\ue000y\u2800z"))}))
	r := l.review("tea-making")
	if !r.Sensitive {
		t.Error("the file says sensitive and the box is clear")
	}
	if !strings.Contains(r.file("SKILL.md"), "x<U+E000>y<U+2800>z") {
		t.Error(r.file("SKILL.md"))
	}
}

// Git refuses some names as other spellings of .git, and would leave the file out of the commit.
func TestNamesGitRefusesCannotBeProposed(t *testing.T) {
	l := newLibrary(t)
	for _, p := range []string{"git~1", "a/GIT~1", "Git~1.", "git~1 . ", "git~1:x", "git~1/x.md"} {
		if out, ok := l.propose(proposal("tea-making", nil, p, "x")); ok {
			t.Errorf("%q accepted: %s", p, out)
		}
	}
	l.mustPropose(proposal("tea-making", nil, "git~10.md", "x", "agit~1", "x"))
}

// inReview returns the review of the only thing waiting.
func (l *library) only() (r reviewView) {
	l.t.Helper()
	w := l.skills().Waiting
	if len(w) != 1 {
		l.t.Fatal("waiting:", w)
	}
	if code := l.do("GET", "/skill?id="+w[0].ID, "", &r); code != 200 {
		l.t.Fatal("review:", code)
	}
	return r
}

func TestWhatApproveDeletesOrReplacesIsShown(t *testing.T) {
	l := newLibrary(t)
	// A folder that is not yet a skill: no SKILL.md, and a file that is not text.
	write(t, l.db, "skills/tea-making/draft.md", "my only draft\n")
	write(t, l.db, "skills/tea-making/cup.bin", "a\x00b")
	commitSkills(t, l.db)
	l.mustPropose(proposal("tea-making", nil))
	r := l.only()
	if got := r.file("draft.md"); !strings.HasPrefix(got, "will be deleted") || !strings.Contains(got, "-my only draft") {
		t.Errorf("draft.md: %q", got)
	}
	if got := r.file("cup.bin"); !strings.HasPrefix(got, "will be deleted") || !strings.Contains(got, "cannot be shown") {
		t.Errorf("cup.bin: %q", got)
	}
	if !strings.Contains(r.Note, "deletes") {
		t.Error("note:", r.Note)
	}
	// The folder changes after the owner opened it.
	write(t, l.db, "skills/tea-making/second.md", "another\n")
	commitSkills(t, l.db)
	if code := l.approve(r, false); code != 409 {
		t.Error("deleted a file that was not shown:", code)
	}
	if code := l.approve(l.only(), false); code != 200 {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(l.db, "skills/tea-making/second.md")); !os.IsNotExist(err) {
		t.Error("not deleted:", err)
	}
}

func TestAnUnapprovedCopyThatWillBeLostIsShown(t *testing.T) {
	l := newLibrary(t)
	write(t, l.db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "The owner's own text."))
	write(t, l.db, "skills/tea-making/mine.md", "mine\n")
	write(t, l.db, "skills/tea-making/same.md", "same\n")
	commitSkills(t, l.db)
	l.mustPropose(proposal("tea-making", nil, "same.md", "same\n"))
	var r reviewView
	for _, w := range l.skills().Waiting {
		if w.Kind != "unapproved" {
			l.do("GET", "/skill?id="+w.ID, "", &r)
		}
	}
	var lost []string
	for _, f := range r.Files {
		if strings.HasPrefix(f.Status, "will be") {
			out := f.Path + " " + f.Status
			for _, line := range f.Lines {
				out += "|" + line.Op + line.Text
			}
			lost = append(lost, out)
		}
	}
	all := strings.Join(lost, "\n")
	for _, want := range []string{"SKILL.md will be replaced", "-The owner's own text.", "mine.md will be deleted|-mine"} {
		if !strings.Contains(all, want) {
			t.Error("missing", want, "in", all)
		}
	}
	if strings.Contains(all, "same.md") {
		t.Error("an identical file is not lost:", all)
	}
}

func TestUncommittedEditsAreKept(t *testing.T) {
	l := newLibrary(t)
	l.publishNew("tea-making", "notes.md", "committed\n")
	kept := func(name, want string) {
		t.Helper()
		if b, err := os.ReadFile(filepath.Join(l.db, "skills/tea-making", name)); err != nil || string(b) != want {
			t.Error(name, "lost:", string(b), err)
		}
	}
	refused := func(why string) {
		t.Helper()
		if code := l.approve(l.review("tea-making"), false); code != 423 {
			t.Error(why, code)
		}
		if got, ok := l.served("tea-making"); !ok || l.commits() != 1 || strings.Contains(got, "updated") {
			t.Error(why, "something changed:", got, l.commits())
		}
	}
	l.mustPropose(proposal("tea-making", nil, "notes.md", "updated\n", "more.md", "updated\n"))
	// An edit of a file that would be replaced.
	write(t, l.db, "skills/tea-making/notes.md", "not yet committed\n")
	refused("edited:")
	kept("notes.md", "not yet committed\n")
	// A staged edit, with the file itself put back.
	git(t, l.db, "add", "skills/tea-making/notes.md")
	write(t, l.db, "skills/tea-making/notes.md", "committed\n")
	refused("staged:")
	git(t, l.db, "reset", "-q", "--", "skills")
	// An untracked file where a new one belongs.
	write(t, l.db, "skills/tea-making/more.md", "untracked\n")
	refused("untracked:")
	kept("more.md", "untracked\n")
	if err := os.Remove(filepath.Join(l.db, "skills/tea-making/more.md")); err != nil {
		t.Fatal(err)
	}
	// Line ends alone are not an edit.
	write(t, l.db, "skills/tea-making/notes.md", "committed\r\n")
	if code := l.approve(l.review("tea-making"), false); code != 200 {
		t.Fatal("line ends:", code)
	}
	// Remove withdraws, and deletes nothing.
	write(t, l.db, "skills/tea-making/more.md", "not yet committed\n")
	if code := l.do("POST", "/skill/remove", `{"name":"tea-making"}`, nil); code != 423 {
		t.Error("remove:", code)
	}
	kept("more.md", "not yet committed\n")
	kept("notes.md", "updated\n")
	if _, ok := l.served("tea-making"); ok || l.commits() != 2 {
		t.Error("still served, or committed", l.commits())
	}
}

func TestTheBoxIsTickedWhenTheEarlierChoiceIsUnknown(t *testing.T) {
	l := newLibrary(t)
	write(t, l.db, "skills/tea-making/SKILL.md", skillMD("tea-making", "", "Sensitive by default."))
	publish(t, l.db) // the command stores no choice
	write(t, l.db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Committed by hand."))
	commitSkills(t, l.db)
	if !l.only().Sensitive {
		t.Error("the review of the hand commit starts clear")
	}
	l.mustPropose(proposal("tea-making", nil, "x.md", "x\n"))
	for _, w := range l.skills().Waiting {
		var r reviewView
		l.do("GET", "/skill?id="+w.ID, "", &r)
		if !r.Sensitive {
			t.Error(w.Kind, "starts clear")
		}
	}
}

func TestAFailureToStoreSaysNothingOfTheServer(t *testing.T) {
	l := newLibrary(t)
	folder := filepath.Join(filepath.Dir(approvals(l.db)), "skill-proposals")
	if err := os.WriteFile(folder, []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, ok := l.propose(proposal("tea-making", nil))
	if ok || strings.Contains(out, folder) || strings.Contains(out, "/") {
		t.Error(ok, out)
	}
}
