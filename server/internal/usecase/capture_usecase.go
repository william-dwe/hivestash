package usecase

import (
	"context"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// CaptureInput is what an agent says about its note.
type CaptureInput struct {
	Text, Source, Sensitivity, RequestKey string
}

// CaptureUsecase takes a note from an agent and passes it to the committer.
type CaptureUsecase interface {
	Capture(ctx context.Context, agent entity.Agent, in CaptureInput) (string, error)
}

type captureUsecaseImpl struct {
	committer client.CommitterClient
}

// NewCaptureUsecase sends notes to committer.
func NewCaptureUsecase(committer client.CommitterClient) CaptureUsecase {
	return &captureUsecaseImpl{committer}
}

func (u *captureUsecaseImpl) Capture(ctx context.Context, agent entity.Agent, in CaptureInput) (string, error) {
	if !agent.CanSave() {
		return "", errorlist.ErrCannotSave
	}
	// Anything but "normal", missing included, is sensitive.
	return u.committer.Save(ctx, entity.Submission{Text: in.Text, Source: in.Source, Author: agent.Author(),
		Sensitive: in.Sensitivity != "normal", RequestKey: in.RequestKey})
}
