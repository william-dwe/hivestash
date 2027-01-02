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

// AssetPanelUsecase is how the owner sorts what has no asset, in the dashboard. Only the owner's
// session reaches it.
type AssetPanelUsecase interface {
	// Assets are those the owner may pick from, general first.
	Assets() []string
	// Unassigned lists the pages, notes, originals and approved skills without a valid asset.
	Unassigned(ctx context.Context) ([]entity.Unassigned, error)
	// Assign gives the items an asset: all of them or none. It returns ErrBadAsset if there is no
	// such asset, ErrChanged if an item is not as it was shown, ErrRefused with the reason if one
	// cannot have it, and ErrNotRecorded if all but the skills were assigned.
	Assign(ctx context.Context, change entity.AssetChange) error
}

type assetPanelUsecaseImpl struct{ c AssetPanelUsecaseConfig }

// AssetPanelUsecaseConfig wires an AssetPanelUsecase.
type AssetPanelUsecaseConfig struct {
	HivestashDBReader       repository.HivestashDBReader
	SkillApprovalRepository repository.SkillApprovalRepository
	CommitterClient         client.CommitterClient
}

// NewAssetPanelUsecase returns the usecase.
func NewAssetPanelUsecase(c AssetPanelUsecaseConfig) AssetPanelUsecase {
	return &assetPanelUsecaseImpl{c}
}

func (u *assetPanelUsecaseImpl) Assets() []string {
	return generalFirst(u.c.HivestashDBReader.Assets())
}

func (u *assetPanelUsecaseImpl) Unassigned(ctx context.Context) ([]entity.Unassigned, error) {
	list, err := u.c.HivestashDBReader.Unassigned()
	if err != nil {
		log.Print(err)
		return nil, errorlist.ErrKnowledgeBase
	}
	for i, item := range list {
		if item.Kind == entity.KindNote || item.Kind == entity.KindRaw {
			list[i].Document.Title = headline(item.Document.Text, item.Document.Title)
		}
	}
	skills, err := loadable(ctx, u.c.HivestashDBReader, u.c.SkillApprovalRepository)
	if err != nil {
		log.Print(err)
		return nil, errorlist.ErrKnowledgeBase
	}
	known := u.c.HivestashDBReader.Assets()
	for i, d := range skillDocuments(skills) {
		if slices.Contains(known, d.Asset) {
			continue
		}
		s := entity.Unassigned{AssetItem: entity.AssetItem{Kind: entity.KindSkill, Path: d.Path, Version: skills[i].Version}, Document: d}
		if d.Asset != "" {
			s.Reason = d.Asset + " is not in the config"
		}
		list = append(list, s)
	}
	return list, nil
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
	var list []entity.Unassigned
	var approved map[string]entity.SkillApproval
	for _, item := range change.Items {
		if item.Kind != entity.KindSkill {
			files.Items = append(files.Items, item)
			continue
		}
		if list == nil {
			var err error
			if list, err = u.Unassigned(ctx); err != nil {
				return err
			}
			if approved, err = u.c.SkillApprovalRepository.Approved(); err != nil {
				log.Print(err)
				return errorlist.ErrKnowledgeBase
			}
		}
		i := slices.IndexFunc(list, func(l entity.Unassigned) bool { return l.AssetItem == item })
		if i < 0 {
			return errorlist.ErrChanged
		}
		name := list[i].Document.Title
		approval, ok := approved[name]
		if !ok || approval.Version != item.Version {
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
