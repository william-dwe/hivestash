package usecase

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/secrets"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// The most a proposal may say beside its files.
const (
	maxListed = 20
	maxEntry  = 100
)

// SkillProposalInput is what an agent says about the skill it proposes.
type SkillProposalInput struct {
	Name             string
	Files            []entity.SkillFile
	Source           string
	WorksWith, Needs []string
	Sensitivity      string
	Asset            string // may be empty if the agent holds exactly one
}

// SkillProposalUsecase takes a skill from an agent. It only ever waits for the owner.
type SkillProposalUsecase interface {
	Propose(agent entity.Agent, in SkillProposalInput) error
}

type skillProposalUsecaseImpl struct {
	proposals repository.SkillProposalRepository
	assets    AssetList
}

// NewSkillProposalUsecase returns the usecase.
func NewSkillProposalUsecase(proposals repository.SkillProposalRepository, assets AssetList) SkillProposalUsecase {
	return &skillProposalUsecaseImpl{proposals, assets}
}

// Propose needs read and write. Its answer says nothing about the skills there already are,
// some of which this agent may not see.
func (u *skillProposalUsecaseImpl) Propose(agent entity.Agent, in SkillProposalInput) error {
	known := u.assets.Assets()
	if err := errors.Join(mayRead(agent, known), maySave(agent, known)); errors.Is(err, errorlist.ErrNoAsset) {
		return errorlist.ErrNoAsset
	} else if err != nil {
		return errorlist.ErrCannotPropose
	}
	asset, err := assetFor(agent, known, in.Asset)
	if err != nil {
		return err
	}
	refused := func(format string, a ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{errorlist.ErrRefused}, a...)...)
	}
	if strings.TrimSpace(in.Source) == "" || len(in.Source) > maxSource {
		return refused("source must be 1 to %d bytes", maxSource)
	}
	for field, list := range map[string][]string{"works_with": in.WorksWith, "needs": in.Needs} {
		if len(list) > maxListed {
			return refused("%s has at most %d entries", field, maxListed)
		}
		for _, v := range list {
			if v == "" || len(v) > maxEntry || strings.ContainsFunc(v, unicode.IsControl) {
				return refused("each entry of %s is one line of 1 to %d bytes", field, maxEntry)
			}
		}
	}
	if in.Sensitivity != "" && in.Sensitivity != "normal" && in.Sensitivity != "sensitive" {
		return refused("sensitivity is normal or sensitive")
	}
	if !vault.SkillName(in.Name) {
		return refused("a name is lowercase letters, digits and single hyphens, at most 64")
	}
	if _, err := vault.ProposedSkill(in.Name, in.Files); err != nil {
		return refused("%s", err)
	}
	beside := strings.Join(append(append([]string{in.Source, in.Name}, in.WorksWith...), in.Needs...), "\n")
	if err := scanSkill(in.Files, beside); err != nil {
		return err
	}
	err = u.proposals.Put(entity.SkillProposal{Name: in.Name, Files: in.Files, Source: in.Source, Author: agent.Author(),
		WorksWith: in.WorksWith, Needs: in.Needs, Sensitivity: in.Sensitivity, Asset: asset, Proposed: time.Now().UTC()})
	// Any other failure may name a path of the server, which is not the agent's to know.
	if err != nil && !errors.Is(err, errorlist.ErrRefused) {
		log.Print(err)
		return errorlist.ErrNotStored
	}
	return err
}

// scanSkill refuses secrets in any file, in a path or in what is said beside them. The
// message carries nothing of what was found.
func scanSkill(files []entity.SkillFile, beside string) error {
	found := secrets.Scan([]byte(beside))
	where := "the details beside the files"
	for i, f := range files {
		if len(found) > 0 {
			break
		}
		if found = secrets.Scan([]byte(f.Path)); len(found) > 0 {
			where = fmt.Sprintf("the path of file %d", i+1)
		} else if found = secrets.Scan([]byte(f.Text)); len(found) > 0 {
			where = fmt.Sprintf("file %d", i+1)
		}
	}
	if len(found) > 0 {
		return fmt.Errorf("%w: %s looks like it holds a password or key (%s)", errorlist.ErrRefused, where, strings.Join(found, "; "))
	}
	return nil
}
