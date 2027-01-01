package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/server/internal/vault"
	"github.com/william-dwe/hivestash/templates"
)

const lampPage = "wiki/projects/lamp.md"

// savingDB is a database with one commit, and with work of the owner that no save may touch:
// a staged file, an edited page and an untracked note.
func savingDB(t *testing.T) string {
	t.Helper()
	db := t.TempDir()
	if err := templates.Init(db, []string{"projects"}); err != nil {
		t.Fatal(err)
	}
	put(t, db, lampPage, "---\nid: 01J0000000000000000000000A\ntitle: Lamp\nverification_status: unverified\nsensitivity: normal\n---\nA lamp.\n")
	git(t, db, "init", "-q")
	git(t, db, "add", "-A")
	git(t, db, "-c", "user.name=o", "-c", "user.email=o@example.invalid", "commit", "-q", "-m", "start")
	put(t, db, "wiki/projects/staged.md", "staged by the owner\n")
	git(t, db, "add", "wiki/projects/staged.md")
	put(t, db, lampPage, read(t, db, lampPage)+"An edit that is not committed.\n")
	put(t, db, "inbox/old.md", "left here by hand\n")
	return db
}

func put(t *testing.T, db, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(db, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, db, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(db, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func commits(t *testing.T, db string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.TrimSpace(git(t, db, "rev-list", "--count", "HEAD")))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func post(h http.Handler, route string, in map[string]any) (int, string) {
	body, _ := json.Marshal(in)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", route, strings.NewReader(string(body))))
	return w.Code, w.Body.String()
}

func note(key string) map[string]any {
	return map[string]any{"text": "the made-up comet", "source": "chat", "author": "tester", "request_key": key}
}

func verdict(t *testing.T, db string) map[string]any {
	return map[string]any{"path": lampPage, "version": vault.Version(read(t, db, lampPage)), "verified": true}
}

// faults make Git fail at different steps. Each returns how to repair it.
var faults = map[string]func(t *testing.T, db string) func(){
	"index locked": func(t *testing.T, db string) func() {
		put(t, db, ".git/index.lock", "")
		return func() { os.Remove(filepath.Join(db, ".git/index.lock")) }
	},
	"commit refused": func(t *testing.T, db string) func() {
		hook := filepath.Join(db, ".git/hooks/reference-transaction")
		os.MkdirAll(filepath.Dir(hook), 0o700)
		// It also lists what agents could read at the moment of the commit.
		if err := os.WriteFile(hook, []byte("#!/bin/sh\n[ \"$1\" = prepared ] || exit 0\nls \"$(git rev-parse --absolute-git-dir)/../inbox\" > \"$(git rev-parse --absolute-git-dir)/seen\"\nexit 1\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return func() { os.Remove(hook) }
	},
	"objects not writable": func(t *testing.T, db string) func() {
		if os.Getuid() == 0 {
			t.Skip("root can write anywhere")
		}
		mode := func(m os.FileMode) {
			filepath.Walk(filepath.Join(db, ".git/objects"), func(p string, i os.FileInfo, err error) error {
				if err == nil && i.IsDir() {
					return os.Chmod(p, m)
				}
				return err
			})
		}
		mode(0o500)
		t.Cleanup(func() { mode(0o700) })
		return func() { mode(0o700) }
	},
}

func TestFailedSaveLeavesNothingAndRetryCommitsOnce(t *testing.T) {
	for name, fault := range faults {
		for _, restart := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", restart"}[restart], func(t *testing.T) {
				t.Parallel()
				db := savingDB(t)
				h := server.NewCommitterRouter(db, false, "")
				status, start := git(t, db, "status", "--porcelain", "-uall"), commits(t, db)
				repair := fault(t, db)
				if code, out := post(h, "/capture", note("k")); code != 500 {
					t.Fatal("a failed save was reported as", code, out)
				}
				if seen, err := os.ReadFile(filepath.Join(db, ".git/seen")); err == nil && strings.TrimSpace(string(seen)) != "old.md" {
					t.Error("readable before it was committed:", string(seen))
				}
				repair()
				if now := git(t, db, "status", "--porcelain", "-uall"); now != status || commits(t, db) != start {
					t.Errorf("left behind:\n%s\nbefore:\n%s", now, status)
				}
				if restart {
					h = server.NewCommitterRouter(db, false, "")
				}
				code, id := post(h, "/capture", note("k"))
				if code != 200 || commits(t, db) != start+1 {
					t.Fatal("retry:", code, id, commits(t, db)-start, "new commits")
				}
				if code, again := post(h, "/capture", note("k")); code != 200 || again != id || commits(t, db) != start+1 {
					t.Error("saved twice:", again, id)
				}
				if read(t, db, "inbox/"+id+".md") != "the made-up comet" {
					t.Error("the note is not in place")
				}
				if now := git(t, db, "status", "--porcelain", "-uall"); now != status {
					t.Errorf("after the retry:\n%s\nbefore:\n%s", now, status)
				}
				if files := git(t, db, "show", "--name-only", "--format="); strings.TrimSpace(files) != "inbox/"+id+".md\ninbox/"+id+".md.meta.json" {
					t.Error("committed:", files)
				}
			})
		}
	}
}

func TestFailedVerifyKeepsThePage(t *testing.T) {
	for name, fault := range faults {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := savingDB(t)
			h := server.NewCommitterRouter(db, false, "")
			page, status, start := read(t, db, lampPage), git(t, db, "status", "--porcelain", "-uall"), commits(t, db)
			in := verdict(t, db)
			repair := fault(t, db)
			if code, out := post(h, "/verify", in); code != 500 {
				t.Fatal("a failed verdict was reported as", code, out)
			}
			repair()
			if read(t, db, lampPage) != page {
				t.Error("the page changed")
			}
			if now := git(t, db, "status", "--porcelain", "-uall"); now != status || commits(t, db) != start {
				t.Errorf("left behind:\n%s\nbefore:\n%s", now, status)
			}
			if code, out := post(h, "/verify", in); code != 200 || commits(t, db) != start+1 {
				t.Fatal("retry:", code, out)
			}
			now := read(t, db, lampPage)
			if !strings.Contains(now, "verification_status: verified") || !strings.Contains(now, "An edit that is not committed.") || git(t, db, "show", "HEAD:"+lampPage) != now {
				t.Error(now)
			}
			if files := git(t, db, "show", "--name-only", "--format="); strings.TrimSpace(files) != lampPage {
				t.Error("committed:", files)
			}
		})
	}
}

// TestCrashHelper is the committer that TestCrash kills.
func TestCrashHelper(t *testing.T) {
	db := os.Getenv("HIVESTASH_CRASH_DB")
	if db == "" {
		t.Skip("only run by TestCrash")
	}
	os.Setenv("HIVESTASH_CRASH_PID", strconv.Itoa(os.Getpid()))
	h := server.NewCommitterRouter(db, false, "")
	if os.Getenv("HIVESTASH_CRASH_ROUTE") == "/verify" {
		post(h, "/verify", verdict(t, db))
	} else {
		post(h, "/capture", note("k"))
	}
	t.Fatal("not killed")
}

// TestCrash kills the committer just before and just after Git moves the branch.
func TestCrash(t *testing.T) {
	crash := func(t *testing.T, route, moment string) string {
		db := savingDB(t)
		hook := filepath.Join(db, ".git/hooks/reference-transaction")
		os.MkdirAll(filepath.Dir(hook), 0o700)
		if err := os.WriteFile(hook, []byte("#!/bin/sh\n[ \"$1\" = "+moment+" ] || exit 0\nkill -9 $HIVESTASH_CRASH_PID\nexit 1\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestCrashHelper$")
		cmd.Env = append(os.Environ(), "HIVESTASH_CRASH_DB="+db, "HIVESTASH_CRASH_ROUTE="+route)
		if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != -1 {
			t.Fatal("the helper was not killed:", err)
		}
		for range 100 { // the Git command outlives it for a moment
			if out, _ := exec.Command("find", filepath.Join(db, ".git"), "-name", "*.lock", "!", "-name", "index.lock").Output(); len(out) == 0 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		os.Remove(hook)
		if notes, _ := filepath.Glob(filepath.Join(db, "inbox", "*.meta.json")); len(notes) > 0 {
			t.Error("readable after the crash:", notes)
		}
		return db
	}
	for moment, done := range map[string]int{"prepared": 0, "committed": 1} {
		t.Run("note, "+moment, func(t *testing.T) {
			t.Parallel()
			db := crash(t, "/capture", moment)
			h := server.NewCommitterRouter(db, false, "")
			notes, _ := filepath.Glob(filepath.Join(db, "inbox", "*.meta.json"))
			if commits(t, db) != 1+done || len(notes) != done {
				t.Error("after the restart:", commits(t, db), "commits,", notes)
			}
			code, id := post(h, "/capture", note("k"))
			if code != 200 || commits(t, db) != 2 || read(t, db, "inbox/"+id+".md") != "the made-up comet" {
				t.Error("retry:", code, id, commits(t, db))
			}
			if s := git(t, db, "status", "--porcelain", "-uall"); strings.Contains(s, id) {
				t.Error(s)
			}
		})
		t.Run("page, "+moment, func(t *testing.T) {
			t.Parallel()
			db := crash(t, "/verify", moment)
			page := read(t, db, lampPage)
			if strings.Contains(page, "verification_status: verified") {
				t.Error("changed before the commit was settled")
			}
			newer := page + "Written after the crash.\n"
			put(t, db, lampPage, newer)
			h := server.NewCommitterRouter(db, false, "")
			if read(t, db, lampPage) != newer {
				t.Error("the recovery replaced a newer text")
			}
			if code, out := post(h, "/verify", verdict(t, db)); code != 200 || !strings.Contains(read(t, db, lampPage), "Written after the crash.") {
				t.Error("verify:", code, out)
			}
		})
	}
}

// Notes that a failed commit left behind before this was fixed.
func TestLeftoverNotes(t *testing.T) {
	db := savingDB(t)
	meta := `{"source":"chat","author":"tester","date":"2030-01-02","sensitivity":"normal","request_key":"`
	put(t, db, "inbox/SAME.md.meta.json", meta+`k"}`)
	put(t, db, "inbox/SAME.md", "the made-up comet")
	put(t, db, "inbox/CUT.md.meta.json", meta+`k2"}`)
	put(t, db, "inbox/CUT.md", "the made-")
	h, start := server.NewCommitterRouter(db, false, ""), commits(t, db)
	for range 2 {
		if code, id := post(h, "/capture", note("k")); code != 200 || id != "SAME" || commits(t, db) != start+1 {
			t.Error("the same note:", code, id, commits(t, db)-start)
		}
	}
	if m := git(t, db, "show", "HEAD:inbox/SAME.md.meta.json"); m != meta+`k"}` {
		t.Error("metadata:", m)
	}
	if code, id := post(h, "/capture", note("k2")); code != 200 || id == "CUT" || commits(t, db) != start+2 {
		t.Error("a note cut short:", code, id)
	}
	if read(t, db, "inbox/CUT.md") != "the made-" || read(t, db, "inbox/old.md") != "left here by hand\n" {
		t.Error("a leftover note was changed")
	}
}

func TestRequestKeySurvivesIngest(t *testing.T) {
	db := savingDB(t)
	h := server.NewCommitterRouter(db, false, "")
	_, id := post(h, "/capture", note(`k "quoted"`))
	raw, err := vault.Add(db, filepath.Join(db, "inbox", id+".md"), vault.Capture{})
	if err != nil {
		t.Fatal(err)
	}
	git(t, db, "add", "inbox", "raw")
	git(t, db, "-c", "user.name=o", "-c", "user.email=o@example.invalid", "commit", "-q", "-m", "ingest")
	if code, again := post(h, "/capture", note(`k "quoted"`)); code != 200 || again != raw {
		t.Error(code, again)
	}
	other := note(`k "quoted"`)
	other["author"] = "someone else"
	if code, again := post(h, "/capture", other); code != 200 || again == raw {
		t.Error("another agent's key:", code, again)
	}
}
