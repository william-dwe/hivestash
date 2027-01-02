package usecase

import (
	"context"
	"slices"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
)

// SkillApprovalUsecase is how the owner, and only the owner, approves skills. No agent tool
// reaches it. The command uses it now, and the dashboard is to use it too.
type SkillApprovalUsecase interface {
	// Review returns a committed skill, for the owner to read all of it.
	Review(ctx context.Context, name string) (entity.Skill, error)
	// Approve approves the version the owner read, or returns ErrSkillChanged if that is no
	// longer what is committed.
	Approve(ctx context.Context, name, version string) error
	Withdraw(name string) error
}

type skillApprovalUsecaseImpl struct {
	knowledge repository.HivestashDBReader
	approvals repository.SkillApprovalRepository
}

// NewSkillApprovalUsecase returns the usecase.
func NewSkillApprovalUsecase(knowledge repository.HivestashDBReader, approvals repository.SkillApprovalRepository) SkillApprovalUsecase {
	return &skillApprovalUsecaseImpl{knowledge, approvals}
}

func (u *skillApprovalUsecaseImpl) Review(ctx context.Context, name string) (entity.Skill, error) {
	skills, err := u.knowledge.CommittedSkills(ctx)
	if err != nil {
		return entity.Skill{}, err
	}
	i := slices.IndexFunc(skills, func(s entity.Skill) bool { return s.Name == name })
	if i < 0 {
		return entity.Skill{}, errorlist.ErrNoSuchSkill
	}
	return skills[i], nil
}

func (u *skillApprovalUsecaseImpl) Approve(ctx context.Context, name, version string) error {
	s, err := u.Review(ctx, name)
	if err != nil {
		return err
	}
	if s.Version != version {
		return errorlist.ErrSkillChanged
	}
	return u.approvals.Set(name, version)
}

func (u *skillApprovalUsecaseImpl) Withdraw(name string) error { return u.approvals.Set(name, "") }
