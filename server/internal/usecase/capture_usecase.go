package usecase

import (
	"context"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
)

// CaptureInput is what an agent says about its note.
type CaptureInput struct {
	Text, Source, Sensitivity, RequestKey string
}

// CaptureUsecase takes a note from an agent and passes it to the committer.
type CaptureUsecase interface {
	Capture(ctx context.Context, c entity.Caller, in CaptureInput) (string, error)
}

type captureUsecaseImpl struct {
	committer repository.CommitterRepository
}

// NewCaptureUsecase sends notes to committer.
func NewCaptureUsecase(committer repository.CommitterRepository) CaptureUsecase {
	return &captureUsecaseImpl{committer}
}

func (u *captureUsecaseImpl) Capture(ctx context.Context, c entity.Caller, in CaptureInput) (string, error) {
	if !c.CanSave() {
		return "", errorlist.ErrCannotSave
	}
	// Anything but "normal", missing included, is sensitive.
	return u.committer.Save(ctx, entity.Note{Text: in.Text, Source: in.Source, Author: c.Author(),
		Sensitive: in.Sensitivity != "normal", RequestKey: in.RequestKey})
}
