package usecase

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
)

// AssetPanelUsecase is how the owner gives things an asset in the dashboard, or another one. Only the owner's
// session reaches it.
type AssetPanelUsecase interface {
	// Assets are those the owner may pick from, general first.
	Assets() []string
	// Unassigned lists the pages, notes, originals and approved skills without a valid asset.
	Unassigned(ctx context.Context) ([]entity.AssetHolder, error)
	// Movable returns one of any of these and where it can go, or ErrNoSuchPage.
	Movable(ctx context.Context, path string) (entity.AssetHolder, []MoveTarget, error)
	// Assign gives the items an asset: all of them or none. It returns ErrBadAsset if there is no
	// such asset, ErrChanged if an item is not as it was shown, ErrRefused with the reason if one
	// cannot have it, and ErrNotRecorded if all but the skills were assigned.
	Assign(ctx context.Context, change entity.AssetChange) error
}

// MoveTarget is an asset to move something to. Wider means that the move shows it to an agent that
// cannot see it now, or that it is general.
type MoveTarget struct {
	Name  string `json:"name"`
	Wider bool   `json:"wider"`
}

type assetPanelUsecaseImpl struct{ c AssetPanelUsecaseConfig }

// AssetPanelUsecaseConfig wires an AssetPanelUsecase.
type AssetPanelUsecaseConfig struct {
	HivestashDBReader       repository.HivestashDBReader
	SkillApprovalRepository repository.SkillApprovalRepository
	AgentRepository         repository.AgentRepository
	CommitterClient         client.CommitterClient
}

// NewAssetPanelUsecase returns the usecase.
func NewAssetPanelUsecase(c AssetPanelUsecaseConfig) AssetPanelUsecase {
	return &assetPanelUsecaseImpl{c}
}

func (u *assetPanelUsecaseImpl) Assets() []string {
	return generalFirst(u.c.HivestashDBReader.Assets())
}

// holders returns everything that can have an asset, approved skills included.
func (u *assetPanelUsecaseImpl) holders(ctx context.Context) ([]entity.AssetHolder, error) {
	list, err := u.c.HivestashDBReader.AssetHolders()
	if err != nil {
		log.Print(err)
		return nil, errorlist.ErrKnowledgeBase
	}
	for i, h := range list {
		if h.Kind == entity.KindNote || h.Kind == entity.KindRaw {
			list[i].Document.Title = headline(h.Document.Text, h.Document.Title)
		}
	}
	skills, err := loadable(ctx, u.c.HivestashDBReader, u.c.SkillApprovalRepository)
	if err != nil {
		log.Print(err)
		return nil, errorlist.ErrKnowledgeBase
	}
	known := u.c.HivestashDBReader.Assets()
	for i, d := range skillDocuments(skills) {
		h := entity.AssetHolder{Document: d, AssetItem: entity.AssetItem{Kind: entity.KindSkill, Path: d.Path,
			Version: approvalVersion(skills[i].Version, d.Asset)}}
		if !slices.Contains(known, d.Asset) {
			if h.Document.Asset = ""; d.Asset != "" {
				h.Reason = d.Asset + " is not in the config"
			}
		}
		list = append(list, h)
	}
	return list, nil
}

// approvalVersion changes with the asset too, which is no part of a skill's own version.
func approvalVersion(version, asset string) string { return version + " " + asset }

func (u *assetPanelUsecaseImpl) Unassigned(ctx context.Context) ([]entity.AssetHolder, error) {
	list, err := u.holders(ctx)
	known := u.c.HivestashDBReader.Assets()
	return slices.DeleteFunc(list, func(h entity.AssetHolder) bool { return slices.Contains(known, h.Document.Asset) }), err
}

func (u *assetPanelUsecaseImpl) Movable(ctx context.Context, path string) (entity.AssetHolder, []MoveTarget, error) {
	list, err := u.holders(ctx)
	if err != nil {
		return entity.AssetHolder{}, nil, err
	}
	i := slices.IndexFunc(list, func(h entity.AssetHolder) bool { return h.Path == path })
	if i < 0 {
		return entity.AssetHolder{}, nil, errorlist.ErrNoSuchPage
	}
	agents, err := u.c.AgentRepository.Agents()
	if err != nil {
		log.Print(err)
		return entity.AssetHolder{}, nil, errorlist.ErrAgents
	}
	known, d := u.c.HivestashDBReader.Assets(), list[i].Document
	targets := []MoveTarget{}
	for _, a := range generalFirst(known) {
		if a != d.Asset {
			targets = append(targets, MoveTarget{a, widens(agents, known, item{asset: d.Asset, sensitive: d.Sensitive}, a)})
		}
	}
	return list[i], targets, nil
}

func (u *assetPanelUsecaseImpl) Assign(ctx context.Context, change entity.AssetChange) error {
	if !slices.Contains(u.c.HivestashDBReader.Assets(), change.Asset) {
		return errorlist.ErrBadAsset
	}
	if len(change.Items) == 0 {
		return fmt.Errorf("%w: nothing is selected", errorlist.ErrRefused)
	}
	files := entity.AssetChange{Asset: change.Asset}
	skills := map[string]entity.SkillApproval{}
	var list []entity.AssetHolder
	var approved map[string]entity.SkillApproval
	for _, item := range change.Items {
		if item.Kind != entity.KindSkill {
			files.Items = append(files.Items, item)
			continue
		}
		if list == nil {
			var err error
			if list, err = u.holders(ctx); err != nil {
				return err
			}
			if approved, err = u.c.SkillApprovalRepository.Approved(); err != nil {
				log.Print(err)
				return errorlist.ErrKnowledgeBase
			}
		}
		i := slices.IndexFunc(list, func(l entity.AssetHolder) bool { return l.AssetItem == item })
		if i < 0 {
			return errorlist.ErrChanged
		}
		name := list[i].Document.Title
		approval, ok := approved[name]
		if !ok || approvalVersion(approval.Version, approval.Asset) != item.Version {
			return errorlist.ErrChanged
		}
		approval.Asset = change.Asset
		skills[name] = approval
	}
	if len(files.Items) > 0 {
		if err := u.c.CommitterClient.Assign(ctx, files); err != nil {
			return err
		}
	}
	// The approvals are no part of the commit. If one fails its skill stays on the list.
	for name, approval := range skills {
		if err := u.c.SkillApprovalRepository.Set(name, approval); err != nil {
			log.Print(err)
			return errorlist.ErrNotRecorded
		}
	}
	return nil
}
