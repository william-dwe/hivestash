package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// A change is made while holding Git's own index.lock, so no other Git command can stage or
// commit in between: the commit is made, the files are put in place, and only then does the new
// index replace the old one. The lock file says what is being changed, so that Recover can
// finish after a crash, or drop what was not committed. Only the paths of the change are touched.
const (
	lockName   = "index.lock"
	indexName  = "hivestash-index" // private: the next commit, then the next index
	lockWriter = "hivestash"
	lockWait   = 2 * time.Second

	// The one writer holds a flock on this file. Whoever does not hold it must not touch any of
	// the above: a lock that says hivestash is a dead writer's only because nobody else is alive.
	writerLockName = "hivestash-committer"
	// A writer that was just stopped, or a Git command it left running, gets this long to end.
	writerLockWait = 3 * time.Second
)

// journal is what this writer puts in the lock file.
type journal struct {
	Writer  string
	Changes []change
}

type change struct {
	Path string
	Base string // vault.Version of the file being replaced; "" if there is none
	New  string // vault.Version of the new text
	Blob string // the new text as Git stores it
}

// newFile is a text to commit. The file must still have the version base.
type newFile struct {
	path, base, text string
	exact            bool // stored byte for byte, whatever the clone's settings say, and not executable
	gone             bool // the file is deleted instead
}

var (
	errNotCommitted = errors.New("nothing was committed")
	errMoved        = errors.New("the branch moved meanwhile")
)

func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// run runs git in the database and returns its output. index replaces the usual index file.
func (r hivestashDBWriterImpl) run(ctx context.Context, index, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.dir, "-c", "user.name=hivestash-committer",
		"-c", "user.email=committer@hivestash.invalid", "-c", "core.fsmonitor=false"}, args...)...)
	// A command that outlives a killed writer keeps the flock until it ends, so that the next
	// writer does not start beside it. These two may run long and do not touch what is locked.
	if r.lock != nil && args[0] != "gc" && args[0] != "push" {
		cmd.ExtraFiles = []*os.File{r.lock}
	}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) } // lets git remove its locks
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(os.Environ(), r.env...)
	if index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	var out, problem strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &problem
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, problem.String())
	}
	return out.String(), nil
}

// gitDir returns the .git folder. The database must be the top of its own repository.
func (r hivestashDBWriterImpl) gitDir(ctx context.Context) (string, error) {
	out, err := r.run(ctx, "", "", "rev-parse", "--absolute-git-dir", "--show-prefix")
	if err != nil {
		return "", err
	}
	dir, prefix, _ := strings.Cut(out, "\n")
	if strings.TrimSpace(prefix) != "" {
		return "", errors.New("the hivestash-db is not the top of a Git repository")
	}
	return dir, nil
}

// writableGitDir is gitDir, if this writer's lock still is the one in there. It is not if somebody
// replaced .git, for example from a backup, and then another writer may be at work.
func (r hivestashDBWriterImpl) writableGitDir(ctx context.Context) (string, error) {
	dir, err := r.gitDir(ctx)
	if err != nil {
		return "", err
	}
	mine, err := r.lock.Stat()
	if err != nil {
		return "", err
	}
	if now, err := os.Stat(filepath.Join(dir, writerLockName)); err != nil || !os.SameFile(mine, now) {
		return "", fmt.Errorf("%s was replaced while the committer was running; restart the committer", filepath.Join(dir, writerLockName))
	}
	return dir, nil
}

// head returns the current commit, or "" before the first one.
func (r hivestashDBWriterImpl) head(ctx context.Context) (string, error) {
	out, err := r.run(ctx, "", "", "rev-parse", "-q", "--verify", "HEAD")
	if exitCode(err) == 1 {
		return "", nil
	}
	return strings.TrimSpace(out), err
}

func writeSynced(path string, data []byte, mode os.FileMode) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}

// version returns the version of the file at path now; "" if there is none.
func (r hivestashDBWriterImpl) version(path string) (string, error) {
	b, err := os.ReadFile(filepath.Join(r.dir, path))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return vault.Version(string(b)), err
}

// waiting is where a new text waits: beside its place, so that moving it there cannot fail for
// a missing folder, a missing permission or another disk. Readers skip it.
func (r hivestashDBWriterImpl) waiting(i int, c change) string {
	return filepath.Join(r.dir, filepath.Dir(c.Path), vault.WaitingPrefix+strconv.Itoa(i))
}

// commit commits exactly these files and puts them in place. Without an error, both are done.
func (r hivestashDBWriterImpl) commit(ctx context.Context, message string, files ...newFile) error {
	dir, err := r.writableGitDir(ctx)
	if err != nil {
		return err
	}
	j := journal{Writer: lockWriter}
	for _, f := range files {
		if f.gone {
			j.Changes = append(j.Changes, change{Path: f.path, Base: f.base})
			continue
		}
		how := "--path=" + f.path // with the clone's line ends and filters, as git add would
		if f.exact {
			how = "--no-filters"
		}
		blob, err := r.run(ctx, "", f.text, "hash-object", "-w", "--stdin", how)
		if err != nil {
			return err
		}
		j.Changes = append(j.Changes, change{f.path, f.base, vault.Version(f.text), strings.TrimSpace(blob)})
	}
	for range 5 {
		if err = lock(ctx, dir, j); err != nil {
			return err
		}
		made := r.record(ctx, dir, message, j, files)
		// Ask Git what happened: a command can be cut off after it did its work.
		if err = r.finish(ctx, dir, j, made == nil); errors.Is(err, errNotCommitted) {
			err = errors.Join(made, err)
		}
		if !errors.Is(err, errMoved) {
			break
		}
	}
	if err == nil {
		_, _ = r.run(ctx, "", "", "gc", "--auto", "--quiet") // as git commit does
	}
	return err
}

// lock takes index.lock with the journal already in it. It waits a little for another command.
func lock(ctx context.Context, dir string, j journal) error {
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	ready := filepath.Join(dir, "hivestash-lock")
	defer os.Remove(ready)
	if err := writeSynced(ready, b, 0o600); err != nil {
		return err
	}
	for until := time.Now().Add(lockWait); ; {
		err := os.Link(ready, filepath.Join(dir, lockName))
		if !errors.Is(err, os.ErrExist) || time.Now().After(until) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// record makes the commit. Everything that can fail is done before the branch moves.
func (r hivestashDBWriterImpl) record(ctx context.Context, dir, message string, j journal, files []newFile) error {
	head, err := r.head(ctx)
	if err != nil {
		return err
	}
	entries := ""
	for i, c := range j.Changes {
		now, err := r.version(c.Path)
		if err != nil {
			return err
		}
		if now != c.Base {
			return errorlist.ErrChanged
		}
		old, err := r.run(ctx, "", "", "ls-files", "-s", "-z", "--", ":(literal)"+c.Path)
		if err != nil {
			return err
		}
		fields := strings.Fields(old)
		if len(fields) > 2 && fields[2] != "0" {
			return fmt.Errorf("%s has unresolved merge conflicts", c.Path)
		}
		mode := "100644"
		if len(fields) > 2 && !files[i].exact {
			mode = fields[0]
		}
		if files[i].gone {
			entries += removal(head, c.Path)
			continue
		}
		entries += mode + " " + c.Blob + "\t" + c.Path + "\x00"

		perm := os.FileMode(0o640)
		if info, err := os.Stat(filepath.Join(r.dir, c.Path)); err == nil {
			perm = info.Mode().Perm()
		} else if err := os.MkdirAll(filepath.Join(r.dir, filepath.Dir(c.Path)), 0o750); err != nil {
			return err
		}
		if err := writeSynced(r.waiting(i, c), []byte(files[i].text), perm); err != nil {
			return err
		}
		if now != "" {
			if err := os.Chmod(r.waiting(i, c), perm); err != nil { // whatever the umask is
				return err
			}
		}
	}

	// The commit is the last one plus this change, so nothing else that is staged gets in.
	index, err := newIndex(dir)
	if err != nil {
		return err
	}
	from, parent := "--empty", []string(nil)
	if head != "" {
		from, parent = head, []string{"-p", head}
	}
	if _, err := r.run(ctx, index, "", "read-tree", from); err != nil {
		return err
	}
	if _, err := r.run(ctx, index, entries, "update-index", "-z", "--index-info"); err != nil {
		return err
	}
	tree, err := r.run(ctx, index, "", "write-tree")
	if err != nil {
		return err
	}
	// Git only warns about a path it will not have, and leaves it out. Then no commit is made.
	if err := r.intended(ctx, head, strings.TrimSpace(tree), j); err != nil {
		return err
	}
	if err := r.nextIndex(ctx, dir, entries); err != nil {
		return err
	}
	if head != "" {
		if old, err := r.run(ctx, "", "", "rev-parse", head+"^{tree}"); err != nil || old == tree {
			return err // already committed just like this
		}
	}
	commit, err := r.run(ctx, "", "", append([]string{"commit-tree", strings.TrimSpace(tree), "-m", message}, parent...)...)
	if err != nil {
		return err
	}
	if _, err = r.run(ctx, "", "", "update-ref", "-m", "commit: "+message, "HEAD", strings.TrimSpace(commit), head); err != nil {
		if now, herr := r.head(ctx); herr == nil && now != head {
			return errors.Join(errMoved, err)
		}
	}
	return err
}

// removal is the line that makes update-index drop a path. Ids are as long as the repository's.
func removal(head, path string) string {
	return "0 " + strings.Repeat("0", len(head)) + "\t" + path + "\x00"
}

// holds reports whether the entries of a tree are what the changes ask for.
func holds(entries string, changes []change) bool {
	for _, c := range changes {
		if c.Blob == "" && strings.Contains(entries, "\t"+c.Path+"\x00") ||
			c.Blob != "" && !strings.Contains(entries, " "+c.Blob+"\t"+c.Path+"\x00") {
			return false
		}
	}
	return true
}

// entries lists what a commit or tree has at the paths of the changes.
func (r hivestashDBWriterImpl) entries(ctx context.Context, tree string, changes []change) (string, error) {
	args := []string{"ls-tree", "-z", tree, "--"}
	for _, c := range changes {
		args = append(args, c.Path)
	}
	return r.run(ctx, "", "", args...)
}

// intended refuses a tree that is not the last commit plus exactly these changes.
func (r hivestashDBWriterImpl) intended(ctx context.Context, head, tree string, j journal) error {
	entries, err := r.entries(ctx, tree, j.Changes)
	if err != nil {
		return err
	}
	exactly := holds(entries, j.Changes)
	if head != "" {
		out, err := r.run(ctx, "", "", "diff-tree", "-r", "-z", "--name-only", "--no-renames", head, tree)
		if err != nil {
			return err
		}
		for _, p := range strings.FieldsFunc(out, func(c rune) bool { return c == 0 }) {
			exactly = exactly && slices.ContainsFunc(j.Changes, func(c change) bool { return c.Path == p })
		}
	}
	if !exactly {
		return errors.New("git would not commit exactly these files")
	}
	return nil
}

// ownPath refuses a path of a journal that the writer could not have meant: one that is not
// plain, leads through a link, or deletes anything but a file of a skill. Whoever can write in
// .git can leave a journal behind.
func (r hivestashDBWriterImpl) ownPath(c change) error {
	if !filepath.IsLocal(c.Path) || path.Clean(c.Path) != c.Path || c.Blob == "" && !strings.HasPrefix(c.Path, "skills/") {
		return fmt.Errorf("the journal names %q, which is not a path it may change", c.Path)
	}
	return r.noLink(c.Path)
}

// newIndex returns the path of the private index, with nothing there.
func newIndex(dir string) (string, error) {
	index := filepath.Join(dir, indexName)
	for _, p := range []string{index, index + ".lock"} { // a crash can leave them
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return index, nil
}

// nextIndex prepares the current index plus entries as the private index.
func (r hivestashDBWriterImpl) nextIndex(ctx context.Context, dir, entries string) error {
	index, err := newIndex(dir)
	if err != nil {
		return err
	}
	now := filepath.Join(dir, "index")
	info, err := os.Stat(now)
	if err == nil {
		b, err := os.ReadFile(now)
		if err != nil {
			return err
		}
		// Git compares this time with that of each file to notice quick edits.
		if err := errors.Join(writeSynced(index, b, info.Mode().Perm()), os.Chtimes(index, info.ModTime(), info.ModTime())); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_, err = r.run(ctx, index, entries, "update-index", "-z", "--index-info")
	return err
}

// finish puts the files and the index in place if the change is in the last commit, and drops
// it if not (errNotCommitted). Then it gives the lock back. It keeps the lock only if it cannot
// tell, or cannot write the index. A file that cannot be put in place is an error but holds up
// nothing else: it is committed, and Find puts it back when the request is repeated.
func (r hivestashDBWriterImpl) finish(ctx context.Context, dir string, j journal, indexReady bool) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	head, err := r.head(ctx)
	if err != nil {
		return err
	}
	entries := ""
	if head != "" {
		var ours []change // Git stops at a path outside the repository
		for _, c := range j.Changes {
			if filepath.IsLocal(c.Path) {
				ours = append(ours, c)
			}
		}
		if entries, err = r.entries(ctx, head, ours); err != nil {
			return err
		}
	}
	committed, removals := holds(entries, j.Changes), ""
	for _, c := range j.Changes {
		if c.Blob == "" {
			removals += removal(head, c.Path)
		}
	}
	index := filepath.Join(dir, indexName)
	if !committed {
		for i, c := range j.Changes {
			if r.ownPath(c) == nil {
				_ = os.Remove(r.waiting(i, c))
			}
		}
		_ = os.Remove(index)
		return errors.Join(errNotCommitted, os.Remove(filepath.Join(dir, lockName)))
	}
	if !indexReady {
		if err := r.nextIndex(ctx, dir, entries+removals); err != nil {
			return err
		}
	}
	var misplaced error
	for i, c := range j.Changes {
		err := r.ownPath(c)
		if err == nil {
			err = r.place(r.waiting(i, c), c)
		}
		if err != nil {
			misplaced = errors.Join(misplaced, fmt.Errorf("%s is committed but not in place: %w", c.Path, err))
		}
	}
	if err := os.Rename(index, filepath.Join(dir, "index")); err != nil {
		return errors.Join(misplaced, err)
	}
	return errors.Join(misplaced, os.Remove(filepath.Join(dir, lockName)))
}

// place moves a committed text to where it is read. A file that somebody changed in the
// meantime is left alone: their text is the newer one, and ours is in the commit.
func (r hivestashDBWriterImpl) place(waiting string, c change) error {
	now, err := r.version(c.Path)
	if c.Blob == "" { // deleted
		if err == nil && now != "" && now == c.Base {
			err = os.Remove(filepath.Join(r.dir, c.Path))
			now = ""
		}
		if err == nil && now != "" {
			err = errorlist.ErrChanged
		}
		// Folders left empty go too; one that holds something stays.
		for d := filepath.Dir(c.Path); err == nil && d != "." && d != "skills"; d = filepath.Dir(d) {
			if os.Remove(filepath.Join(r.dir, d)) != nil {
				break
			}
		}
		return err
	}
	if err == nil && now == c.Base {
		if err = os.Rename(waiting, filepath.Join(r.dir, c.Path)); err == nil {
			return nil
		}
	}
	_ = os.Remove(waiting)
	if now == c.New {
		return nil // placed before a crash
	}
	if err == nil {
		err = errorlist.ErrChanged
	}
	return err
}

func (r hivestashDBWriterImpl) Recover(ctx context.Context) error {
	dir, err := r.writableGitDir(ctx)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, lockName)
	b, err := os.ReadFile(path)
	var j journal
	if err != nil || json.Unmarshal(b, &j) != nil || j.Writer != lockWriter {
		return nil // no lock, or that of another Git command
	}
	err = r.finish(ctx, dir, j, false)
	if _, held := os.Lstat(path); held == nil {
		return err
	}
	if err != nil && !errors.Is(err, errNotCommitted) {
		log.Print(err)
	}
	return nil
}
