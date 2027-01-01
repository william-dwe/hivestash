package server_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/server"
)

// before makes the committer's n-th git command wait until do has run.
func before(t *testing.T, n int, do, db string) (env []string, fired func() bool) {
	t.Helper()
	dir := t.TempDir()
	shim := `#!/bin/sh
PATH=$SHIM_PATH
n=0; [ -e "$SHIM_DIR/n" ] && read n < "$SHIM_DIR/n"
n=$((n+1)); echo $n > "$SHIM_DIR/n"
if [ $n -eq $SHIM_N ]; then touch "$SHIM_DIR/fired"; (cd "$SHIM_DB"; unset GIT_INDEX_FILE; eval "$SHIM_DO") > "$SHIM_DIR/log" 2>&1 < /dev/null; [ "$SHIM_STOP" ] && exit 1; fi
exec git "$@"
`
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o700); err != nil {
		t.Fatal(err)
	}
	return []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "SHIM_PATH=" + os.Getenv("PATH"), "SHIM_DIR=" + dir, "SHIM_DB=" + db,
		"SHIM_N=" + fmt.Sprint(n), "SHIM_DO=" + do}, func() bool {
		_, err := os.Stat(filepath.Join(dir, "fired"))
		return err == nil
	}
}

const person = "git -c user.name=p -c user.email=p@example.invalid "

// eachMoment runs test with do happening before every git command of a request in turn.
func eachMoment(t *testing.T, route, do string, test func(t *testing.T, db string, code int, out string)) {
	for n := 1; ; n++ {
		db := savingDB(t)
		h := server.NewCommitterRouter(db, false, "")
		in := note("k")
		if route == "/verify" {
			in = verdict(t, db)
		}
		env, fired := before(t, n, do, db)
		code, out := 0, ""
		t.Run(fmt.Sprintf("git command %d", n), func(t *testing.T) {
			for _, e := range env {
				k, v, _ := strings.Cut(e, "=")
				t.Setenv(k, v)
			}
			code, out = post(h, route, in)
		})
		if !fired() {
			if n < 8 {
				t.Fatal("only", n-1, "git commands")
			}
			return
		}
		t.Run(fmt.Sprintf("after git command %d", n), func(t *testing.T) { test(t, db, code, out) })
	}
}

func inHead(db, name string) string {
	out, _ := exec.Command("git", "-C", db, "show", "HEAD:"+name).Output()
	return string(out)
}

// saved checks that the note is committed and on disk, once.
func saved(t *testing.T, db, id string) {
	t.Helper()
	note := "inbox/" + id + ".md"
	disk, _ := os.ReadFile(filepath.Join(db, note))
	if inHead(db, note) != "the made-up comet" || string(disk) != "the made-up comet" || inHead(db, note+".meta.json") == "" {
		t.Errorf("told saved, but committed: %q, on disk: %q", inHead(db, note), disk)
	}
	if n := strings.Count(git(t, db, "ls-tree", "--name-only", "HEAD", "inbox/"), ".meta.json"); n != 1 {
		t.Error(n, "notes")
	}
}

func TestSomebodyCommitsDuringASave(t *testing.T) {
	for name, do := range map[string]string{
		"staged": person + "commit -q -m person",
		"all":    "git add -A; " + person + "commit -q -m person",
	} {
		t.Run(name, func(t *testing.T) {
			eachMoment(t, "/capture", do, func(t *testing.T, db string, code int, id string) {
				if code == 200 {
					saved(t, db, id)
				}
				code, again := post(server.NewCommitterRouter(db, false, ""), "/capture", note("k"))
				if code != 200 || id != "" && strings.HasPrefix(id, "01") && again != id {
					t.Fatal("retry:", code, again, id)
				}
				put(t, db, "log.md", "more\n")
				git(t, db, "-c", "user.name=p", "-c", "user.email=p@example.invalid", "commit", "-q", "-a", "-m", "later")
				saved(t, db, again)
			})
		})
	}
}

func TestSomebodyEditsDuringAVerdict(t *testing.T) {
	eachMoment(t, "/verify", "echo 'EDIT BY A PERSON' >> "+lampPage, func(t *testing.T, db string, code int, _ string) {
		if !strings.Contains(read(t, db, lampPage), "EDIT BY A PERSON") {
			t.Error("the edit is gone; the verdict answered", code)
		}
		if code != 200 && code != 409 {
			t.Error("verdict:", code)
		}
		if code == 200 && !strings.Contains(read(t, db, lampPage), "verification_status: verified") {
			t.Error("told verified, but the page is not")
		}
	})
}

func TestKilledAtAnyMoment(t *testing.T) {
	for _, route := range []string{"/capture", "/verify"} {
		t.Run(route, func(t *testing.T) {
			for n := 1; ; n++ {
				db := savingDB(t)
				status := git(t, db, "status", "--porcelain", "-uall")
				env, fired := before(t, n, "kill -9 $HIVESTASH_CRASH_PID", db)
				cmd := exec.Command(os.Args[0], "-test.run=^TestCrashHelper$")
				cmd.Env = append(append(os.Environ(), env...), "SHIM_STOP=1", "HIVESTASH_CRASH_DB="+db, "HIVESTASH_CRASH_ROUTE="+route)
				cmd.Run()
				if !fired() {
					if n < 8 {
						t.Fatal("only", n-1, "git commands")
					}
					return
				}
				h := server.NewCommitterRouter(db, false, "")
				if route == "/verify" {
					if code, out := post(h, route, verdict(t, db)); code != 200 || !strings.Contains(read(t, db, lampPage), "An edit that is not committed.") {
						t.Error(n, code, out)
					}
					status = strings.Replace(status, " M "+lampPage+"\n", "", 1)
				} else {
					code, id := post(h, route, note("k"))
					if code != 200 {
						t.Fatal(n, code, id)
					}
					saved(t, db, id)
				}
				if now := git(t, db, "status", "--porcelain", "-uall"); now != status {
					t.Errorf("%d: left behind:\n%s\nbefore:\n%s", n, now, status)
				}
			}
		})
	}
}

func TestOnlyMetadataCommitted(t *testing.T) {
	db := savingDB(t)
	put(t, db, "inbox/HALF.md.meta.json", `{"source":"chat","author":"tester","date":"2030-01-02","sensitivity":"normal","request_key":"k"}`)
	git(t, db, "add", "inbox/HALF.md.meta.json")
	git(t, db, "-c", "user.name=p", "-c", "user.email=p@example.invalid", "commit", "-q", "-m", "half a note")
	code, id := post(server.NewCommitterRouter(db, false, ""), "/capture", note("k"))
	if code != 200 || inHead(db, "inbox/"+id+".md") != "the made-up comet" {
		t.Error("told saved without a text:", code, id)
	}
}

func TestFilesThatCannotBePutInPlace(t *testing.T) {
	t.Run("no inbox", func(t *testing.T) {
		db := savingDB(t)
		os.RemoveAll(filepath.Join(db, "inbox"))
		code, id := post(server.NewCommitterRouter(db, false, ""), "/capture", note("k"))
		if code != 200 {
			t.Fatal(code, id)
		}
		saved(t, db, id)
	})
	t.Run("gone after the commit", func(t *testing.T) {
		db := savingDB(t)
		hook := filepath.Join(db, ".git/hooks/reference-transaction")
		os.MkdirAll(filepath.Dir(hook), 0o700)
		if err := os.WriteFile(hook, []byte("#!/bin/sh\n[ \"$1\" = committed ] && rm -rf "+db+"/inbox && touch "+db+"/inbox\nexit 0\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		h := server.NewCommitterRouter(db, false, "")
		if code, out := post(h, "/capture", note("k")); code != 500 {
			t.Error("told saved, but not in place:", code, out)
		}
		os.Remove(hook)
		if code, out := post(h, "/verify", verdict(t, db)); code != 200 {
			t.Error("a stuck note blocked a verdict:", code, out)
		}
		os.Remove(filepath.Join(db, "inbox"))
		code, id := post(h, "/capture", note("k"))
		if code != 200 {
			t.Fatal(code, id)
		}
		saved(t, db, id)
	})
	t.Run("page folder not writable", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root can write anywhere")
		}
		db := savingDB(t)
		dir := filepath.Join(db, "wiki/projects")
		os.Chmod(dir, 0o500)
		defer os.Chmod(dir, 0o700)
		h, start := server.NewCommitterRouter(db, false, ""), commits(t, db)
		if code, _ := post(h, "/verify", verdict(t, db)); code != 500 || commits(t, db) != start {
			t.Error("verdict:", code, commits(t, db)-start, "commits")
		}
		code, id := post(h, "/capture", note("k"))
		if code != 200 {
			t.Fatal("a stuck page blocked a note:", code, id)
		}
		saved(t, db, id)
	})
}

func TestVerdictOnAConflictedPage(t *testing.T) {
	db := savingDB(t)
	as := func(args ...string) {
		git(t, db, append([]string{"-c", "user.name=p", "-c", "user.email=p@example.invalid"}, args...)...)
	}
	as("commit", "-q", "-a", "-m", "ours")
	as("checkout", "-q", "-b", "other", "HEAD^")
	put(t, db, lampPage, read(t, db, lampPage)+"Another end.\n")
	as("commit", "-q", "-a", "-m", "theirs")
	exec.Command("git", "-C", db, "-c", "user.name=p", "-c", "user.email=p@example.invalid", "merge", "-").Run()
	page, start := read(t, db, lampPage), commits(t, db)
	if !strings.Contains(page, "<<<<<<<") {
		t.Fatal("no conflict:", page)
	}
	if code, out := post(server.NewCommitterRouter(db, false, ""), "/verify", verdict(t, db)); code == 200 || commits(t, db) != start {
		t.Error("verified a page with conflicts:", code, out)
	}
	if read(t, db, lampPage) != page || !strings.Contains(git(t, db, "status", "--porcelain"), "UU "+lampPage) {
		t.Error("the conflict was touched")
	}
}
