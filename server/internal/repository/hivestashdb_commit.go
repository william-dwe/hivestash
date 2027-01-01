package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/william-dwe/hivestash/server/internal/vault"
)

// A change reaches the files agents read only after Git has committed it. Until then the new
// text waits inside .git, next to a journal of what is being changed, so that Recover can
// finish or undo it even after a crash. Only the paths of that change are ever touched.
const (
	journalName = "hivestash-journal"
	indexName   = "hivestash-index"
	waitingName = "hivestash-new-" // and the number of the file in the journal
)

// change is one file of a commit, as the journal keeps it.
type change struct {
	Path     string
	Base     string // vault.Version of the file being replaced; "" if there is none
	Entry    string // the new index entry, as ls-files -s -z prints it
	OldEntry string // the index entries before, in the same form
}

type newFile struct {
	path string
	text []byte
}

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
		"-c", "user.email=committer@hivestash.invalid"}, args...)...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) } // lets git remove its locks
	cmd.WaitDelay = 5 * time.Second
	if index != "" {
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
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

// head returns the current commit, or "" before the first one.
func (r hivestashDBWriterImpl) head(ctx context.Context) (string, error) {
	out, err := r.run(ctx, "", "", "rev-parse", "-q", "--verify", "HEAD")
	if exitCode(err) == 1 {
		return "", nil
	}
	return strings.TrimSpace(out), err
}

func (r hivestashDBWriterImpl) indexEntries(ctx context.Context, path string) (string, error) {
	return r.run(ctx, "", "", "ls-files", "-s", "-z", "--", ":(literal)"+path)
}

// setEntries replaces the index entries of one path.
func (r hivestashDBWriterImpl) setEntries(ctx context.Context, index string, c change, entries string) error {
	id := strings.Fields(c.Entry)[1]
	_, err := r.run(ctx, index, "0 "+strings.Repeat("0", len(id))+"\t"+c.Path+"\x00"+entries,
		"update-index", "-z", "--index-info")
	return err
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

// base returns the version and mode of the file at path now; "" if there is none.
func (r hivestashDBWriterImpl) base(path string) (string, os.FileMode, error) {
	full := filepath.Join(r.dir, path)
	b, err := os.ReadFile(full)
	if errors.Is(err, os.ErrNotExist) {
		return "", 0o640, nil
	}
	if err != nil {
		return "", 0, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return "", 0, err
	}
	return vault.Version(string(b)), info.Mode().Perm(), nil
}

// commit commits exactly these files, then puts them in place. After an error none of them
// is in place, and Recover settles whatever could not be undone here.
func (r hivestashDBWriterImpl) commit(ctx context.Context, message string, files ...newFile) error {
	dir, err := r.gitDir(ctx)
	if err != nil {
		return err
	}
	changes, err := r.prepare(ctx, dir, files)
	if err != nil {
		return err
	}
	made := r.record(ctx, dir, message, changes)
	// Ask Git what happened instead of trusting the error: a command can be cut off after its work.
	committed, err := r.settle(ctx, dir, changes)
	if err != nil {
		return errors.Join(made, err)
	}
	if !committed {
		return errors.Join(errors.New("nothing was committed"), made)
	}
	_, _ = r.run(ctx, "", "", "gc", "--auto", "--quiet") // as git commit does
	return nil
}

// prepare stores the new texts out of sight and writes the journal.
func (r hivestashDBWriterImpl) prepare(ctx context.Context, dir string, files []newFile) (changes []change, err error) {
	journal := filepath.Join(dir, journalName)
	defer func() {
		if err != nil { // nothing has changed yet, so only the waiting texts are to be removed
			_ = os.Remove(journal + ".tmp")
			for i := range files {
				_ = os.Remove(filepath.Join(dir, waitingName+strconv.Itoa(i)))
			}
		}
	}()
	for i, f := range files {
		base, mode, err := r.base(f.path)
		if err != nil {
			return nil, err
		}
		waiting := filepath.Join(dir, waitingName+strconv.Itoa(i))
		if err := writeSynced(waiting, f.text, mode); err != nil {
			return nil, err
		}
		blob, err := r.run(ctx, "", string(f.text), "hash-object", "-w", "--stdin", "--path="+f.path)
		if err != nil {
			return nil, err
		}
		old, err := r.indexEntries(ctx, f.path)
		if err != nil {
			return nil, err
		}
		gitMode := "100644"
		if strings.HasPrefix(old, "100755 ") {
			gitMode = "100755"
		}
		changes = append(changes, change{Path: f.path, Base: base, OldEntry: old,
			Entry: gitMode + " " + strings.TrimSpace(blob) + " 0\t" + f.path + "\x00"})
	}
	b, err := json.Marshal(changes)
	if err != nil {
		return nil, err
	}
	if err := writeSynced(journal+".tmp", b, 0o600); err != nil {
		return nil, err
	}
	return changes, os.Rename(journal+".tmp", journal)
}

// record makes the commit. The branch moves last, and only if nobody else moved it.
func (r hivestashDBWriterImpl) record(ctx context.Context, dir, message string, changes []change) error {
	head, err := r.head(ctx)
	if err != nil {
		return err
	}
	// A private index holds the last commit plus this change, so nothing else that is staged gets in.
	index := filepath.Join(dir, indexName)
	_ = os.Remove(index + ".lock") // left by a crash; only this writer uses it
	defer os.Remove(index)
	from, parent := []string{"read-tree", "--empty"}, []string(nil)
	if head != "" {
		from, parent = []string{"read-tree", head}, []string{"-p", head}
	}
	if _, err := r.run(ctx, index, "", from...); err != nil {
		return err
	}
	for _, c := range changes {
		if err := r.setEntries(ctx, index, c, c.Entry); err != nil {
			return err
		}
	}
	tree, err := r.run(ctx, index, "", "write-tree")
	if err != nil {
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
	// The real index first: if it is locked, nothing has been committed yet.
	for _, c := range changes {
		if err := r.setEntries(ctx, "", c, c.Entry); err != nil {
			return err
		}
	}
	_, err = r.run(ctx, "", "", "update-ref", "-m", "commit: "+message, "HEAD", strings.TrimSpace(commit), head)
	return err
}

// settle finishes each change that is in the last commit and undoes the others. It reports
// whether all were committed. On an error the journal stays, for Recover.
func (r hivestashDBWriterImpl) settle(ctx context.Context, dir string, changes []change) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	head, err := r.head(ctx)
	if err != nil {
		return false, err
	}
	all := true
	for i, c := range changes {
		waiting := filepath.Join(dir, waitingName+strconv.Itoa(i))
		blob, in := strings.Fields(c.Entry)[1], ""
		if head != "" {
			if in, err = r.run(ctx, "", "", "ls-tree", "-z", head, "--", c.Path); err != nil {
				return false, err
			}
		}
		if f := strings.Fields(in); len(f) > 2 && f[2] == blob {
			if err := r.place(waiting, c); err != nil {
				return false, err
			}
			continue
		}
		all = false
		now, err := r.indexEntries(ctx, c.Path)
		if err != nil {
			return false, err
		}
		if now == c.Entry && now != c.OldEntry {
			if err := r.setEntries(ctx, "", c, c.OldEntry); err != nil {
				return false, err
			}
		}
		if err := os.Remove(waiting); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return all, os.Remove(filepath.Join(dir, journalName))
}

// place moves a committed text to where it is read. A file that somebody changed in the
// meantime is left alone: their text is the newer one, and ours is in the commit.
func (r hivestashDBWriterImpl) place(waiting string, c change) error {
	now, mode, err := r.base(c.Path)
	if err != nil {
		return err
	}
	if now != c.Base {
		err = os.Remove(waiting)
	} else {
		if now != "" {
			err = os.Chmod(waiting, mode)
		}
		if err == nil {
			err = os.Rename(waiting, filepath.Join(r.dir, c.Path))
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		if _, gone := os.Stat(waiting); errors.Is(gone, os.ErrNotExist) {
			return nil // placed before the crash
		}
	}
	return err
}

func (r hivestashDBWriterImpl) Recover(ctx context.Context) error {
	dir, err := r.gitDir(ctx)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(dir, journalName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var changes []change
	if err := json.Unmarshal(b, &changes); err != nil {
		return fmt.Errorf("%s: %w", journalName, err)
	}
	_, err = r.settle(ctx, dir, changes)
	return err
}
