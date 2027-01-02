package usecase_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

const moonHead = "---\nid: 01MADEUPMADEUPMADEUPMADEUP\ntitle: Broken Moon\naliases: [Cheese Ball]\n"

// A page that cannot be parsed is sensitive, and so is every name it might have.
func TestUnreadablePageIsHidden(t *testing.T) {
	for name, page := range map[string]string{
		"bad line":          moonHead + "sensitivity: sensitive\nnot valid\n---\nsecret comet\n",
		"says it is normal": moonHead + "sensitivity: normal\nnot valid\n---\nsecret comet\n",
		"never closed":      moonHead + "asset: general\nsensitivity: sensitive\nsecret comet\n",
		"no settings":       "secret comet\n",
		"title on two lines": "---\nid: 01MADEUPMADEUPMADEUPMADEUP\ntitle: >\n  Broken Moon\naliases: Cheese Ball\n" +
			"asset: general\nsensitivity: sensitive\n---\nsecret comet\n",
		"alias not a list": "---\nid: 01MADEUPMADEUPMADEUPMADEUP\ntitle: Broken Moon\naliases: Cheese Ball\n" +
			"asset: general\nsensitivity: sensitive\n---\nsecret comet\n",
		"misspelled title": "---\nid: 01MADEUPMADEUPMADEUPMADEUP\nTitle: Broken Moon\naliases: [Cheese Ball]\n" +
			"asset: general\nsensitivity: sensitive\n---\nsecret comet\n",
		"a symlink": "",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, text string) {
				p := filepath.Join(dir, name)
				os.MkdirAll(filepath.Dir(p), 0o700)
				if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if page == "" {
				os.MkdirAll(filepath.Join(dir, "wiki/life"), 0o700)
				if err := os.Symlink("/nowhere", filepath.Join(dir, "wiki/life/moon-file.md")); err != nil {
					t.Fatal(err)
				}
			} else {
				write("wiki/life/moon-file.md", page)
			}
			links := "[[Broken Moon]] [[broken moon#Part|text]] [[Cheese Ball]] [[moon-file]] [[01MADEUPMADEUPMADEUPMADEUP]]"
			open := "---\nid: open\ntitle: Open\nasset: general\nsensitivity: normal\nrelations:\n  uses: [Broken Moon, Cheese Ball, Lamp]\n---\ncomet " + links + " [[Lamp]]\n"
			write("wiki/life/open.md", open)
			write("wiki/life/windows.md", strings.ReplaceAll(strings.ReplaceAll(open, "open", "windows"), "\n", "\r\n"))
			write("wiki/life/lamp.md", "---\nid: lamp\ntitle: Lamp\nasset: general\nsensitivity: normal\n---\nlight\n")
			write("inbox/n1.md", "comet note "+links)
			write("inbox/n1.md.meta.json", `{"sensitivity":"normal","asset":"general"}`)

			writeConfig(t, dir)
			uc := usecase.NewKnowledgeUsecase(usecase.KnowledgeUsecaseConfig{HivestashDBReader: repository.NewHivestashDBReader(dir),
				SearchIndexRepository: repository.NewSearchIndexRepository()})
			reader := holding(entity.ScopeCapture)
			clean := func(where, text string) {
				t.Helper()
				for _, n := range []string{"broken", "moon", "cheese", "01MADEUP", "secret"} {
					if strings.Contains(strings.ToLower(text), strings.ToLower(n)) {
						t.Errorf("%s shows %s: %s", where, n, text)
					}
				}
			}
			for _, id := range []string{"open", "windows", "n1"} {
				p, err := uc.Read(reader, id, "")
				if err != nil {
					t.Fatal(err)
				}
				clean("read "+id, p.Text)
				if id != "n1" && strings.Count(p.Text, "Lamp") != 2 {
					t.Error("an open name was hidden:", p.Text)
				}
			}
			for _, q := range []string{"comet", "secret", "moon", "cheese"} {
				hits, err := uc.Search(context.Background(), reader, q, entity.Filter{})
				if err != nil {
					t.Fatal(err)
				}
				if q != "comet" && len(hits) > 0 {
					t.Error("found by", q, hits)
				}
				for _, h := range hits {
					clean("search", h.Snippet+h.Document.Title+h.Document.ID)
				}
			}
			for _, n := range []string{"Broken Moon", "Cheese Ball", "moon-file", "wiki/life/moon-file.md", "01MADEUPMADEUPMADEUPMADEUP"} {
				if _, err := uc.Read(reader, n, ""); err == nil || err.Error() != "no such page" {
					t.Error("read", n, err)
				}
			}
			trusted := holding(entity.ScopeCapture, entity.ScopeSensitive)
			// A file that cannot be parsed has no asset, so only the owner sees it.
			parses := strings.Contains(page, "asset: general") && name != "never closed" && name != "title on two lines"
			if _, err := uc.Read(trusted, "wiki/life/moon-file.md", ""); (err == nil) != parses {
				t.Error("with permission:", err)
			}
			if p, err := uc.Read(trusted, "open", ""); err != nil || strings.Contains(p.Text, "[[moon-file]]") != parses {
				t.Error("with permission:", p.Text, err)
			}

			panel := usecase.NewAdminPanelUsecase(usecase.AdminPanelUsecaseConfig{HivestashDBReader: repository.NewHivestashDBReader(dir),
				SearchIndexRepository: repository.NewSearchIndexRepository()})
			pages, err := panel.Pages(context.Background(), "wiki", "")
			if err != nil || len(pages) != 4 {
				t.Fatal("panel:", len(pages), err)
			}
			for _, h := range pages {
				if h.Document.Sensitive != (h.Document.Path == "wiki/life/moon-file.md") {
					t.Error("panel:", h.Document.Path, h.Document.Sensitive)
				}
			}
		})
	}
}

// A sensitive page can parse and still not say its names in a way that can be trusted.
func TestDoubtfulNamesAreHidden(t *testing.T) {
	const head = "---\nid: 01MADEUPMADEUPMADEUPMADEUP\ntitle: Dull\nasset: general\nsensitivity: sensitive\n"
	for name, c := range map[string]struct{ file, page, link string }{
		"misspelled field":    {"f.md", head + "Aliases: [Cheese Ball]\n---\nx\n", "Cheese Ball"},
		"singular field":      {"f.md", head + "alias: Cheese Ball\n---\nx\n", "Cheese Ball"},
		"colon, not indented": {"f.md", head + "aliases:\n- Cheese: Ball\n---\nx\n", "Cheese: Ball"},
		"colon, tab":          {"f.md", head + "aliases:\n\t- Cheese: Ball\n---\nx\n", "Cheese: Ball"},
		"comma in quotes":     {"f.md", head + "aliases: [\"Cheese, Ball\"]\n---\nx\n", "Cheese, Ball"},
		"comment after alias": {"f.md", head + "aliases:\n  - Cheese Ball # old\n---\nx\n", "Cheese Ball"},
		"comment after title": {"f.md", strings.Replace(head, "Dull", "Cheese Ball # old", 1) + "---\nx\n", "Cheese Ball"},
		"comment after quote": {"f.md", strings.Replace(head, "Dull", "\"Cheese Ball\" # old", 1) + "---\nx\n", "Cheese Ball"},
		"escaped quote":       {"f.md", strings.Replace(head, "Dull", `"Cheese \"Ball\" x"`, 1) + "---\nx\n", `Cheese "Ball" x`},
		"empty alias":         {"f.md", head + "aliases:\n  - \"\"\n  - Cheese Ball\n---\nx\n", "Cheese Ball"},
		".MD file":            {"cheese-ball.MD", head + "---\nsecret\n", "cheese-ball"},
		".markdown file":      {"cheese-ball.markdown", "secret\n", "cheese-ball"},
		"not text":            {"cheese-ball.png", "\xff\xfe", "cheese-ball.png"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			os.MkdirAll(filepath.Join(dir, "wiki"), 0o700)
			for file, text := range map[string]string{
				c.file:    c.page,
				"lamp.md": "---\nid: lamp\ntitle: Lamp\nasset: general\nsensitivity: normal\n---\nlight\n",
				"open.md": "---\nid: open\ntitle: Open\nasset: general\nsensitivity: normal\nrelations:\n  uses: [\"" + c.link + "\", Lamp]\n---\ncomet [[" + c.link + "]] [[Lamp]]\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, "wiki", file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			writeConfig(t, dir)
			uc := usecase.NewKnowledgeUsecase(usecase.KnowledgeUsecaseConfig{HivestashDBReader: repository.NewHivestashDBReader(dir),
				SearchIndexRepository: repository.NewSearchIndexRepository()})
			reader := holding(entity.ScopeCapture)
			p, err := uc.Read(reader, "open", "")
			if err != nil {
				t.Fatal(err)
			}
			hits, err := uc.Search(context.Background(), reader, "comet", entity.Filter{})
			if err != nil || len(hits) != 1 {
				t.Fatal(hits, err)
			}
			if all := strings.ToLower(p.Text + hits[0].Snippet); strings.Contains(all, "cheese") || strings.Contains(all, "ball") || strings.Count(p.Text, "Lamp") != 2 {
				t.Error(p.Text, hits[0].Snippet)
			}
		})
	}
}

// A name nobody has used yet looks like a hidden one, also when every page can be read.
func TestMissingNamesAreHiddenToo(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "wiki"), 0o700)
	for name, text := range map[string]string{
		"moon.md":  "---\nid: m1\ntitle: Moon\naliases: [Blue Moon Ledger]\nasset: general\nsensitivity: sensitive\n---\nx\n",
		"moon2.md": "---\nid: m2\ntitle: Moon Base\nasset: general\nsensitivity: sensitive\n---\nx\n",
		"open.md":  "---\nid: open\ntitle: Open\nasset: general\nsensitivity: normal\nrelations:\n  uses: [Blue Moon Ledger, Moon Base, Later]\n---\n[[Later]] [[Moon]]\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "wiki", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	uc := usecase.NewKnowledgeUsecase(usecase.KnowledgeUsecaseConfig{HivestashDBReader: repository.NewHivestashDBReader(dir)})
	writeConfig(t, dir)
	p, err := uc.Read(holding(entity.ScopeCapture), "open", "")
	if err != nil || !strings.Contains(p.Text, "uses: [hidden, hidden, hidden]") || !strings.Contains(p.Text, "[[hidden]] [[hidden]]") {
		t.Error(err, p.Text)
	}
}
