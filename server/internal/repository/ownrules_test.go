package repository_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/repository"
)

// AGENTS.md is shown to every reading agent, so a link must not lead it out of the database.
func TestOwnRulesStayInTheDatabase(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(outside, []byte("a made-up key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"absolute": outside, "relative": "../" + filepath.Base(filepath.Dir(outside)) + "/private"} {
		db := filepath.Join(filepath.Dir(filepath.Dir(outside)), "db-"+name)
		if err := os.Mkdir(db, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(db, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		if got, err := repository.NewHivestashDBReader(db).OwnRules(); err == nil || got != "" {
			t.Errorf("%s link followed: %q %v", name, got, err)
		}
	}
	db := t.TempDir()
	if got, err := repository.NewHivestashDBReader(db).OwnRules(); got != "" || err != nil {
		t.Error("none:", got, err)
	}
	if err := os.WriteFile(filepath.Join(db, "AGENTS.md"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := repository.NewHivestashDBReader(db).OwnRules(); got != "mine\n" || err != nil {
		t.Error("plain file:", got, err)
	}
}
