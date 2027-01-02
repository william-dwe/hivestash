package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

type unassigned struct {
	Kind, Path, ID, Title, Version, Reason string
	Sensitive, Blocked                     bool
}

type picked struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

// unsorted is what the Review page lists, by title.
func (l *library) unsorted() map[string]unassigned {
	l.t.Helper()
	var list []unassigned
	if code := l.do("GET", "/unassigned", "", &list); code != 200 {
		l.t.Fatal("unassigned:", code)
	}
	out := map[string]unassigned{}
	for _, u := range list {
		out[u.Title] = u
	}
	return out
}

// assign gives the titled items an asset and returns the status and the message.
func (l *library) assign(asset string, titles ...string) (int, string) {
	l.t.Helper()
	list := l.unsorted()
	var items []picked
	for _, title := range titles {
		u, ok := list[title]
		if !ok {
			l.t.Fatal("not listed:", title)
		}
		items = append(items, picked{u.Kind, u.Path, u.Version})
	}
	return l.assignItems(asset, items...)
}

func (l *library) assignItems(asset string, items ...picked) (int, string) {
	l.t.Helper()
	body, _ := json.Marshal(map[string]any{"asset": asset, "items": items})
	r := httptest.NewRequest("POST", "/assign", strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+l.session)
	w := httptest.NewRecorder()
	l.panel.ServeHTTP(w, r)
	var out struct{ Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out.Error
}

func TestUnassignedList(t *testing.T) {
	l := assetLibrary(t)
	list := l.unsorted()
	var got []string
	for title, u := range list {
		s := u.Kind + " " + title
		if u.Blocked {
			s += " (blocked)"
		}
		if u.Reason != "" {
			s += ": " + u.Reason
		}
		got = append(got, s)
	}
	slices.Sort(got)
	text := strings.Join(got, "\n")
	for _, line := range []string{
		"raw captured for two: Captured under different assets: client_1, client_2",
		"raw captured twice, once without: Captured under different assets: client_1, none",
		"raw no asset",
		"skill quokka-unsorted",
		"wiki Quokka Broken (blocked): The page cannot be read. Repair its settings in the file first",
		"wiki Quokka Cited: Says client_1, but cites a source that is not in client_1 or general",
		"wiki Quokka Listed: Its asset is not one name",
		"wiki Quokka Missing",
		"wiki Quokka Unknown: client_3 is not in the config",
		"wiki Quokka Unsorted: Says client_1, but cites a source that is not in client_1 or general",
	} {
		if !slices.Contains(got, line) {
			t.Errorf("no line %q in:\n%s", line, text)
		}
	}
	for _, sorted := range []string{"Common", "Alpha Plan", "Beta Plan", "common original", "alpha-skill"} {
		if _, ok := list[sorted]; ok {
			t.Error("listed though it has an asset:", sorted)
		}
	}
	l.session = ""
	if code := l.do("GET", "/unassigned", "", nil); code != 401 {
		t.Error("anybody can list:", code)
	}
	if code, _ := l.assignItems("general"); code != 401 {
		t.Error("anybody can assign:", code)
	}
}

func TestUnassignedNotes(t *testing.T) {
	l := assetLibrary(t)
	var list []unassigned
	l.do("GET", "/unassigned", "", &list)
	var notes []picked
	for _, u := range list {
		if u.Kind != "note" {
			continue
		}
		if u.Blocked != (u.ID == "n-broken") {
			t.Error(u)
		}
		if u.ID == "n-missing" || u.ID == "n-unknown" {
			notes = append(notes, picked{u.Kind, u.Path, u.Version})
		} else if u.ID != "n-broken" {
			t.Error("listed:", u.ID)
		}
		if u.Blocked {
			if code, why := l.assignItems("client_1", picked{u.Kind, u.Path, u.Version}); code != 422 || !strings.Contains(why, "cannot be read") {
				t.Error("a note whose details cannot be read:", code, why)
			}
		}
	}
	text := read(t, l.db, "inbox/n-missing.md")
	if code, why := l.assignItems("client_1", notes...); code != 200 || len(notes) != 2 {
		t.Fatal(code, why)
	}
	var side map[string]string
	if json.Unmarshal([]byte(read(t, l.db, "inbox/n-missing.md.meta.json")), &side) != nil || side["asset"] != "client_1" || side["sensitivity"] != "normal" {
		t.Error("sidecar:", side)
	}
	if read(t, l.db, "inbox/n-missing.md") != text {
		t.Error("the note itself changed")
	}
}

func TestAssign(t *testing.T) {
	l := assetLibrary(t)
	one := l.key(`{"name":"one","roles":["reader"],"assets":["client_1"]}`)
	finds := func(id string) bool {
		_, ok := everything(t, l.base, one, "read_page", map[string]any{"page": id})
		return ok
	}
	// Assigning changes nothing else: also not that the owner verified the page.
	page := strings.Replace(read(t, l.db, "wiki/projects/missing.md"), "domain:", "verification_status: verified\nverified_at: 2026-01-31\nverified_by: me\ndomain:", 1)
	write(t, l.db, "wiki/projects/missing.md", page)
	before := l.commits()
	if code, why := l.assign("client_1", "Quokka Missing", "Quokka Listed", "captured for two", "quokka-unsorted"); code != 200 {
		t.Fatal(code, why)
	}
	if l.commits() != before+1 {
		t.Error("not one commit:", l.commits()-before)
	}
	files := git(t, l.db, "show", "--name-only", "--format=", "HEAD")
	if strings.Count(files, "\n") != 3 || strings.Count(files, ".meta.json") != 1 || strings.Contains(files, "skills/") {
		t.Error("committed:", files)
	}
	if now := read(t, l.db, "wiki/projects/missing.md"); strings.Replace(now, "asset: client_1\n", "", 1) != page {
		t.Error("the page changed otherwise:", now)
	}
	if !finds("m1id") || !finds("l1id") || !served(t, l.base, one, "quokka-unsorted") {
		t.Error("not found in its asset")
	}
	// A disputed original now has one asset, so the page that cites it is clear too.
	if !finds("x4id") {
		t.Error("the page citing the sorted original")
	}
	left := l.unsorted()
	for _, title := range []string{"Quokka Missing", "Quokka Listed", "captured for two", "quokka-unsorted", "Quokka Disputed"} {
		if _, ok := left[title]; ok {
			t.Error("still listed:", title)
		}
	}
	var approved map[string]map[string]any
	if json.Unmarshal([]byte(read(t, "", approvals(l.db))), &approved) != nil || approved["quokka-unsorted"]["asset"] != "client_1" ||
		approved["quokka-unsorted"]["date"] == nil || approved["quokka-unsorted"]["version"] == nil {
		t.Error("the approval:", approved["quokka-unsorted"])
	}
}

// What would break the rule on citations is refused, with a reason, and nothing is written.
func TestAssignKeepsTheCitationRule(t *testing.T) {
	l := assetLibrary(t)
	skills, before := read(t, "", approvals(l.db)), l.commits()
	for _, c := range []struct {
		asset  string
		titles []string
		says   []string
	}{
		{"client_1", []string{"Quokka Crossed", "Quokka Missing", "quokka-unsorted"}, []string{"Quokka Crossed", "client_2", "client_1"}},
		{"general", []string{"Quokka Upward"}, []string{"Quokka Upward", "client_1"}},
		{"client_1", []string{"Quokka Unsorted"}, []string{"Quokka Unsorted", "no asset yet"}},
		{"client_1", []string{"Quokka Nowhere"}, []string{"Quokka Nowhere", "not in raw"}},
		// The other way round: the original would leave a page behind that says another asset.
		{"client_2", []string{"no asset"}, []string{"Quokka Unsorted", "client_1", "client_2"}},
		{"client_1", []string{"Quokka Broken"}, []string{"Quokka Broken", "cannot be read"}},
	} {
		code, why := l.assign(c.asset, c.titles...)
		if code != 422 {
			t.Error(c.titles, code, why)
		}
		for _, want := range c.says {
			if !strings.Contains(why, want) {
				t.Errorf("%v: %q does not say %q", c.titles, why, want)
			}
		}
	}
	if l.commits() != before || read(t, "", approvals(l.db)) != skills {
		t.Error("something was written")
	}
	// Together they fit, and general fits every page.
	if code, why := l.assign("client_2", "no asset", "Quokka Unsorted", "Quokka Crossed"); code != 200 {
		t.Error("together:", code, why)
	}
	if code, why := l.assign("general", "captured twice, once without"); code != 200 {
		t.Error("general:", code, why)
	}
}

func TestAssignRefusals(t *testing.T) {
	l := assetLibrary(t)
	before := l.commits()
	m := l.unsorted()["Quokka Missing"]
	good := picked{m.Kind, m.Path, m.Version}
	for _, asset := range []string{"", "client_3", "Client_1", "client_1 "} {
		if code, _ := l.assignItems(asset, good); code != 400 {
			t.Errorf("asset %q: %d", asset, code)
		}
	}
	for name, item := range map[string]picked{
		"stale":         {m.Kind, m.Path, strings.Repeat("0", 64)},
		"has one":       {"wiki", "wiki/projects/alpha.md", m.Version},
		"no such":       {"wiki", "wiki/projects/nothing.md", m.Version},
		"outside":       {"wiki", "../outside.md", m.Version},
		"settings":      {"wiki", "config", m.Version},
		"other kind":    {"raw", m.Path, m.Version},
		"unknown kind":  {"index", m.Path, m.Version},
		"stale skill":   {"skill", "skills/quokka-unsorted/SKILL.md", "x"},
		"no such skill": {"skill", "skills/nothing/SKILL.md", "x"},
	} {
		if code, _ := l.assignItems("client_1", good, item); code != 409 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _ := l.assignItems("client_1"); code != 422 {
		t.Error("nothing picked:", code)
	}
	if l.commits() != before {
		t.Error("something was written")
	}
	// An agent's token is not the owner's session.
	tok := l.key(`{"name":"k","roles":["reader","writer"],"assets":["client_1"]}`)
	session := l.session
	l.session = tok["access_token"].(string)
	if code, _ := l.assignItems("client_1", good); code != 401 {
		t.Error("an agent assigned:", code)
	}
	l.session = session

	// The committer checks for itself.
	err := client.NewCommitterClient(l.socket).Assign(context.Background(),
		entity.AssetChange{Asset: "client_9", Items: []entity.AssetItem{entity.AssetItem(good)}})
	if !errors.Is(err, errorlist.ErrRefused) {
		t.Error("the committer took an unknown asset:", err)
	}
}

func TestPanelAssets(t *testing.T) {
	l := assetLibrary(t)
	write(t, l.db, "config", `{"domains":["projects"],"max_attachment_bytes":5242880,"assets":["client_2","general","client_1"]}`)
	var out struct{ Assets []string }
	if code := l.do("GET", "/assets", "", &out); code != 200 || strings.Join(out.Assets, " ") != "general client_2 client_1" {
		t.Error(code, out)
	}
	var pages []struct{ ID, Asset string }
	l.do("GET", "/pages?kind=wiki", "", &pages)
	seen := map[string]string{}
	for _, p := range pages {
		seen[p.ID] = p.Asset
	}
	if seen["a1id"] != "client_1" || seen["c0id"] != "general" || seen["m1id"] != "" || seen["x1id"] != "" {
		t.Error("the lists' assets:", seen)
	}
}
