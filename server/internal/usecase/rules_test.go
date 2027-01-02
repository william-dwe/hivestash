package usecase_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
	"github.com/william-dwe/hivestash/templates"
)

// A database made by an earlier version holds the rules of that version. That is not the
// owner adding to the rules.
func TestEarlierRulesAreNoAdditions(t *testing.T) {
	old, err := os.ReadFile("testdata/agents-4dcc50a.md")
	if err != nil {
		t.Fatal(err)
	}
	old5b, err := os.ReadFile("testdata/agents-5b0712a.md")
	if err != nil {
		t.Fatal(err)
	}
	old581, err := os.ReadFile("testdata/agents-581c51c.md")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		own   string
		added bool
	}{
		"earlier":         {string(old), false},
		"earlier, CRLF":   {strings.ReplaceAll(string(old), "\n", "\r\n"), false},
		"5b0712a":         {string(old5b), false},
		"5b0712a, CRLF":   {strings.ReplaceAll(string(old5b), "\n", "\r\n"), false},
		"581c51c":         {string(old581), false},
		"581c51c, CRLF":   {strings.ReplaceAll(string(old581), "\n", "\r\n"), false},
		"current":         {templates.Agents, false},
		"earlier, edited": {string(old) + "Write in French.\n", true},
		"the owner's own": {"Write in French.\n", true},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(c.own), 0o600); err != nil {
			t.Fatal(err)
		}
		uc := usecase.NewKnowledgeUsecase(usecase.KnowledgeUsecaseConfig{HivestashDBReader: repository.NewHivestashDBReader(dir),
			Rules: templates.Agents, EarlierRules: templates.EarlierAgents})
		got, err := uc.Rules(holding(entity.ScopeRead))
		got = strings.Replace(got, "\n# This connection\n\nAssets this connection holds: none\n", "", 1) // there is no config here
		if err != nil || strings.HasPrefix(got, templates.Agents) == false || (got != templates.Agents) != c.added {
			t.Error(name, err, len(got))
		}
	}
}
