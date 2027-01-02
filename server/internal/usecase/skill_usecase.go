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
	if err := mayRead(agent, u.knowledge.Assets()); err != nil {
		return nil, err
	}
	skills, err := u.knowledge.CommittedSkills(ctx)
	if err != nil {
		log.Print(err)
		return nil, errorlist.ErrKnowledgeBase
	}
	// Being committed is not enough: agents that may commit exist. The owner's list decides.
	approved := map[string]entity.SkillApproval{}
	if u.approvals != nil {
		if approved, err = u.approvals.Approved(); err != nil {
			log.Print(err) // and the list is empty
		}
	}
	skills = approvedOnly(skills, approved)
	known := u.knowledge.Assets()
	return slices.DeleteFunc(skills, func(s entity.Skill) bool {
		return !maySee(agent, known, item{asset: s.Asset, sensitive: s.Sensitive})
	}), nil
}

// approvedOnly keeps the committed skills whose exact version the owner approved, each with
// the sensitivity and the asset the owner chose.
func approvedOnly(committed []entity.Skill, approved map[string]entity.SkillApproval) []entity.Skill {
	var out []entity.Skill
	for _, s := range committed {
		a, ok := approved[s.Name]
		if !ok || a.Version != s.Version {
			continue
		}
		if a.Sensitive != nil {
			s.Sensitive = *a.Sensitive
		}
		s.Asset = a.Asset
		out = append(out, s)
	}
	return out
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
