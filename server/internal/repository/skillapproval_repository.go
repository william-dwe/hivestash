package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// SkillApprovalRepository is the owner's list of approved skills, name to version. It is kept
// outside the hivestash-db, so that committing there approves nothing.
type SkillApprovalRepository interface {
	// Approved returns the list: empty, with the reason, if it is damaged or cannot be read.
	Approved() (map[string]string, error)
	// Set approves this version of a skill; an empty version withdraws it.
	Set(name, version string) error
}

type skillApprovalRepositoryImpl struct{ path string }

// NewSkillApprovalRepository keeps the list in the file at path. An empty path approves nothing.
func NewSkillApprovalRepository(path string) SkillApprovalRepository {
	return skillApprovalRepositoryImpl{path}
}

func (r skillApprovalRepositoryImpl) Approved() (map[string]string, error) {
	if r.path == "" {
		return map[string]string{}, nil
	}
	b, err := os.ReadFile(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	var list map[string]string
	if err == nil {
		err = json.Unmarshal(b, &list)
	}
	if err != nil || list == nil { // a half-read list is not used
		return map[string]string{}, fmt.Errorf("the list of approved skills %s is damaged: %w", r.path, errors.Join(err, errors.New("nothing in it counts")))
	}
	return list, nil
}

// Set replaces the file in one step, and takes a lock so that no change is lost when the
// command and the server write at once. A damaged list is not written over.
func (r skillApprovalRepositoryImpl) Set(name, version string) (err error) {
	if r.path == "" {
		return errors.New("no place for the list of approved skills is set")
	}
	lock, err := os.OpenFile(r.path+".lock", os.O_RDONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	for until := time.Now().Add(lockWait); ; time.Sleep(20 * time.Millisecond) {
		ok, err := tryLock(lock)
		if err != nil {
			return err
		}
		if ok {
			break
		}
		if time.Now().After(until) {
			return errors.New("the list of approved skills is being written; try again")
		}
	}
	list, err := r.Approved()
	if err != nil {
		return err
	}
	if version == "" {
		if _, ok := list[name]; !ok {
			return fmt.Errorf("%q is not in the list of approved skills", name)
		}
		delete(list, name)
	} else {
		list[name] = version
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	next := r.path + ".new"
	if err := writeSynced(next, append(b, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(next, r.path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(r.path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
