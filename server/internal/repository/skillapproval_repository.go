package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// SkillApprovalRepository is the owner's list of approved skills, by name. It is kept
// outside the hivestash-db, so that committing there approves nothing.
type SkillApprovalRepository interface {
	// Approved returns the list: empty, with the reason, if it is damaged or cannot be read.
	Approved() (map[string]entity.SkillApproval, error)
	// Set approves one version of a skill; an empty version withdraws it.
	Set(name string, approval entity.SkillApproval) error
}

type skillApprovalRepositoryImpl struct{ path string }

// NewSkillApprovalRepository keeps the list in the file at path. An empty path approves nothing.
func NewSkillApprovalRepository(path string) SkillApprovalRepository {
	return skillApprovalRepositoryImpl{path}
}

func (r skillApprovalRepositoryImpl) Approved() (map[string]entity.SkillApproval, error) {
	none := map[string]entity.SkillApproval{}
	if r.path == "" {
		return none, nil
	}
	b, err := os.ReadFile(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	var list map[string]entity.SkillApproval
	if err == nil {
		err = json.Unmarshal(b, &list)
	}
	if err != nil || list == nil { // a half-read list is not used
		return none, fmt.Errorf("the list of approved skills %s is damaged: %w", r.path, errors.Join(err, errors.New("nothing in it counts")))
	}
	return list, nil
}

// Set replaces the file in one step, and takes a lock so that no change is lost when the
// command and the server write at once. A damaged list is not written over.
func (r skillApprovalRepositoryImpl) Set(name string, approval entity.SkillApproval) error {
	if r.path == "" {
		return errors.New("no place for the list of approved skills is set")
	}
	unlock, err := lockFile(r.path + ".lock")
	if err != nil {
		return fmt.Errorf("the list of approved skills: %w", err)
	}
	defer unlock()
	list, err := r.Approved()
	if err != nil {
		return err
	}
	if approval.Version == "" {
		if _, ok := list[name]; !ok {
			return fmt.Errorf("%q is not in the list of approved skills", name)
		}
		delete(list, name)
	} else {
		list[name] = approval
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(r.path, append(b, '\n'))
}

// lockFile takes the lock at path, waiting a little for whoever holds it.
func lockFile(path string) (unlock func(), err error) {
	lock, err := os.OpenFile(path, os.O_RDONLY|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for until := time.Now().Add(lockWait); ; time.Sleep(20 * time.Millisecond) {
		ok, err := tryLock(lock)
		if err == nil && !ok && time.Now().After(until) {
			err = errors.New("it is being written; try again")
		}
		if err != nil {
			lock.Close()
			return nil, err
		}
		if ok {
			return func() { lock.Close() }, nil
		}
	}
}

// replaceFile replaces the file at path in one step, and waits for the disk.
func replaceFile(path string, data []byte) error {
	next := path + ".new"
	if err := writeSynced(next, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(next, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
