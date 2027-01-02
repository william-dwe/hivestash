package usecase_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

const (
	openPage   = "01MADEUPOPENPAGE0000000000"
	secretPage = "01MADEUPSECRETPAGE00000000"
	openRaw    = "aaaaaaaaaaaaaaaa"
	secretRaw  = "bbbbbbbbbbbbbbbb"
)

// A made-up database with one open and one sensitive document of each kind.
func idDatabase(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := func(id, title, sensitivity string) string {
		return "---\nid: " + id + "\ntitle: " + title + "\ntype: concept\nasset: general\nsensitivity: " + sensitivity + "\n---\nmade-up words\n"
	}
	write("config", config)
	write("wiki/life/open.md", page(openPage, "Open page", "normal"))
	write("wiki/life/secret.md", page(secretPage, "Secret page", "sensitive"))
	// A page that mentions the open ID, so that the words alone would also match it.
	write("wiki/life/mention.md", "---\nid: mention\ntitle: "+openPage+"\nasset: general\nsensitivity: normal\n---\n"+openPage+" "+openPage+"\n")
	write("inbox/open-note.txt", "an open made-up note\n")
	write("inbox/open-note.txt.meta.json", `{"sensitivity":"normal","asset":"general"}`)
	write("inbox/secret-note.txt", "a hidden made-up note\n")
	write("inbox/secret-note.txt.meta.json", `{"sensitivity":"sensitive","asset":"general"}`)
	for id, sensitivity := range map[string]string{openRaw: "normal", secretRaw: "sensitive"} {
		hash := strings.Repeat(id, 4)
		write("raw/"+hash+".md", "a made-up original\n")
		write("raw/"+hash+".meta.json", `{"captures":[{"source":"made-up","sensitivity":"`+sensitivity+`"}]}`)
	}
	write("skills/tidy-notes/SKILL.md", "---\nname: tidy-notes\ndescription: Made-up tidying\n---\nTidy.\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "skills"},
		{"-c", "user.name=owner", "-c", "user.email=owner@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "skill"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	return dir
}

func ids(hits []entity.Hit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Document.ID)
	}
	return out
}

func TestOwnerSearchesByID(t *testing.T) {
	dir := idDatabase(t)
	reader := repository.NewHivestashDBReader(dir)
	approvals := repository.NewSkillApprovalRepository(filepath.Join(t.TempDir(), "approved.json"))
	skill := usecase.NewSkillApprovalUsecase(reader, approvals)
	tidy, err := skill.Review(context.Background(), "tidy-notes")
	if err != nil {
		t.Fatal(err)
	}
	if err := skill.Approve(context.Background(), tidy.Name, tidy.Version, "general", nil); err != nil {
		t.Fatal(err)
	}
	panel := usecase.NewAdminPanelUsecase(usecase.AdminPanelUsecaseConfig{HivestashDBReader: reader,
		SearchIndexRepository: repository.NewSearchIndexRepository(), SkillApprovalRepository: approvals})
	for _, c := range []struct{ kind, id string }{
		{"wiki", openPage}, {"wiki", secretPage},
		{"raw", "open-note"}, {"raw", "secret-note"}, {"raw", openRaw}, {"raw", secretRaw},
		{"skill", "skill-tidy-notes"},
	} {
		for _, q := range []string{c.id, "  " + strings.ToLower(c.id) + " "} {
			hits, err := panel.Pages(context.Background(), c.kind, q)
			if err != nil {
				t.Fatal(err)
			}
			if len(hits) == 0 || hits[0].Document.ID != c.id {
				t.Errorf("%s %q: %v", c.kind, q, ids(hits))
				continue
			}
			if hits[0].Snippet == "" {
				t.Errorf("%s %q: no preview", c.kind, q)
			}
			seen := 0
			for _, id := range ids(hits) {
				if id == c.id {
					seen++
				}
			}
			if seen != 1 {
				t.Errorf("%s %q: listed %d times", c.kind, q, seen)
			}
		}
	}
	// A search stays on its own page.
	if hits, err := panel.Pages(context.Background(), "skill", secretRaw); err != nil || len(hits) != 0 {
		t.Error("across kinds:", ids(hits), err)
	}
}

func TestAgentSearchByIDKeepsPermissions(t *testing.T) {
	dir := idDatabase(t)
	uc := usecase.NewKnowledgeUsecase(usecase.KnowledgeUsecaseConfig{HivestashDBReader: repository.NewHivestashDBReader(dir),
		SearchIndexRepository: repository.NewSearchIndexRepository()})
	search := func(q string, f entity.Filter, scopes ...string) ([]entity.Hit, error) {
		return uc.Search(context.Background(), holding(scopes...), q, f)
	}
	for _, scope := range []string{entity.ScopeRead, entity.ScopeCapture, entity.ScopeMaintain} {
		for _, id := range []string{openPage, "open-note"} {
			if hits, err := search(id, entity.Filter{}, scope); err != nil || len(hits) == 0 || hits[0].Document.ID != id {
				t.Error(scope, id, ids(hits), err)
			}
		}
		// Hidden documents give exactly what an ID nobody has gives.
		for _, id := range []string{secretPage, "secret-note", strings.Repeat("0", 26)} {
			if hits, err := search(id, entity.Filter{}, scope); err != nil || len(hits) != 0 {
				t.Error(scope, id, ids(hits), err)
			}
		}
		for _, id := range []string{secretPage, "secret-note"} {
			if hits, err := search(id, entity.Filter{}, scope, entity.ScopeSensitive); err != nil || len(hits) == 0 || hits[0].Document.ID != id {
				t.Error(scope, "with permission", id, ids(hits), err)
			}
		}
	}
	// Adding notes is not reading them, sensitive ones included.
	for _, scopes := range [][]string{{entity.ScopeSave}, {entity.ScopeSave, entity.ScopeSensitive}} {
		if hits, err := search(openPage, entity.Filter{}, scopes...); !errors.Is(err, errorlist.ErrCannotRead) || len(hits) != 0 {
			t.Error(scopes, ids(hits), err)
		}
	}
	// An ID does not get round the agent's own filter.
	if hits, err := search(openPage, entity.Filter{Type: "project"}, entity.ScopeRead); err != nil || len(hits) != 0 {
		t.Error("filtered:", ids(hits), err)
	}
}
