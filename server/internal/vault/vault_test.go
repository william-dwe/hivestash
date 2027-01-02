package vault_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/william-dwe/hivestash/server/internal/vault"
	"github.com/william-dwe/hivestash/templates"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.WriteFile(path, []byte(content), 0o600))
}

func newDB(t *testing.T) string {
	dir := t.TempDir()
	must(t, templates.Init(dir, []string{"projects", "life"}))
	return dir
}

func add(t *testing.T, dir, text, sensitivity string) string {
	t.Helper()
	p := filepath.Join(dir, "inbox", "note.md")
	write(t, p, text)
	id, err := vault.Add(dir, p, vault.Capture{Source: "chat", Author: "agent", Sensitivity: sensitivity, Asset: "general"})
	must(t, err)
	return id
}

func page(id string) string {
	return `---
id: ` + vault.NewID(time.Now()) + `
title: Example
type: concept
domain: projects
verification_status: unverified
visibility: private
asset: general
sensitivity: normal
updated: 2026-01-31
sources: [` + id + `]
labels: [backup]
aliases:
  - sample
relations: {}
---
A claim. [src:` + id[:16] + `]
`
}

func errs(t *testing.T, dir string) string {
	t.Helper()
	r, err := vault.Validate(dir)
	must(t, err)
	return strings.Join(r.Errors, "\n")
}

func TestValidPageAndIndex(t *testing.T) {
	dir := newDB(t)
	write(t, filepath.Join(dir, "wiki/projects/example.md"), page(add(t, dir, "note", "normal")))
	if e := errs(t, dir); e != "" {
		t.Fatal(e)
	}
	must(t, vault.Index(dir))
	b, err := os.ReadFile(filepath.Join(dir, "index.md"))
	must(t, err)
	if !strings.Contains(string(b), "[Example](wiki/projects/example.md)") {
		t.Fatal(string(b))
	}
}

func TestPreferencePageValidates(t *testing.T) {
	dir := newDB(t)
	text := strings.Replace(page(add(t, dir, "note", "normal")), "type: concept", "type: preference", 1)
	write(t, filepath.Join(dir, "wiki/projects/example.md"), text)
	if e := errs(t, dir); e != "" {
		t.Fatal(e)
	}
}

func TestRejects(t *testing.T) {
	cases := map[string]struct{ old, new, want string }{
		"type":        {"type: concept", "type: idea", "is not one of"},
		"field":       {"title: Example", "title: Example\nmood: good", "unknown field"},
		"relation":    {"relations: {}", "relations:\n  likes: [x]", "unknown relation"},
		"domain":      {"domain: projects", "domain: work", "is not one of"},
		"folder":      {"domain: projects", "domain: life", "belongs under"},
		"label":       {"[backup]", "[Backup]", "not lowercase"},
		"verified":    {"status: unverified", "status: verified", "needs verified_at"},
		"public":      {"visibility: private\nasset: general\nsensitivity: normal", "visibility: public\nasset: general\nsensitivity: sensitive", "cannot be public"},
		"citation":    {"A claim. [src:", "A claim. [src:0000000000000000] [src:", "matches 0 raw items"},
		"no citation": {"A claim. [src:", "A claim. [ref:", "no [src:"},
		"superseded":  {"A claim.", "~~old~~ A claim.", "struck-out claim"},
		"repeated":    {"title: Example", "title: Example\ntitle: Other", "repeated field"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := newDB(t)
			text := page(add(t, dir, "note", "normal"))
			changed := strings.Replace(text, c.old, c.new, 1)
			if changed == text {
				t.Fatal("case changed nothing")
			}
			write(t, filepath.Join(dir, "wiki/projects/example.md"), changed)
			if e := errs(t, dir); !strings.Contains(e, c.want) {
				t.Fatalf("want %q, got %q", c.want, e)
			}
		})
	}
}

func TestDuplicateIDAndSensitiveSource(t *testing.T) {
	dir := newDB(t)
	text := page(add(t, dir, "private note", "")) // missing sensitivity counts as sensitive
	write(t, filepath.Join(dir, "wiki/projects/a.md"), text)
	write(t, filepath.Join(dir, "wiki/projects/b.md"), text)
	e := errs(t, dir)
	for _, want := range []string{"duplicate id", "must be sensitive"} {
		if !strings.Contains(e, want) {
			t.Fatalf("want %q, got %q", want, e)
		}
	}
}

func TestRawCapture(t *testing.T) {
	dir := newDB(t)
	id := add(t, dir, "same text", "normal")
	if again := add(t, dir, "same text", "sensitive"); again != id {
		t.Fatal("same content must keep its id")
	}
	write(t, filepath.Join(dir, "raw", id+".md"), "edited")
	if e := errs(t, dir); !strings.Contains(e, "never edited") {
		t.Fatal(e)
	}
}

func TestAddRefuses(t *testing.T) {
	dir := newDB(t)
	c := vault.Capture{Source: "chat", Author: "agent"}
	secret := filepath.Join(dir, "inbox", "s.md")
	write(t, secret, "key AKIA"+strings.Repeat("A", 16))
	if _, err := vault.Add(dir, secret, c); err == nil || strings.Contains(err.Error(), "AAAA") {
		t.Fatalf("want a refusal that hides the value, got %v", err)
	}
	outside := filepath.Join(t.TempDir(), "x.md")
	write(t, outside, "x")
	if _, err := vault.Add(dir, outside, c); err == nil {
		t.Fatal("added a file from outside inbox/")
	}
	link := filepath.Join(dir, "inbox", "link.md")
	must(t, os.Symlink(outside, link))
	if _, err := vault.Add(dir, link, c); err == nil {
		t.Fatal("followed a symlink")
	}
}

func TestNewID(t *testing.T) {
	a := vault.NewID(time.UnixMilli(1))
	b := vault.NewID(time.UnixMilli(2))
	if len(a) != 26 || a[:10] != "0000000001" || a >= b {
		t.Fatal(a, b)
	}
}

func TestWarnsAboutNamesThatAreNotClear(t *testing.T) {
	dir := newDB(t)
	text := page(add(t, dir, "note", "normal"))
	write(t, filepath.Join(dir, "wiki/projects/clear.md"), strings.Replace(text, "sensitivity: normal", "sensitivity: sensitive", 1))
	write(t, filepath.Join(dir, "wiki/projects/open.md"), strings.Replace(text, "title: Example", "title: Open # old", 1))
	r, err := vault.Validate(dir)
	must(t, err)
	if len(r.Warnings) > 0 {
		t.Error(r.Warnings)
	}
	write(t, filepath.Join(dir, "wiki/projects/comment.md"), strings.NewReplacer("sensitivity: normal", "sensitivity: sensitive", "title: Example", "title: Name # old").Replace(text))
	write(t, filepath.Join(dir, "wiki/projects/copy.markdown"), text)
	r, err = vault.Validate(dir)
	must(t, err)
	if len(r.Warnings) != 2 || !strings.Contains(strings.Join(r.Warnings, "\n"), "comment.md: its id") || !strings.Contains(strings.Join(r.Warnings, "\n"), "copy.markdown: not a .md page") {
		t.Error(r.Warnings)
	}
}

// Assets: what blocks a commit, what only warns, and what agents could then see of the page.
func TestAssetRules(t *testing.T) {
	const config = `{"domains":["projects","life"],"max_attachment_bytes":1000,"assets":["general","client_1","client_2"]}`
	for name, c := range map[string]struct {
		asset          string   // of the page
		captures       []string // of the one raw item it cites
		err, warn, got string
	}{
		"same":                     {"client_1", []string{"client_1"}, "", "", "client_1"},
		"from general":             {"client_1", []string{"general"}, "", "", "client_1"},
		"another client's":         {"client_1", []string{"client_2"}, `of asset "client_2"`, "", ""},
		"up to general":            {"general", []string{"client_1"}, `cannot belong to "general"`, "", ""},
		"page without":             {"", []string{"general"}, "", "no asset; until", ""},
		"page without, client's":   {"", []string{"client_1"}, "", "no asset; until", ""},
		"page unknown":             {"client_9", []string{"general"}, `asset "client_9" is not in config`, "", "client_9"},
		"raw without":              {"client_1", []string{""}, "", "whose asset is not known", ""},
		"raw unknown":              {"client_1", []string{"client_9"}, `asset "client_9" is not in config`, "", ""},
		"captures differ":          {"client_1", []string{"client_1", "client_2"}, "", "captures that differ", ""},
		"captures differ, general": {"general", []string{"general", "client_2"}, "", "captures that differ", ""},
		"one capture without":      {"client_1", []string{"client_1", ""}, "", "captures that differ", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := newDB(t)
			write(t, filepath.Join(dir, "config"), config)
			var id string
			for i, a := range c.captures {
				p := filepath.Join(dir, "inbox", "note.md")
				write(t, p, "note")
				var err error
				id, err = vault.Add(dir, p, vault.Capture{Source: "chat " + string(rune('a'+i)), Author: "agent", Sensitivity: "normal", Asset: a})
				must(t, err)
			}
			text := strings.Replace(page(id), "asset: general\n", "asset: "+c.asset+"\n", 1)
			if c.asset == "" {
				text = strings.Replace(text, "asset: \n", "", 1)
			}
			write(t, filepath.Join(dir, "wiki/projects/example.md"), text)
			r, err := vault.Validate(dir)
			must(t, err)
			if e := strings.Join(r.Errors, "\n"); (e == "") != (c.err == "") || !strings.Contains(e, c.err) {
				t.Errorf("errors: want %q, got %q", c.err, e)
			}
			if w := strings.Join(r.Warnings, "\n"); c.err == "" && (w == "") != (c.warn == "") || !strings.Contains(w, c.warn) {
				t.Errorf("warnings: want %q, got %q", c.warn, w)
			}
			docs, err := vault.Docs(dir)
			must(t, err)
			if len(docs) != 1 || docs[0].Asset != c.got {
				t.Errorf("want asset %q, got %+v", c.got, docs)
			}
		})
	}
}

// A database from before there were assets must still pass, or its hook blocks every commit.
func TestDatabaseWithoutAssetsStillValidates(t *testing.T) {
	dir := newDB(t)
	write(t, filepath.Join(dir, "config"), `{"domains":["projects"],"max_attachment_bytes":1000}`)
	p := filepath.Join(dir, "inbox", "note.md")
	write(t, p, "note")
	id, err := vault.Add(dir, p, vault.Capture{Source: "chat", Author: "agent", Sensitivity: "normal"})
	must(t, err)
	write(t, filepath.Join(dir, "wiki/projects/example.md"), strings.Replace(page(id), "asset: general\n", "", 1))
	if r, err := vault.Validate(dir); err != nil || len(r.Errors) > 0 || len(r.Warnings) != 2 {
		t.Error(r.Errors, r.Warnings, err)
	}
	for config, want := range map[string]string{
		`["general","Client 1"]`: "lowercase letters", `["general","general"]`: "listed twice", `["general",""]`: "lowercase letters",
	} {
		write(t, filepath.Join(dir, "config"), `{"domains":["projects"],"max_attachment_bytes":1000,"assets":`+config+`}`)
		if e := errs(t, dir); !strings.Contains(e, want) {
			t.Error(config, e)
		}
	}
}

func TestAddKeepsTheAssetOfTheCapture(t *testing.T) {
	for saved, want := range map[string]string{`,"asset":"client_1"`: "client_1", "": ""} {
		dir := newDB(t)
		p := filepath.Join(dir, "inbox", "note.md")
		write(t, p, "note")
		write(t, p+".meta.json", `{"source":"chat","author":"agent","date":"2026-01-31","sensitivity":"normal"`+saved+`}`)
		_, err := vault.Add(dir, p, vault.Capture{Asset: "general"})
		must(t, err)
		raw, err := vault.Raw(dir)
		if err != nil || len(raw) != 1 || raw[0].Asset != want {
			t.Error("want", want, raw, err)
		}
	}
}
