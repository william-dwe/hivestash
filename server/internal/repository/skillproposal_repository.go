package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// MaxProposals is how many proposals may wait for the owner.
const MaxProposals = 20

// SkillProposalRepository keeps the skills that wait for the owner, outside the hivestash-db:
// nothing that reads the database can serve or find one, and nobody who writes there can
// change one. One author has one waiting proposal per name.
type SkillProposalRepository interface {
	// Put adds a proposal or replaces the author's earlier one of the same name.
	Put(p entity.SkillProposal) error
	All() ([]StoredProposal, error)
	// Get returns ErrNoSuchSkill if there is none.
	Get(id string) (StoredProposal, error)
	// Delete removes the proposal, unless it was replaced since it was read.
	Delete(p StoredProposal) error
}

// StoredProposal is a proposal as it was read. Stamp differs if anything in it does.
type StoredProposal struct {
	ID, Stamp string
	entity.SkillProposal
}

type skillProposalRepositoryImpl struct{ dir string }

// NewSkillProposalRepository keeps proposals in dir. An empty dir keeps none.
func NewSkillProposalRepository(dir string) SkillProposalRepository {
	return skillProposalRepositoryImpl{dir}
}

var proposalIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (r skillProposalRepositoryImpl) file(id string) string { return filepath.Join(r.dir, id+".json") }

func (r skillProposalRepositoryImpl) lock() (func(), error) {
	if r.dir == "" {
		return nil, errors.New("no place for skill proposals is set")
	}
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return nil, err
	}
	return lockFile(filepath.Join(r.dir, "lock"))
}

func (r skillProposalRepositoryImpl) Put(p entity.SkillProposal) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	unlock, err := r.lock()
	if err != nil {
		return err
	}
	defer unlock()
	path := r.file(digest([]byte(p.Name + "\x00" + p.Author))[:32])
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		all, err := r.All()
		if err != nil {
			return err
		}
		if len(all) >= MaxProposals {
			return fmt.Errorf("%w: %d skill proposals are waiting already; the owner has to decide on them first",
				errorlist.ErrRefused, len(all))
		}
	}
	return replaceFile(path, b)
}

func (r skillProposalRepositoryImpl) Get(id string) (StoredProposal, error) {
	p := StoredProposal{ID: id}
	if r.dir == "" || !proposalIDRe.MatchString(id) {
		return p, errorlist.ErrNoSuchSkill
	}
	b, err := os.ReadFile(r.file(id))
	if errors.Is(err, fs.ErrNotExist) {
		return p, errorlist.ErrNoSuchSkill
	}
	if err != nil {
		return p, err
	}
	p.Stamp = digest(b)
	return p, json.Unmarshal(b, &p.SkillProposal)
}

// All leaves out, and logs, a proposal that cannot be read.
func (r skillProposalRepositoryImpl) All() ([]StoredProposal, error) {
	if r.dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(r.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []StoredProposal
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		p, err := r.Get(id)
		if err != nil {
			log.Printf("skill proposal %q left out: %v", e.Name(), err)
			continue
		}
		all = append(all, p)
	}
	return all, nil
}

func (r skillProposalRepositoryImpl) Delete(p StoredProposal) error {
	unlock, err := r.lock()
	if err != nil {
		return err
	}
	defer unlock()
	now, err := r.Get(p.ID)
	if errors.Is(err, errorlist.ErrNoSuchSkill) || err == nil && now.Stamp != p.Stamp {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Remove(r.file(p.ID))
}
