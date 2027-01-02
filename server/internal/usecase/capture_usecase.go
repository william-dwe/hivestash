package usecase

import (
	"context"
	"errors"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// CaptureInput is what an agent says about its note.
type CaptureInput struct {
	Text, Source, Sensitivity, RequestKey string
	Asset                                 string // may be empty if the agent holds exactly one
}

// CaptureUsecase takes a note from an agent and passes it to the committer.
type CaptureUsecase interface {
	Capture(ctx context.Context, agent entity.Agent, in CaptureInput) (string, error)
}

type captureUsecaseImpl struct {
	committer client.CommitterClient
	alerts    client.AlertClient
	assets    AssetList
}

// NewCaptureUsecase sends notes to committer. The committer has no network, so failures
// to save are reported to the owner from here.
func NewCaptureUsecase(committer client.CommitterClient, alerts client.AlertClient, assets AssetList) CaptureUsecase {
	return &captureUsecaseImpl{committer, alerts, assets}
}

func (u *captureUsecaseImpl) Capture(ctx context.Context, agent entity.Agent, in CaptureInput) (string, error) {
	known := u.assets.Assets()
	if err := maySave(agent, known); err != nil {
		return "", err
	}
	asset, err := assetFor(agent, known, in.Asset)
	if err != nil {
		return "", err
	}
	// Anything but "normal", missing included, is sensitive.
	id, err := u.committer.Save(ctx, entity.Submission{Text: in.Text, Source: in.Source, Author: agent.Author(),
		Sensitive: in.Sensitivity != "normal", RequestKey: in.RequestKey, Asset: asset})
	// A refused note is the agent's to fix. The message carries nothing from the note.
	if errors.Is(err, errorlist.ErrNoCommitter) || errors.Is(err, errorlist.ErrCommitFailed) {
		u.alerts.Alert("a captured note was not saved: " + err.Error())
	}
	return id, err
}
