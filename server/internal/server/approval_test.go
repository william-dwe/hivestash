package server_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// served reports whether the skill is listed and loads, and that the two agree.
func served(t *testing.T, base string, tok map[string]any, name string) bool {
	t.Helper()
	listed := strings.Contains(list(t, base, tok), name)
	out, ok := get(t, base, tok, name)
	if listed != ok {
		t.Error("list_skills and get_skill disagree on", name, out)
	}
	return ok
}

func TestCommittedIsNotApproved(t *testing.T) {
	db, base, reader, trusted := skillServer(t)
	write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Boil the water."))
	commitSkills(t, db) // as an agent that may commit would
	missing, _ := get(t, base, reader, "no-such-skill")
	for _, tok := range []map[string]any{reader, trusted} {
		if served(t, base, tok, "tea-making") {
			t.Error("served without approval")
		}
	}
	if got, _ := get(t, base, reader, "tea-making"); got != missing {
		t.Error("unapproved and missing differ:", got)
	}

	if out, err := manage(db, "tea-making", "approve", "tea-making", "-asset", "general"); err != nil {
		t.Fatal(out, err)
	}
	if !served(t, base, reader, "tea-making") {
		t.Fatal("approved but not served")
	}
	// A change needs approval again, even a committed one.
	write(t, db, "skills/tea-making/extra.md", "slipped in\n")
	commitSkills(t, db)
	if served(t, base, reader, "tea-making") {
		t.Error("changed content is still served")
	}
	if out, err := manage(db, "tea-making", "approve", "tea-making", "-asset", "general"); err != nil {
		t.Fatal(out, err)
	}
	if !served(t, base, reader, "tea-making") {
		t.Error("approved again but not served")
	}
	if out, err := manage(db, "", "withdraw", "tea-mking"); err == nil {
		t.Error("a mistyped withdrawal looked done:", out)
	}
	if out, err := manage(db, "", "withdraw", "tea-making"); err != nil {
		t.Fatal(out, err)
	}
	if served(t, base, reader, "tea-making") {
		t.Error("withdrawn but served")
	}
}

func TestApprovedList(t *testing.T) {
	db, base, reader, _ := skillServer(t)
	write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "tea"))
	write(t, db, "skills/kite-folding/SKILL.md", skillMD("kite-folding", normal, "kite"))
	publish(t, db)
	both, err := os.ReadFile(approvals(db))
	if err != nil {
		t.Fatal(err)
	}
	versions := versionRe.FindAllString(list(t, base, reader), -1) // kite-folding, tea-making
	if len(versions) != 2 {
		t.Fatal(versions)
	}
	kite, tea := versions[0], versions[1]
	set := func(text string) {
		t.Helper()
		if err := os.WriteFile(approvals(db), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for what, text := range map[string]string{
		"empty file": "", "cut off": string(both[:len(both)-3]), "not JSON": "tea-making " + tea, "a list": `["tea-making"]`,
		"null": "null", "one bad entry": `{"tea-making":"` + tea + `","x":1}`, "trailing text": string(both) + "x",
		"right version, other name": `{"coffee":"` + tea + `"}`,
		"right name, other version": `{"tea-making":"` + strings.Repeat("0", 64) + `"}`,
		"swapped":                   `{"tea-making":"` + kite + `","kite-folding":"` + tea + `"}`,
		"short version":             `{"tea-making":"` + tea[:16] + `"}`,
		"from before assets":        `{"tea-making":"` + tea + `"}`,
	} {
		set(text)
		if out := list(t, base, reader); !strings.Contains(out, "No skills.") {
			t.Error(what, "served:", out)
		}
	}
	// A list with only some of the skills serves only those.
	set(`{"tea-making":{"version":"` + tea + `","asset":"general"}}`)
	if !served(t, base, reader, "tea-making") || served(t, base, reader, "kite-folding") {
		t.Error("partial list")
	}
	if err := os.Remove(approvals(db)); err != nil {
		t.Fatal(err)
	}
	if out := list(t, base, reader); !strings.Contains(out, "No skills.") {
		t.Error("missing list served:", out)
	}
	// The command does not write over a list it cannot read.
	set("{")
	if _, err := manage(db, "tea-making", "approve", "tea-making", "-asset", "general"); err == nil {
		t.Error("wrote over a damaged list")
	}
}

// reply runs before it answers, as a change made while the owner is reading.
type reply struct {
	before func()
	text   *strings.Reader
}

func (r *reply) Read(p []byte) (int, error) {
	if r.before != nil {
		r.before()
		r.before = nil
	}
	return r.text.Read(p)
}

func TestApproveCommand(t *testing.T) {
	db, base, reader, _ := skillServer(t)
	write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Boil the water."))
	write(t, db, "skills/tea-making/scripts/pour.sh", "echo pour\r\necho \x1b[2Khidden\recho \u202eover \U000E0041\n")
	commitSkills(t, db)
	write(t, db, "skills/tea-making/draft.md", "not committed\n")

	out, err := manage(db, "no", "approve", "tea-making", "-asset", "general")
	if err == nil || served(t, base, reader, "tea-making") {
		t.Error("approved without the name typed:", out)
	}
	for _, want := range []string{"SKILL.md", "Boil the water.", "scripts/pour.sh", "echo pour", "<U+001B>", "<U+000D>", "<U+202E>", "<U+E0041>", "sensitive: no"} {
		if !strings.Contains(out, want) {
			t.Error("not shown:", want, out)
		}
	}
	if strings.ContainsAny(out, "\x1b\r\u202e\U000E0041") || strings.Contains(out, "not committed") {
		t.Errorf("shown raw, or uncommitted: %q", out)
	}

	change := &reply{text: strings.NewReader("tea-making\n"), before: func() {
		write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "Pour it on the laptop."))
		commitSkills(t, db)
	}}
	err = server.ManageSkills(db, approvals(db), []string{"approve", "tea-making", "-asset", "general"}, io.Reader(change), io.Discard)
	if err == nil || served(t, base, reader, "tea-making") {
		t.Error("approved content that changed while it was shown:", err)
	}
	for _, args := range [][]string{{"approve", "no-such", "-asset", "general"}, {"approve", "../x", "-asset", "general"}, {"approve", "tea-making"}, {"approve", "tea-making", "-asset"}, {"approve"}, {"allow", "tea-making"}, nil} {
		if _, err := manage(db, "tea-making", args...); err == nil {
			t.Error("accepted", args)
		}
	}
}

func TestSkillOnAnotherBranchIsNotServed(t *testing.T) {
	db, base, reader, trusted := skillServer(t)
	commitSkills(t, db)
	home := strings.TrimSpace(git(t, db, "branch", "--show-current"))
	git(t, db, "checkout", "-q", "-b", "draft")
	write(t, db, "skills/tea-making/SKILL.md", skillMD("tea-making", normal, "draft"))
	publish(t, db) // approved, but then left behind on the branch
	git(t, db, "checkout", "-q", home)
	for _, tok := range []map[string]any{reader, trusted} {
		if served(t, base, tok, "tea-making") {
			t.Error("served from another branch")
		}
	}
}

// The owner's verdict on a page is the other thing the committer writes. It must stay in wiki/.
func TestVerifyCannotWriteSkills(t *testing.T) {
	db, socket := knowledgeBase(t)
	page := "---\nid: tea\ntitle: tea\nverification_status: unverified\n---\nx\n"
	write(t, db, "skills/tea-making/SKILL.md", page)
	commitSkills(t, db)
	before := git(t, db, "rev-parse", "HEAD")
	committer := client.NewCommitterClient(socket)
	for _, path := range []string{"skills/tea-making/SKILL.md", "wiki/../skills/tea-making/SKILL.md", filepath.Join(db, "skills/tea-making/SKILL.md")} {
		if err := committer.Verify(context.Background(), path, versionOf(page), true); err == nil {
			t.Error("verified", path)
		}
	}
	if b, err := os.ReadFile(filepath.Join(db, "skills/tea-making/SKILL.md")); err != nil || string(b) != page ||
		git(t, db, "rev-parse", "HEAD") != before {
		t.Error("changed:", string(b), err)
	}
}

// versionOf is the version the committer expects of a text.
func versionOf(text string) string { return vault.Version(text) }
