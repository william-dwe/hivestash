package usecase_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

type notes struct {
	found string
	added []entity.Submission
	err   error
}

func (n *notes) SkillFolder(context.Context, string) (string, []entity.CommittedFile, error) {
	return "", nil, nil
}
func (n *notes) WriteSkill(context.Context, string, []entity.SkillFile, string) error {
	return nil
}
func (n *notes) MaxBytes() (int64, error)                             { return 100, nil }
func (n *notes) Assets() []string                                     { return []string{"general"} }
func (n *notes) Close() error                                         { return nil }
func (n *notes) Recover(context.Context) error                        { return nil }
func (n *notes) Leftover(entity.Submission) (string, string)          { return "", "" }
func (n *notes) Find(context.Context, string, string) (string, error) { return n.found, nil }
func (n *notes) Assign(context.Context, entity.AssetChange) error     { return nil }

func (n *notes) Push(context.Context) error                                    { return nil }
func (n *notes) Docs() ([]entity.Document, error)                              { return nil, nil }
func (n *notes) Rewrite(context.Context, string, string, string, string) error { return n.err }
func (n *notes) Add(_ context.Context, _, _ string, sub entity.Submission) error {
	n.added = append(n.added, sub)
	return n.err
}

// general is a database that knows one asset.
type general struct{}

func (general) Assets() []string { return []string{"general"} }

// holding is an agent with these scopes that holds general.
func holding(scopes ...string) entity.Agent {
	return entity.Agent{Scopes: scopes, Roles: entity.RolesOf(scopes), Assets: []string{"general"}}
}

const config = `{"domains":["life"],"max_attachment_bytes":1000,"assets":["general"]}`

func writeConfig(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

type alerts []string

func (a *alerts) Alert(msg string) { *a = append(*a, msg) }

func TestCommitUsecaseSave(t *testing.T) {
	sub := entity.Submission{Text: "hello", Source: "chat", Author: "agent", Asset: "general"}
	for name, tc := range map[string]struct {
		sub            entity.Submission
		repo           notes
		refused, fails bool
		added, alerted int
	}{
		"saves":               {sub: sub, added: 1},
		"no author":           {sub: entity.Submission{Text: "hello", Source: "chat", Asset: "general"}, refused: true, fails: true},
		"too large":           {sub: entity.Submission{Text: strings.Repeat("x", 101), Source: "chat", Author: "a", Asset: "general"}, refused: true, fails: true},
		"looks like a key":    {sub: entity.Submission{Text: "AKIA" + strings.Repeat("A", 16), Source: "chat", Author: "a", Asset: "general"}, refused: true, fails: true},
		"same request again":  {sub: sub, repo: notes{found: "earlier"}},
		"commit fails, alert": {sub: sub, repo: notes{err: errors.New("disk")}, fails: true, added: 1, alerted: 1},
	} {
		t.Run(name, func(t *testing.T) {
			var sent alerts
			repo := tc.repo
			uc := usecase.NewCommitUsecase(usecase.CommitUsecaseConfig{HivestashDBWriter: &repo, AlertClient: &sent})
			_, err := uc.Save(context.Background(), tc.sub)
			if (err != nil) != tc.fails || errors.Is(err, errorlist.ErrRefused) != tc.refused {
				t.Error("error:", err)
			}
			if len(repo.added) != tc.added || len(sent) != tc.alerted {
				t.Error("added", len(repo.added), "alerted", len(sent))
			}
		})
	}
}

type committer struct {
	got entity.Submission
	err error
}

func (*committer) Verify(context.Context, string, string, bool) error { return nil }

func (c *committer) Assign(context.Context, entity.AssetChange) error { return c.err }
func (c *committer) Skill(context.Context, entity.SkillChange) error  { return c.err }
func (c *committer) Save(_ context.Context, sub entity.Submission) (string, error) {
	c.got = sub
	return "id", c.err
}

func TestCaptureUsecase(t *testing.T) {
	repo := &committer{}
	uc := usecase.NewCaptureUsecase(repo, &alerts{}, general{})
	in := usecase.CaptureInput{Text: "t", Source: "s"}
	if _, err := uc.Capture(context.Background(), entity.Agent{ClientID: "c", Assets: []string{"general"}}, in); !errors.Is(err, errorlist.ErrCannotSave) {
		t.Error("saved without a scope:", err)
	}
	if _, err := uc.Capture(context.Background(), entity.Agent{ClientID: "c", Roles: []string{entity.RoleWriter}}, in); !errors.Is(err, errorlist.ErrNoAsset) {
		t.Error("saved without an asset:", err)
	}
	agent := entity.Agent{ClientID: "c", Name: "Agent", Roles: []string{entity.RoleWriter}, Assets: []string{"general"}}
	if _, err := uc.Capture(context.Background(), agent, in); err != nil || !repo.got.Sensitive || repo.got.Author != "Agent (c)" {
		t.Error(repo.got, err)
	}
}

func TestCaptureUsecaseAlerts(t *testing.T) {
	agent := entity.Agent{ClientID: "c", Roles: []string{entity.RoleWriter}, Assets: []string{"general"}}
	for name, tc := range map[string]struct {
		err     error
		alerted int
	}{
		"saved":        {},
		"refused":      {err: errorlist.ErrRefused},
		"no committer": {err: errorlist.ErrNoCommitter, alerted: 1},
		"commit fails": {err: errorlist.ErrCommitFailed, alerted: 1},
	} {
		t.Run(name, func(t *testing.T) {
			var sent alerts
			uc := usecase.NewCaptureUsecase(&committer{err: tc.err}, &sent, general{})
			_, err := uc.Capture(context.Background(), agent, usecase.CaptureInput{Text: "t", Source: "s"})
			if !errors.Is(err, tc.err) || len(sent) != tc.alerted {
				t.Error(err, sent)
			}
		})
	}
}

func TestPublicAddressDropsSensitiveAndMaintain(t *testing.T) {
	uc := usecase.NewAccessUsecase(nil, true, nil)
	got := uc.Effective([]string{entity.ScopeSensitive, entity.ScopeMaintain})
	if len(got) != 1 || got[0] != entity.ScopeCapture {
		t.Error(got)
	}
	if scopes, ok := uc.Grant(entity.ScopeCapture, true, false); !ok || len(scopes) != 1 {
		t.Error(scopes, ok)
	}
	if _, ok := uc.Grant(entity.ScopeSensitive, false, false); ok {
		t.Error("sensitive is not a permission to pick")
	}
}
