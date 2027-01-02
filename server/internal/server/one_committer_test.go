package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/server"
)

// TestCommitterHelper is the committer the tests below start as a process of its own.
func TestCommitterHelper(t *testing.T) {
	if os.Getenv("HIVESTASH_TEST_COMMITTER") == "" {
		t.Skip("only run by other tests")
	}
	fmt.Fprintln(os.Stderr, "ended:", server.Commit())
	os.Exit(3)
}

type process struct {
	cmd    *exec.Cmd
	out    *bytes.Buffer
	ended  chan struct{}
	socket string
}

func startCommitter(t *testing.T, db, socket string) *process {
	t.Helper()
	p := &process{cmd: exec.Command(os.Args[0], "-test.run=^TestCommitterHelper$"), out: &bytes.Buffer{}, ended: make(chan struct{}), socket: socket}
	p.cmd.Env = append(os.Environ(), "HIVESTASH_TEST_COMMITTER=1", "HIVESTASH_DB="+db, "HIVESTASH_SOCKET="+socket)
	p.cmd.Stderr = p.out
	p.cmd.WaitDelay = time.Second // do not wait for Git commands that outlive it
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.cmd.Wait(); close(p.ended) }()
	t.Cleanup(p.kill)
	return p
}

func (p *process) kill() {
	p.cmd.Process.Kill()
	<-p.ended
}

func (p *process) listening() bool {
	c, err := net.Dial("unix", p.socket)
	if err == nil {
		c.Close()
	}
	return err == nil
}

func (p *process) save(text, key string) (string, error) {
	return client.NewCommitterClient(p.socket).Save(context.Background(), entity.Submission{Text: text, Source: "chat", Author: "tester", Asset: "general", RequestKey: key})
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 600 {
		if ok() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("waited too long until", what)
}

// contents lists every file of the database, .git included, with a hash of its text.
func contents(t *testing.T, dir string) string {
	t.Helper()
	var out strings.Builder
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		fmt.Fprintf(&out, "%s %x\n", strings.TrimPrefix(p, dir), sha256.Sum256(b))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// pauseCommits makes a commit wait, just before the branch moves, until resume is called.
func pauseCommits(t *testing.T, db string) (paused func() bool, resume func()) {
	t.Helper()
	dir := t.TempDir()
	hook := filepath.Join(db, ".git/hooks/reference-transaction")
	os.MkdirAll(filepath.Dir(hook), 0o700)
	script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = prepared ] || exit 0\n[ -e %[1]s/go ] && exit 0\ntouch %[1]s/paused\nn=0\nwhile [ ! -e %[1]s/go ] && [ $n -lt 400 ]; do sleep 0.05; n=$((n+1)); done\nexit 0\n", dir)
	if err := os.WriteFile(hook, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	resume = func() { os.WriteFile(filepath.Join(dir, "go"), nil, 0o600) }
	t.Cleanup(resume)
	return func() bool { _, err := os.Stat(filepath.Join(dir, "paused")); return err == nil }, resume
}

func refuses(t *testing.T, p *process, why string) {
	t.Helper()
	select {
	case <-p.ended:
	case <-time.After(20 * time.Second):
		t.Fatal("it did not refuse to start")
	}
	if p.cmd.ProcessState.ExitCode() != 3 || !strings.Contains(p.out.String(), why) {
		t.Error("it ended with:", p.cmd.ProcessState, p.out)
	}
}

func TestSecondCommitterRefusesToStart(t *testing.T) {
	for _, sameSocket := range []bool{false, true} {
		for _, saving := range []bool{false, true} {
			t.Run(fmt.Sprintf("same socket %v, during a save %v", sameSocket, saving), func(t *testing.T) {
				t.Parallel()
				db, run := savingDB(t), t.TempDir()
				first := startCommitter(t, db, filepath.Join(run, "a"))
				eventually(t, "the first one listens", first.listening)
				var id string
				var err error
				done := make(chan struct{})
				resume := func() {}
				if saving {
					var paused func() bool
					paused, resume = pauseCommits(t, db)
					go func() { id, err = first.save("the made-up comet", "k"); close(done) }()
					eventually(t, "the save is under way", paused)
				}
				before := contents(t, db)
				socket := first.socket
				if !sameSocket {
					socket = filepath.Join(run, "b")
				}
				refuses(t, startCommitter(t, db, socket), "another committer is running on this database")
				if now := contents(t, db); now != before {
					t.Errorf("the second one changed the database:\n%s\nbefore:\n%s", now, before)
				}
				if _, err := os.Stat(filepath.Join(run, "b")); err == nil {
					t.Error("the second one made its socket")
				}
				resume()
				if saving {
					<-done
				} else {
					id, err = first.save("the made-up comet", "k")
				}
				if err != nil {
					t.Fatal("the first one's save:", err, first.out)
				}
				saved(t, db, id)
			})
		}
	}
}

func TestNextCommitterRecoversAfterAKill(t *testing.T) {
	db, run := savingDB(t), t.TempDir()
	status := git(t, db, "status", "--porcelain", "-uall")
	first := startCommitter(t, db, filepath.Join(run, "a"))
	eventually(t, "the first one listens", first.listening)
	paused, resume := pauseCommits(t, db)
	go first.save("the made-up comet", "k")
	eventually(t, "the save is under way", paused)
	first.kill()
	if read(t, db, ".git/index.lock") == "" {
		t.Fatal("no lock was left")
	}
	// The killed one's Git command is still running and may yet commit, so nobody may start.
	before := contents(t, db)
	refuses(t, startCommitter(t, db, first.socket), "another committer is running on this database")
	if contents(t, db) != before {
		t.Error("it recovered beside a running Git command")
	}
	next := startCommitter(t, db, first.socket)
	time.Sleep(300 * time.Millisecond)
	resume()
	eventually(t, "the next one listens", next.listening)
	if _, err := os.Stat(filepath.Join(db, ".git/index.lock")); err == nil {
		t.Error("the lock is still there")
	}
	id, err := next.save("the made-up comet", "k")
	if err != nil {
		t.Fatal(err, next.out)
	}
	saved(t, db, id)
	if now := git(t, db, "status", "--porcelain", "-uall"); now != status {
		t.Errorf("left behind:\n%s\nbefore:\n%s", now, status)
	}
}

func TestCommitterInALinkedWorktree(t *testing.T) {
	main := savingDB(t)
	db, run := filepath.Join(t.TempDir(), "linked"), t.TempDir()
	git(t, main, "worktree", "add", "-q", "-b", "linked", db)
	first := startCommitter(t, db, filepath.Join(run, "a"))
	eventually(t, "it listens", first.listening)
	refuses(t, startCommitter(t, db, filepath.Join(run, "b")), "another committer is running on this database")
	id, err := first.save("the made-up comet", "k")
	if err != nil {
		t.Fatal(err, first.out)
	}
	saved(t, db, id)
}

func TestCommitterKeepsOffTheSocketOfAnotherDatabase(t *testing.T) {
	run := t.TempDir()
	db, other := savingDB(t), savingDB(t)
	first := startCommitter(t, db, filepath.Join(run, "a"))
	eventually(t, "it listens", first.listening)
	refuses(t, startCommitter(t, other, first.socket), "is listening on")
	id, err := first.save("the made-up comet", "k")
	if err != nil {
		t.Fatal(err)
	}
	saved(t, db, id)
}

func TestReplacedGitFolderStopsSaving(t *testing.T) {
	db := savingDB(t)
	h := committer(t, db)
	if out, err := exec.Command("sh", "-c", "cd '"+db+"' && cp -r .git new && mv .git ../old-git && mv new .git").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	start := commits(t, db)
	if code, _ := post(h, "/capture", note("k")); code != 500 || commits(t, db) != start {
		t.Error("saved without the lock of this .git:", code)
	}
	if code, id := post(committer(t, db), "/capture", note("k")); code != 200 {
		t.Error("after a restart:", code, id)
	}
}

var open sync.Map // database: its writer

// committer is a committer inside this process. Calling it again for a database restarts it.
func committer(t *testing.T, db string) http.Handler {
	t.Helper()
	if old, ok := open.LoadAndDelete(db); ok {
		old.(repository.HivestashDBWriter).Close()
	}
	notes, err := repository.OpenHivestashDBWriter(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	open.Store(db, notes)
	t.Cleanup(func() { notes.Close() })
	return server.NewCommitterRouter(notes, false, "")
}
