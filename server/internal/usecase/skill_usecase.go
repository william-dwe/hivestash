package usecase

import (
	"context"
	"log"
	"slices"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// Skills returns the approved skills this agent may know about.
func (u *knowledgeUsecaseImpl) Skills(ctx context.Context, agent entity.Agent) ([]entity.Skill, error) {
	if !agent.CanRead() {
		return nil, errorlist.ErrCannotRead
	}
	skills, err := u.knowledge.CommittedSkills(ctx)
	if err != nil {
		log.Print(err)
		return nil, errorlist.ErrKnowledgeBase
	}
	// Being committed is not enough: agents that may commit exist. The owner's list decides.
	approved := map[string]string{}
	if u.approvals != nil {
		if approved, err = u.approvals.Approved(); err != nil {
			log.Print(err) // and the list is empty
		}
	}
	skills = slices.DeleteFunc(skills, func(s entity.Skill) bool {
		return approved[s.Name] != s.Version || s.Sensitive && !agent.CanSeeSensitive()
	})
	return skills, nil
}

// Skill returns one of them by name. A hidden one and a missing one look the same.
func (u *knowledgeUsecaseImpl) Skill(ctx context.Context, agent entity.Agent, name string) (entity.Skill, error) {
	skills, err := u.Skills(ctx, agent)
	if err != nil {
		return entity.Skill{}, err
	}
	i := slices.IndexFunc(skills, func(s entity.Skill) bool { return s.Name == name })
	if i < 0 {
		return entity.Skill{}, errorlist.ErrNoSuchSkill
	}
	return skills[i], nil
}
