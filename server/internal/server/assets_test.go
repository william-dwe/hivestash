package server_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// assetsOf reads the config of the hivestash-db in db, as serve does.
func assetsOf(db string) func() []string { return repository.NewHivestashDBReader(db).Assets }

const threeAssets = `{"domains":["projects"],"max_attachment_bytes":5242880,"assets":["general","client_1","client_2"]}`

// rawItem puts an original in raw/, captured once under each asset, and returns its id.
func rawItem(t *testing.T, db, text string, assets ...string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(text))
	id := hex.EncodeToString(sum[:])
	var captures []map[string]string
	for _, a := range assets {
		c := map[string]string{"source": "made-up", "author": "a", "date": "2026-01-31", "sensitivity": "normal"}
		if a != "" {
			c["asset"] = a
		}
		captures = append(captures, c)
	}
	meta, _ := json.Marshal(map[string]any{"captures": captures})
	write(t, db, "raw/"+id+".md", text)
	write(t, db, "raw/"+id+".meta.json", string(meta))
	return id
}

// assetPage is a normal page; an empty asset leaves the field out.
func assetPage(id, title, asset, rest, body string, sources ...string) string {
	if asset != "" {
		asset = "asset: " + asset + "\n"
	}
	return "---\nid: " + id + "\ntitle: " + title + "\n" + asset + "sensitivity: normal\ndomain: projects\nsources: [" +
		strings.Join(sources, ", ") + "]\n" + rest + "---\n" + body + "\n"
}

// assetLibrary holds one document of each kind per asset, and every way for an asset not to be
// known. What only the owner or client_2 may see says "quokka".
func assetLibrary(t *testing.T) *library {
	t.Helper()
	l := newLibrary(t)
	write(t, l.db, "config", threeAssets)
	one, two := rawItem(t, l.db, "first original", "client_1"), rawItem(t, l.db, "second original", "client_2")
	both := rawItem(t, l.db, "captured for two", "client_1", "client_2")
	half := rawItem(t, l.db, "captured twice, once without", "client_1", "")
	none, common := rawItem(t, l.db, "no asset", ""), rawItem(t, l.db, "common original", "general")
	links := "[[Beta Plan]] [[beta book|label]] [[Beta Plan#Beta Part]] [[beta-file]] [[b2id]] [[Common]]"
	for name, text := range map[string]string{
		"common":    assetPage("c0id", "Common", "general", "relations:\n  uses: [Beta Plan, Beta Book, Alpha Plan]\n", "lighthouse common "+links, common),
		"alpha":     assetPage("a1id", "Alpha Plan", "client_1", "", "lighthouse alpha "+links+"\n\n## Alpha Part\n\ndetail", one, common),
		"beta-file": assetPage("b2id", "Beta Plan", "client_2", "aliases: [Beta Book]\n", "lighthouse quokka\n\n## Beta Part\n\nquokka detail", two),
		"missing":   assetPage("m1id", "Quokka Missing", "", "", "lighthouse quokka"),
		"unknown":   assetPage("u1id", "Quokka Unknown", "client_3", "", "lighthouse quokka"),
		"listed":    assetPage("l1id", "Quokka Listed", "[client_1, client_2]", "", "lighthouse quokka"),
		"crossed":   assetPage("x1id", "Quokka Crossed", "client_1", "", "lighthouse quokka", two),
		"cited":     assetPage("x2id", "Quokka Cited", "client_1", "", "lighthouse quokka [src:"+two[:16]+"]", one),
		"upward":    assetPage("x3id", "Quokka Upward", "general", "", "lighthouse quokka", one),
		"disputed":  assetPage("x4id", "Quokka Disputed", "client_1", "", "lighthouse quokka", both),
		"halved":    assetPage("x5id", "Quokka Halved", "client_1", "", "lighthouse quokka", half),
		"unsorted":  assetPage("x6id", "Quokka Unsorted", "client_1", "", "lighthouse quokka", none),
		"nowhere":   assetPage("x7id", "Quokka Nowhere", "client_1", "", "lighthouse quokka", strings.Repeat("0", 64)),
		"broken":    "---\nid: x8id\ntitle: Quokka Broken\nasset: client_1\nnot valid\n---\nlighthouse quokka\n",
	} {
		write(t, l.db, "wiki/projects/"+name+".md", text)
	}
	for name, meta := range map[string]string{
		"n-alpha":   `{"sensitivity":"normal","asset":"client_1"}`,
		"n-beta":    `{"sensitivity":"normal","asset":"client_2"}`,
		"n-missing": `{"sensitivity":"normal"}`,
		"n-unknown": `{"sensitivity":"normal","asset":"client_3"}`,
		"n-broken":  `{"sensitivity":"normal","asset":"client_1","date":7}`,
	} {
		word := "quokka"
		if name == "n-alpha" {
			word = "alpha"
		}
		write(t, l.db, "inbox/"+name+".md", "lighthouse "+word+" note "+links)
		write(t, l.db, "inbox/"+name+".md.meta.json", meta)
	}
	for _, name := range []string{"common-skill", "alpha-skill", "quokka-skill", "quokka-unsorted"} {
		write(t, l.db, "skills/"+name+"/SKILL.md", skillMD(name, normal, "do "+name))
	}
	commitSkills(t, l.db)
	for name, asset := range map[string]string{"common-skill": "general", "alpha-skill": "client_1", "quokka-skill": "client_2"} {
		if out, err := manage(l.db, name, "approve", name, "-asset", asset); err != nil {
			t.Error(out, err)
		}
	}
	if out, err := manage(l.db, "quokka-unsorted", "approve", "quokka-unsorted", "-asset", "general"); err != nil {
		t.Error(out, err)
	}
	var approved map[string]map[string]any // as a list from before has it
	if err := json.Unmarshal([]byte(read(t, "", approvals(l.db))), &approved); err != nil {
		t.Fatal(err)
	}
	delete(approved["quokka-unsorted"], "asset")
	b, _ := json.Marshal(approved)
	write(t, "", approvals(l.db), string(b))
	return l
}

// key makes a key from the panel's input and returns it as a token.
func (l *library) key(input string) map[string]any {
	l.t.Helper()
	var out struct{ Key string }
	if code := l.do("POST", "/keys", input, &out); code != 200 {
		l.t.Fatal("key:", code, input)
	}
	return map[string]any{"access_token": out.Key}
}

// signIn approves a new app, as the consent page does, with these assets.
func (l *library) signIn(grant string, sensitive bool, assets ...string) (string, map[string]any) {
	l.t.Helper()
	client := register(l.t, l.base, back)
	form := choice(grant, assets...)
	if sensitive {
		form.Set("sensitive", "yes")
	}
	res := consent(l.t, l.base+"/authorize?"+query(l.base, client, back).Encode(), password, form)
	loc, _ := url.Parse(res.Header.Get("Location"))
	status, out := token(l.t, l.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {client},
		"code": {loc.Query().Get("code")}, "redirect_uri": {back}, "code_verifier": {verifier}})
	if status != 200 {
		l.t.Fatal(status, out)
	}
	return client, out
}

func TestAgentFindsOnlyItsOwnAssets(t *testing.T) {
	l := assetLibrary(t)
	_, signedIn := l.signIn("capture", false, "general", "client_1")
	_, seesSensitive := l.signIn("capture", true, "general", "client_1")
	for who, tok := range map[string]map[string]any{
		"key":                      l.key(`{"name":"k","roles":["reader","writer"],"assets":["general","client_1"]}`),
		"key that sees sensitive":  l.key(`{"name":"s","roles":["reader","writer"],"assets":["general","client_1"],"sensitive":true}`),
		"sign-in":                  signedIn,
		"sign-in, sees sensitive ": seesSensitive,
	} {
		t.Run(who, func(t *testing.T) {
			clean := func(where, text string) {
				t.Helper()
				for _, leak := range []string{"quokka", "beta", "b2id", "client_2", "client_3"} {
					if strings.Contains(strings.ToLower(text), leak) {
						t.Errorf("%s shows %q: %s", where, leak, text)
					}
				}
			}
			ask := func(tool string, args map[string]any) (string, bool) {
				t.Helper()
				return everything(t, l.base, tok, tool, args)
			}

			found, ok := ask("search", map[string]any{"query": "lighthouse"})
			for _, want := range []string{"Common", "Alpha Plan", "n-alpha"} {
				if !ok || !strings.Contains(found, want) {
					t.Error("search misses", want, found)
				}
			}
			clean("search", found)
			for _, q := range []string{"quokka", "b2id", "n-beta", "x1id", "beta", "client_2"} {
				if out, _ := ask("search", map[string]any{"query": q}); !strings.Contains(out, "No matches.") {
					t.Error("search for", q, "found", out)
				}
			}

			missing, _ := ask("read_page", map[string]any{"page": "no-such-page"})
			hidden := []string{"b2id", "Beta Plan", "beta plan", "Beta Book", "wiki/projects/beta-file.md", "n-beta", "inbox/n-beta.md",
				"n-missing", "n-unknown", "n-broken", "x8id", "wiki/projects/broken.md"}
			for _, name := range []string{"missing", "unknown", "listed", "crossed", "cited", "upward", "disputed", "halved", "unsorted", "nowhere"} {
				hidden = append(hidden, "wiki/projects/"+name+".md", "Quokka "+strings.ToUpper(name[:1])+name[1:])
			}
			for _, page := range hidden {
				for _, section := range []string{"", "Beta Part", "nothing"} {
					args := map[string]any{"page": page}
					if section != "" {
						args["section"] = section
					}
					if out, ok := ask("read_page", args); ok || out != missing {
						t.Error("read", page, section, out)
					}
				}
			}
			for _, page := range []string{"c0id", "wiki/projects/common.md", "Common", "Alpha Plan", "n-alpha"} {
				out, ok := ask("read_page", map[string]any{"page": page})
				if !ok || !strings.Contains(out, "[[hidden]]") || !strings.Contains(out, "[[Common]]") {
					t.Error("read", page, out)
				}
				clean("read "+page, out)
			}
			if out, _ := ask("read_page", map[string]any{"page": "Common"}); !strings.Contains(out, "uses: [hidden, hidden, Alpha Plan]") {
				t.Error("relations:", out)
			}
			if out, ok := ask("read_page", map[string]any{"page": "Alpha Plan", "section": "Alpha Part"}); !ok || !strings.Contains(out, "detail") {
				t.Error("section:", out)
			}

			skills, _ := ask("list_skills", nil)
			clean("list_skills", skills)
			if !strings.Contains(skills, "common-skill") || !strings.Contains(skills, "alpha-skill") {
				t.Error("list_skills:", skills)
			}
			noSkill, _ := ask("get_skill", map[string]any{"name": "no-such-skill"})
			for _, name := range []string{"quokka-skill", "quokka-unsorted"} {
				if out, ok := ask("get_skill", map[string]any{"name": name}); ok || out != noSkill {
					t.Error("get_skill", name, out)
				}
			}
			if out, ok := ask("get_skill", map[string]any{"name": "alpha-skill"}); !ok {
				t.Error("get_skill:", out)
			}

			rules, ok := ask("get_rules", nil)
			if !ok || !strings.Contains(rules, "Assets this connection holds: client_1, general") {
				t.Error("get_rules does not say what it holds:", rules)
			}
			clean("get_rules", rules)

			// A note and a proposal go only where the agent belongs. The refusal is the same
			// whether the asset exists or not.
			for tool, args := range map[string]map[string]any{
				"capture":       {"text": "a made-up walrus", "source": "chat", "sensitivity": "normal"},
				"propose_skill": proposal("walrus-care", nil),
			} {
				with := func(asset string) (string, bool) {
					if args["asset"] = asset; asset == "" {
						delete(args, "asset")
					}
					return ask(tool, args)
				}
				unheld, ok := with("client_2")
				if other, ok2 := with("client_77"); ok || ok2 || other != unheld {
					t.Error(tool, "tells assets apart:", unheld, other)
				}
				clean(tool, unheld)
				out, ok := with("")
				if ok || !strings.Contains(out, "client_1, general") {
					t.Error(tool, "did not ask which asset:", out)
				}
				clean(tool, out)
				if out, ok := with("client_1"); !ok {
					t.Error(tool, out)
				}
			}
			// Its own note cannot be used to ask which names exist elsewhere.
			out, ok := ask("capture", map[string]any{"text": "see [[Beta Plan]] and [[Never Written]] and [[Common]]", "source": "chat",
				"sensitivity": "normal", "asset": "client_1"})
			if !ok {
				t.Fatal(out)
			}
			id := strings.TrimSpace(strings.TrimPrefix(out, "Saved as "))
			if out, _ := ask("read_page", map[string]any{"page": id}); !strings.Contains(out, "see [[hidden]] and [[hidden]] and [[Common]]") {
				t.Error("a note tells hidden and missing pages apart:", out)
			}
		})
	}
	if r := l.review("walrus-care"); r.Asset != "client_1" {
		t.Error("the owner is not shown the proposed asset:", r.Asset)
	}

	// The other side: an agent of client_2 alone sees that and no more.
	_, other := l.signIn("capture", false, "client_2")
	if out, _ := everything(t, l.base, other, "search", map[string]any{"query": "lighthouse"}); !strings.Contains(out, "Beta Plan") ||
		!strings.Contains(out, "n-beta") || strings.Contains(out, "Alpha") || strings.Contains(out, "Common") || strings.Contains(out, "Quokka ") {
		t.Error("client_2:", out)
	}
	out, ok := everything(t, l.base, other, "capture", map[string]any{"text": "zebra", "source": "chat", "sensitivity": "normal"})
	if !ok || !strings.Contains(read(t, l.db, "inbox/"+strings.TrimSpace(strings.TrimPrefix(out, "Saved as "))+".md.meta.json"), `"asset":"client_2"`) {
		t.Error("with one asset it need not be said:", out)
	}
}

// isNotSet reports whether a tool said that the owner has to set the connection's assets. It may
// name none.
func isNotSet(out string) bool {
	return strings.Contains(out, "assets of this connection are not set") && strings.Contains(out, "owner") &&
		!strings.Contains(out, "general") && !strings.Contains(out, "client_")
}

func toolNames(t *testing.T, base string, tok map[string]any) (names []string) {
	t.Helper()
	ctx := context.Background()
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: base + "/mcp", DisableStandaloneSSE: true, HTTPClient: &http.Client{Transport: bearer(tok["access_token"].(string))}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// Every tool there is refuses, so that a new one cannot be forgotten.
func TestNoToolWorksUntilAssetsAreSet(t *testing.T) {
	l := assetLibrary(t)
	_, signedIn := l.signIn("capture", true)
	gone := l.key(`{"name":"gone","roles":["reader","writer"],"assets":["client_2"]}`)
	write(t, l.db, "config", strings.Replace(threeAssets, `,"client_2"`, "", 1))
	good := map[string]map[string]any{
		"get_rules": nil, "list_skills": nil, "search": {"query": "lighthouse"}, "read_page": {"page": "c0id"}, "get_skill": {"name": "common-skill"},
		"capture":       {"text": "a made-up walrus", "source": "chat", "sensitivity": "normal", "asset": "general"},
		"propose_skill": proposal("walrus-care", map[string]any{"asset": "general"}),
	}
	before := l.commits()
	for who, tok := range map[string]map[string]any{
		"old key": l.key(`{"name":"old","permission":"capture","sensitive":true}`), "sign-in": signedIn, "asset is gone": gone,
		"reader": l.key(`{"name":"r","roles":["reader"]}`), "writer": l.key(`{"name":"w","roles":["writer"]}`),
	} {
		tools := toolNames(t, l.base, tok)
		if len(tools) != len(good) {
			t.Fatal("the tools changed; add the new one here:", tools)
		}
		for _, tool := range tools {
			if out, ok := everything(t, l.base, tok, tool, good[tool]); ok || !isNotSet(out) {
				t.Errorf("%s, %s: %v %s", who, tool, ok, out)
			}
		}
	}
	if l.commits() != before || len(l.skills().Waiting) != 0 {
		t.Error("something was saved")
	}
}

// An agent cannot learn which names exist elsewhere: a link or relation to what it may not see and
// one to nothing at all look the same, in its own notes and in the pages it can read.
func TestHiddenAndMissingNamesLookTheSame(t *testing.T) {
	l := assetLibrary(t)
	for _, name := range []string{"broken", "listed"} { // names that are not known hide every other one too
		if err := os.Remove(filepath.Join(l.db, "wiki/projects", name+".md")); err != nil {
			t.Fatal(err)
		}
	}
	write(t, l.db, "wiki/projects/hush.md", strings.Replace(assetPage("h1id", "Hush Plan", "client_1", "aliases: [Hush Book]\n", "x"), "sensitivity: normal", "sensitivity: sensitive", 1))
	tok := l.key(`{"name":"k","roles":["reader","writer"],"assets":["general","client_1"]}`)
	reads := func(page string) string {
		t.Helper()
		out, ok := everything(t, l.base, tok, "read_page", map[string]any{"page": page})
		if !ok {
			t.Fatal(page, out)
		}
		_, out, _ = strings.Cut(out, "\nversion: ")
		_, out, _ = strings.Cut(out, "\n") // the version follows from the text
		return out
	}
	guess := func(name string) (note, page string) {
		t.Helper()
		text := "see [[" + name + "]], [[ " + strings.ToUpper(name) + "#Part|label]] and [[Common]]"
		out, ok := everything(t, l.base, tok, "capture", map[string]any{"text": text, "source": "chat", "sensitivity": "normal", "asset": "client_1"})
		if !ok {
			t.Fatal(out)
		}
		write(t, l.db, "wiki/projects/guess.md", assetPage("g1id", "Guess", "general",
			"relations:\n  uses: ["+name+", \""+name+"#Part\", Common, \"Common#Part\"]\n  part_of: ["+name+"]\n", text))
		return reads(strings.TrimSpace(strings.TrimPrefix(out, "Saved as "))), reads("g1id")
	}
	note, page := guess("Never Written")
	if !strings.Contains(note, "see [[hidden]], [[hidden]] and [[Common]]") || !strings.Contains(page, "see [[hidden]], [[hidden]] and [[Common]]") ||
		!strings.Contains(page, `uses: [hidden, "hidden", Common, "Common#Part"]`) {
		t.Error("missing:", note, page)
	}
	for _, name := range []string{"Beta Plan", "beta book", "beta-file", "b2id", "n-beta", "Quokka Unsorted", "Quokka Missing", "Hush Plan", "Hush Book", "client_2"} {
		if n, p := guess(name); n != note || p != page {
			t.Errorf("%s can be told from a name that does not exist:\n%s\n%s", name, n, p)
		}
	}
}

// Without a list of assets that can be read, nothing is anybody's.
func TestNoKnownAssetsShowsNothing(t *testing.T) {
	l := assetLibrary(t)
	tok := l.key(`{"name":"k","roles":["reader","writer"],"assets":["general","client_1","client_2"],"sensitive":true}`)
	if out, _ := everything(t, l.base, tok, "search", map[string]any{"query": "lighthouse"}); !strings.Contains(out, "Common") {
		t.Fatal(out)
	}
	for what, config := range map[string]string{
		"no list": `{"domains":["projects"],"max_attachment_bytes":5242880}`, "damaged": threeAssets[:60], "empty": "",
		"not a list":     `{"domains":["projects"],"max_attachment_bytes":5242880,"assets":"general"}`,
		"only bad names": `{"domains":["projects"],"max_attachment_bytes":5242880,"assets":["","General","client 1"]}`, "gone": "-",
	} {
		if write(t, l.db, "config", config); config == "-" {
			if err := os.Remove(filepath.Join(l.db, "config")); err != nil {
				t.Fatal(err)
			}
		}
		search, _ := everything(t, l.base, tok, "search", map[string]any{"query": "lighthouse"})
		skills, _ := everything(t, l.base, tok, "list_skills", nil)
		rules, _ := everything(t, l.base, tok, "get_rules", nil)
		if !isNotSet(search) || !isNotSet(skills) || !isNotSet(rules) {
			t.Error(what, search, skills, rules)
		}
		if out, ok := everything(t, l.base, tok, "propose_skill", proposal("walrus-care", map[string]any{"asset": "client_1"})); ok {
			t.Error(what, "proposed:", out)
		}
	}
}

// The committer checks for itself: whoever reaches its socket cannot file a note nowhere.
func TestCommitterRefusesAnUnknownAsset(t *testing.T) {
	db := savingDB(t)
	h, start := committer(t, db), commits(t, db)
	for _, asset := range []any{nil, "", "client_1", "General", "general "} {
		in := note("")
		if in["asset"] = asset; asset == nil {
			delete(in, "asset")
		}
		if code, out := post(h, "/capture", in); code != 422 || commits(t, db) != start {
			t.Error(asset, code, out)
		}
	}
	in := note("")
	in["asset"] = "general"
	if code, out := post(h, "/capture", in); code != 200 || !strings.Contains(read(t, db, "inbox/"+out+".md.meta.json"), `"asset":"general"`) {
		t.Error(code, out)
	}
}

func TestKeyInput(t *testing.T) {
	l := newLibrary(t)
	write(t, l.db, "config", threeAssets)
	for _, bad := range []string{
		`{"name":"k","roles":[]}`, `{"name":"k","roles":["reader","admin"]}`, `{"name":"k","roles":["Reader"]}`, `{"name":"k"}`,
		`{"name":"k","roles":["reader"],"assets":["client_9"]}`, `{"name":"k","roles":["reader"],"assets":[""]}`,
		`{"name":"k","permission":"read","roles":["writer"]}`,
	} {
		if code := l.do("POST", "/keys", bad, nil); code != 400 {
			t.Error(bad, code)
		}
	}
	type line struct {
		Client, Name          string
		Scopes, Roles, Assets []string
	}
	shows := func(name, scopes, roles, assets string) (client string) {
		t.Helper()
		var list []line
		l.do("GET", "/agents", "", &list)
		for _, a := range list {
			if a.Name == name {
				if strings.Join(a.Scopes, " ") != scopes || strings.Join(a.Roles, " ") != roles || strings.Join(a.Assets, " ") != assets {
					t.Errorf("%s: %+v", name, a)
				}
				return a.Client
			}
		}
		t.Fatal("no", name)
		return ""
	}
	// What today's web app sends still works, and grants no asset.
	old := l.key(`{"name":"old","permission":"capture","sensitive":true}`)
	id := shows("old", "capture sensitive", "reader writer", "")
	if out, _ := everything(t, l.base, old, "search", map[string]any{"query": "lighthouse"}); !isNotSet(out) {
		t.Error("an old input gave access:", out)
	}
	if out, ok := capture(t, l.base, old); ok {
		t.Error("saved without an asset:", out)
	}
	change := func(body string, want int) {
		t.Helper()
		if code := l.do("POST", "/permission", `{"client":"`+id+`",`+body+`}`, nil); code != want {
			t.Error(body, code)
		}
	}
	change(`"roles":["writer","reader","reader"],"assets":["client_1","general","general"]`, 200)
	shows("old", "capture", "reader writer", "client_1 general")
	change(`"permission":"read"`, 200) // the web app again: it changes the role and neither adds nor takes assets
	shows("old", "read", "reader", "client_1 general")
	change(`"roles":["reader"],"assets":["client_9"]`, 400)
	change(`"assets":["general"]`, 400)
	shows("old", "read", "reader", "client_1 general")
	change(`"roles":["writer"],"assets":[]`, 200)
	shows("old", "save", "writer", "")
}

// Keys made before there were lists, and ones an older version changed since, never gain from it.
func TestOldKeysGainNothing(t *testing.T) {
	state := filepath.Join(t.TempDir(), "private.db")
	exec := func(q string, args ...any) {
		t.Helper()
		db, err := sql.Open("sqlite", state)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE keys(id TEXT PRIMARY KEY, name TEXT, hash TEXT UNIQUE, token TEXT, scopes TEXT, created INTEGER, used INTEGER NOT NULL DEFAULT 0)`)
	exec(`CREATE TABLE ops(n INTEGER PRIMARY KEY, at INTEGER, op TEXT, data TEXT); CREATE TABLE revoked(client TEXT PRIMARY KEY, at INTEGER)`)
	for scope, c := range map[string]string{"read": "1", "save": "2", "capture": "3", "maintain": "4"} {
		sum := sha256.Sum256([]byte("hsk_" + scope))
		exec(`INSERT INTO keys(id, name, hash, token, scopes, created) VALUES(?, ?, ?, ?, ?, ?)`, "key-"+c, scope, hex.EncodeToString(sum[:]),
			"hsk_"+scope, `["`+scope+`","sensitive"]`, 1)
	}
	roles := map[string]string{"read": "reader", "save": "writer", "capture": "reader writer", "maintain": "reader writer"}
	check := func() {
		t.Helper()
		list, err := repository.Agents(state)
		if err != nil || len(list) != 4 {
			t.Fatal(list, err)
		}
		for _, a := range list {
			if strings.Join(a.Roles, " ") != roles[a.Name] || len(a.Assets) != 0 || a.Scopes[0] != a.Name {
				t.Errorf("%+v", a)
			}
		}
	}
	check() // as the command reads it, before any server has opened it

	db, socket := knowledgeBase(t)
	router, err := server.NewRouter(server.Config{BaseURL: "http://127.0.0.1:1", Password: password, Database: state, Tools: server.Tools(db, socket, "", "")})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(router)
	defer srv.Close()
	check()
	for scope, role := range roles {
		tok := map[string]any{"access_token": "hsk_" + scope}
		if out, ok := everything(t, srv.URL, tok, "search", map[string]any{"query": "lighthouse"}); ok || !isNotSet(out) {
			t.Error(scope, role, "search:", out)
		}
		if out, ok := capture(t, srv.URL, tok); ok {
			t.Error(scope, "saved:", out)
		}
	}
	// An older version knows only the scopes. What it takes away stays away.
	exec(`UPDATE keys SET roles = '["reader","writer"]', assets = '["general"]', scopes = '["read"]' WHERE id = 'key-3'`)
	tok := map[string]any{"access_token": "hsk_capture"}
	if out, ok := capture(t, srv.URL, tok); ok {
		t.Error("a role came back:", out)
	}
	if out, _ := everything(t, srv.URL, tok, "search", map[string]any{"query": "lighthouse"}); !strings.Contains(out, "open") {
		t.Error("search:", out)
	}
}

func TestSignInAssets(t *testing.T) {
	db, socket := knowledgeBase(t)
	write(t, db, "config", threeAssets)
	p := newPanel(t, server.Config{Assets: assetsOf(db)})
	p.config.Tools = server.Tools(db, socket, "", "")
	p.restart()
	l := &library{t: t, db: db, base: p.base}
	holds := func(tok map[string]any, want string) {
		t.Helper()
		out, _ := everything(t, p.base, tok, "get_rules", nil)
		if want == "none" && !isNotSet(out) || want != "none" && !strings.Contains(out, "Assets this connection holds: "+want+"\n") {
			t.Error("want", want, out[max(0, len(out)-200):])
		}
	}
	listed := func(client, want string) {
		t.Helper()
		list, err := repository.Agents(p.state)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list {
			if a.ClientID == client && strings.Join(a.Assets, " ") != want {
				t.Errorf("listed with %q, want %q", a.Assets, want)
			}
		}
	}
	client, tok := l.signIn("capture", false, "client_1", "general", "general")
	if b, _ := json.Marshal(tok); strings.Contains(string(b), "client_1") {
		t.Error("the token response names an asset:", string(b))
	}
	holds(tok, "client_1, general")
	listed(client, "client_1 general")
	oldClient, old := l.signIn("capture", false) // as today's page does
	holds(old, "none")

	// Renewals, before and after a restart, carry the same assets and add none, whatever they ask for.
	for range 2 {
		for _, more := range []url.Values{{"asset": {"client_2"}}, {"assets": {"client_2"}}} {
			form := url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {tok["refresh_token"].(string)}}
			for k, v := range more {
				form[k] = v
			}
			status, out := token(t, p.base, form)
			if status != 200 {
				t.Fatal(status, out)
			}
			tok = out
			holds(tok, "client_1, general")
		}
		status, out := p.renew(oldClient, old)
		if status != 200 {
			t.Fatal(status, out)
		}
		old = out
		holds(old, "none")
		p.restart()
		holds(tok, "client_1, general")
		holds(old, "none")
	}
	listed(client, "client_1 general")
	listed(oldClient, "")

	// A record from before, without the list and even without a session, still loads and holds nothing.
	p.sql(`UPDATE ops SET data = json_remove(data, '$.Session.extra') WHERE json_extract(data, '$.Client') = ?`, client)
	p.restart()
	holds(tok, "none")
	listed(client, "")
	if status, out := p.renew(client, tok); status != 200 {
		t.Error(status, out)
	} else {
		holds(out, "none")
	}
}

// Nobody learns an asset's name from signing in, before the password or after a wrong guess.
func TestSigningInNamesNoAsset(t *testing.T) {
	l := assetLibrary(t)
	client := register(t, l.base, back)
	clean := func(where string, res *http.Response, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if text := string(b); strings.Contains(text, "client_1") || strings.Contains(text, "client_2") || strings.Contains(strings.ToLower(text), "asset") {
			t.Error(where, "names an asset:", text)
		}
		return res.Status + string(b)
	}
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server", "/authorize?" + query(l.base, client, back).Encode()} {
		res, err := http.Get(l.base + path)
		clean(path, res, err)
	}
	res, err := http.Post(l.base+"/register", "application/json", strings.NewReader(`{"client_name":"x","redirect_uris":["`+back+`"]}`))
	clean("register", res, err)
	answer := func(asset string) string {
		res, err := noFollow.PostForm(l.base+"/authorize?"+query(l.base, client, back).Encode(),
			url.Values{"password": {"no"}, "role": {"reader"}, "asset": {asset}})
		return clean("wrong password", res, err)
	}
	if a := answer("client_88"); strings.HasPrefix(a, "303") || a != answer("client_2") {
		t.Error("wrong password", a)
	}
	// An asset in the address, which the app writes, is not the owner's choice.
	q := query(l.base, client, back)
	q.Set("asset", "client_2")
	res = consent(t, l.base+"/authorize?"+q.Encode(), password, choice("read"))
	loc, _ := url.Parse(res.Header.Get("Location"))
	status, tok := token(t, l.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {client},
		"code": {loc.Query().Get("code")}, "redirect_uri": {back}, "code_verifier": {verifier}})
	if status != 200 {
		t.Fatal(tok)
	}
	if out, _ := everything(t, l.base, tok, "get_rules", nil); !isNotSet(out) {
		t.Error("the app chose its own asset:", out)
	}
}

func TestOwnerChoosesTheAssetOfASkill(t *testing.T) {
	l := assetLibrary(t)
	tok := l.key(`{"name":"k","roles":["reader","writer"],"assets":["client_1"]}`)
	if out, err := manage(l.db, "alpha-skill", "approve", "alpha-skill", "-asset", "client_9"); err == nil {
		t.Error("approved for an asset that is not in the config:", out)
	}
	if !served(t, l.base, tok, "alpha-skill") {
		t.Error("a refused approval changed the list")
	}
	if out, err := manage(l.db, "alpha-skill", "approve", "alpha-skill", "-asset", "client_2"); err != nil || !strings.Contains(out, "asset: client_2") {
		t.Error(out, err)
	}
	if served(t, l.base, tok, "alpha-skill") {
		t.Error("still served to client_1")
	}

	// A proposal's asset is a suggestion. The owner has to choose.
	if out, ok := everything(t, l.base, tok, "propose_skill", proposal("walrus-care", nil)); !ok {
		t.Fatal(out)
	}
	r := l.review("walrus-care")
	choose := func(asset string) int {
		body, _ := json.Marshal(map[string]any{"id": r.ID, "token": r.Token, "asset": asset})
		return l.do("POST", "/skill/approve", string(body), nil)
	}
	before := l.commits()
	for _, asset := range []string{"", "client_9", "Client_1"} {
		if code := choose(asset); r.Asset != "client_1" || code != 400 || l.commits() != before || served(t, l.base, tok, "walrus-care") {
			t.Error("without the owner's choice:", asset, code)
		}
	}
	if code := choose("client_1"); code != 200 || !served(t, l.base, tok, "walrus-care") {
		t.Error("the owner's choice:", code)
	}
}

// The index is one file for everybody who reads the folder.
func TestIndexHoldsOnlyGeneralPages(t *testing.T) {
	db := t.TempDir()
	write(t, db, "config", threeAssets)
	source := map[string]string{"general": rawItem(t, db, "s", "general"), "client_1": rawItem(t, db, "c", "client_1"), "": rawItem(t, db, "n", "")}
	for i, p := range []struct{ title, asset, from, sensitivity string }{
		{"Open", "general", "general", "normal"}, {"Alpha", "client_1", "client_1", "normal"}, {"Unsorted", "", "general", "normal"},
		{"Secret", "general", "general", "sensitive"}, {"Doubtful", "general", "", "normal"},
	} {
		id, field := source[p.from], ""
		if p.asset != "" {
			field = "asset: " + p.asset + "\n"
		}
		write(t, db, "wiki/projects/p"+string(rune('0'+i))+".md", "---\nid: 0000000000000000000000000"+string(rune('0'+i))+"\ntitle: "+p.title+"\ntype: concept\n"+field+
			"domain: projects\nverification_status: unverified\nvisibility: private\nsensitivity: "+p.sensitivity+
			"\nupdated: 2026-01-31\nsources: ["+id+"]\n---\nA claim. [src:"+id[:16]+"]\n")
	}
	if err := vault.Index(db); err != nil {
		r, _ := vault.Validate(db)
		t.Fatal(err, r.Errors)
	}
	index := read(t, db, "index.md")
	if !strings.Contains(index, "[Open]") || strings.Count(index, "- [") != 1 {
		t.Error(index)
	}
}
