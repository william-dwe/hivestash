package repository_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/repository"
)

// Whoever can write to the clone can set its .git/config. Reading skills must run nothing it
// names: here, that an object is missing and may be fetched with a command of its choosing.
func TestCloneSettingsRunNothing(t *testing.T) {
	for name, settings := range map[string]map[string]string{
		"ssh command": {"remote.origin.url": "ssh://nowhere.invalid/db", "core.sshCommand": "touch MARK; false"},
		"upload pack": {"remote.origin.url": "OTHER", "remote.origin.uploadpack": "touch MARK; false"},
		// A remote helper called "none" that is an alias in the same file.
		"helper alias": {"remote.origin.url": "x", "remote.origin.vcs": "none", "alias.remote-none": "!touch MARK; false"},
	} {
		t.Run(name, func(t *testing.T) {
			db, mark := t.TempDir(), filepath.Join(t.TempDir(), "ran")
			git := func(args ...string) string {
				t.Helper()
				out, err := exec.Command("git", append([]string{"-C", db, "-c", "user.name=t", "-c", "user.email=t@example.invalid",
					"-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatal(string(out))
				}
				return strings.TrimSpace(string(out))
			}
			git("init", "-q")
			if err := os.MkdirAll(filepath.Join(db, "skills/tea-making"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(db, "skills/tea-making/SKILL.md"), []byte("made up\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			git("add", "skills")
			git("commit", "-q", "-m", "skill")
			blob := git("rev-parse", "HEAD:skills/tea-making/SKILL.md")
			if err := os.Remove(filepath.Join(db, ".git/objects", blob[:2], blob[2:])); err != nil {
				t.Fatal(err)
			}
			git("config", "core.repositoryformatversion", "1")
			git("config", "extensions.partialClone", "origin")
			git("config", "remote.origin.promisor", "true")
			for key, value := range settings {
				git("config", key, strings.NewReplacer("MARK", mark, "OTHER", t.TempDir()).Replace(value))
			}

			_, err := repository.NewHivestashDBReader(db).CommittedSkills(context.Background())
			if _, statErr := os.Stat(mark); statErr == nil {
				t.Error("a command from the clone's settings ran")
			}
			t.Log(err)
		})
	}
}
