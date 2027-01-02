package server_test

import (
	"net/url"
	"strings"
	"testing"
)

type movable struct {
	picked
	Reason string
	Assets []struct {
		Name  string
		Wider bool
	}
}

// movable is what the page view knows about moving an item.
func (l *library) movable(path string) movable {
	l.t.Helper()
	var m movable
	if code := l.do("GET", "/move?path="+url.QueryEscape(path), "", &m); code != 200 {
		l.t.Fatal(path, code)
	}
	return m
}

func (l *library) move(path, asset string) (int, string) {
	l.t.Helper()
	return l.assignItems(asset, l.movable(path).picked)
}

func TestMove(t *testing.T) {
	l := assetLibrary(t)
	one := l.key(`{"name":"one","roles":["reader"],"assets":["client_1"]}`)
	two := l.key(`{"name":"two","roles":["reader"],"assets":["client_2"]}`)
	reads := func(tok map[string]any, page string) bool {
		_, ok := everything(t, l.base, tok, "read_page", map[string]any{"page": page})
		return ok
	}
	text := strings.Replace(read(t, l.db, "wiki/projects/common.md"), "domain:", "verification_status: verified\nverified_at: 2026-01-31\nverified_by: me\ndomain:", 1)
	write(t, l.db, "wiki/projects/common.md", text)
	shown := l.movable("wiki/projects/common.md").picked
	if code, why := l.assignItems("client_1", shown); code != 200 || !reads(one, "c0id") || reads(two, "c0id") {
		t.Error("a page:", code, why)
	}
	if now := read(t, l.db, "wiki/projects/common.md"); now != strings.Replace(text, "asset: general", "asset: client_1", 1) {
		t.Error("the page changed otherwise:", now)
	}
	if code, _ := l.assignItems("client_2", shown); code != 409 {
		t.Error("moved from where it no longer is:", code)
	}
	if code, why := l.move("inbox/n-alpha.md", "client_2"); code != 200 || reads(one, "n-alpha") || !reads(two, "n-alpha") {
		t.Error("a note:", code, why)
	}
	const skill = "skills/alpha-skill/SKILL.md"
	shown = l.movable(skill).picked
	if code, why := l.assignItems("client_2", shown); code != 200 || served(t, l.base, one, "alpha-skill") || !served(t, l.base, two, "alpha-skill") {
		t.Error("a skill:", code, why)
	}
	if code, _ := l.assignItems("general", shown); code != 409 {
		t.Error("a skill moved from where it no longer is:", code)
	}

	// The rule on citations holds here too, both ways.
	before, raw := l.commits(), rawItem(t, l.db, "first original", "client_1")
	raw = "raw/" + raw + ".md"
	for path, says := range map[string]string{"wiki/projects/alpha.md": "cites source", raw: "Alpha Plan"} {
		if code, why := l.move(path, "client_2"); code != 422 || !strings.Contains(why, says) || strings.Contains(why, "Select") {
			t.Error(path, code, why)
		}
	}
	if l.commits() != before {
		t.Error("something was written")
	}
	if code, why := l.move(raw, "general"); code != 200 || !reads(one, "a1id") {
		t.Error("an original:", code, why)
	}
	// Without an asset it works as on the Review page.
	if code, why := l.move("wiki/projects/missing.md", "client_1"); code != 200 || !reads(one, "m1id") {
		t.Error("a page without one:", code, why)
	}
	if m := l.movable("wiki/projects/broken.md"); !strings.Contains(m.Reason, "cannot be read") {
		t.Error("a page that has to be repaired:", m)
	}
	for _, path := range []string{"", "config", "wiki/projects/nothing.md", "../config", "skills/nothing/SKILL.md"} {
		if code := l.do("GET", "/move?path="+url.QueryEscape(path), "", nil); code != 404 {
			t.Error(path, code)
		}
	}
	l.session = ""
	if code := l.do("GET", "/move?path=wiki/projects/alpha.md", "", nil); code != 401 {
		t.Error("anybody can ask:", code)
	}
}

// The owner is warned when a move shows an item to an agent that cannot see it now, and always
// before general.
func TestMoveSaysWhenMoreAgentsWillSee(t *testing.T) {
	l := assetLibrary(t)
	write(t, l.db, "wiki/projects/secret.md", strings.Replace(assetPage("s1id", "Secret", "general", "", "x"), "sensitivity: normal", "sensitivity: sensitive", 1))
	wider := func(path string) string {
		t.Helper()
		var to []string
		for _, a := range l.movable(path).Assets {
			if s := a.Name; a.Wider {
				to = append(to, s+"!")
			} else {
				to = append(to, s)
			}
		}
		return strings.Join(to, " ")
	}
	check := func(who, path, want string) {
		t.Helper()
		if got := wider(path); got != want {
			t.Errorf("%s: %s: %q, want %q", who, path, got, want)
		}
	}
	const common, alpha, secret = "wiki/projects/common.md", "wiki/projects/alpha.md", "wiki/projects/secret.md"
	check("no agents", common, "client_1 client_2")
	check("no agents", alpha, "general! client_2")
	l.key(`{"name":"both","roles":["reader"],"assets":["general","client_1"]}`)
	l.key(`{"name":"writer","roles":["writer"],"assets":["client_2"]}`)
	l.key(`{"name":"unset","permission":"read"}`)
	check("sees it already, or cannot read", common, "client_1 client_2")
	check("sees it already", alpha, "general! client_2")
	l.signIn("read", false, "client_1")
	check("a sign-in with client_1 only", common, "client_1! client_2")
	check("a sign-in with client_1 only", secret, "client_1 client_2")
	l.key(`{"name":"secrets","roles":["reader"],"assets":["client_2"],"sensitive":true}`)
	check("sees sensitive", secret, "client_1 client_2!")
	check("no asset yet", "wiki/projects/missing.md", "general! client_1! client_2!")
	check("a skill", "skills/common-skill/SKILL.md", "client_1! client_2!")
	if m := l.movable(alpha); m.Kind != "wiki" || m.Path != alpha || m.Version == "" {
		t.Error(m)
	}
}
