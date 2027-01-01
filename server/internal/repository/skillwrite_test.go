package repository_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

func skillWriter(t *testing.T) (db string, w repository.HivestashDBWriter, git func(...string) string) {
	t.Helper()
	db = t.TempDir()
	git = func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", db}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(string(out))
		}
		return string(out)
	}
	git("init", "-q")
	w, err := repository.OpenHivestashDBWriter(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return db, w, git
}

// Git leaves out a path it will not have and says so only in a warning. Whatever the path, the
// branch must not move to a commit that is not what was asked for.
func TestACommitThatWouldSkipAFileIsNotMade(t *testing.T) {
	db, w, git := skillWriter(t)
	ctx := context.Background()
	if err := w.WriteSkill(ctx, "tea", []entity.SkillFile{{Path: "a.md", Text: "one\n"}}, "add"); err != nil {
		t.Fatal(err)
	}
	head := git("rev-parse", "HEAD")
	err := w.WriteSkill(ctx, "tea", []entity.SkillFile{{Path: "a.md", Text: "two\n"}, {Path: "git~1", Text: "x"}}, "update")
	if err == nil {
		t.Error("no error")
	}
	if now := git("rev-parse", "HEAD"); now != head {
		t.Error("the branch moved:", git("show", "--stat", "HEAD"))
	}
	if s := git("status", "--porcelain"); s != "" {
		t.Error("left behind:", s)
	}
	if b, _ := os.ReadFile(filepath.Join(db, "skills/tea/a.md")); string(b) != "one\n" {
		t.Errorf("a.md: %q", b)
	}
	if _, err := os.Stat(filepath.Join(db, ".git/index.lock")); !os.IsNotExist(err) {
		t.Error("the lock stayed")
	}
}

// Whoever can write in .git can leave a journal behind. Recovering from it must not reach
// through a link, nor delete anything but a skill's file.
func TestAPlantedJournalDeletesNothingElse(t *testing.T) {
	db, w, git := skillWriter(t)
	outside := filepath.Join(t.TempDir(), "precious")
	for _, p := range []string{outside, filepath.Join(db, "wiki/page.md")} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("keep\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(db, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(db, "skills/out")); err != nil {
		t.Fatal(err)
	}
	git("-c", "user.name=a", "-c", "user.email=a@example.invalid", "commit", "-q", "--allow-empty", "-m", "start")
	var changes []map[string]string
	for _, p := range []string{"skills/out/precious", "wiki/page.md", "skills/../wiki/page.md"} {
		changes = append(changes, map[string]string{"Path": p, "Base": vault.Version("keep\n")})
	}
	for _, c := range changes { // one at a time, as one bad path may stop Git
		b, err := json.Marshal(map[string]any{"Writer": "hivestash", "Changes": []any{c}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(db, ".git/index.lock"), b, 0o600); err != nil {
			t.Fatal(err)
		}
		_ = w.Recover(context.Background())
		for _, p := range []string{outside, filepath.Join(db, "wiki/page.md")} {
			if _, err := os.Stat(p); err != nil {
				t.Fatal(c["Path"], "deleted", p)
			}
		}
		_ = os.Remove(filepath.Join(db, ".git/index.lock"))
	}
}
