package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// CommitterHandler serves POST /capture, on the socket the other containers reach.
type CommitterHandler struct{ commit usecase.CommitUsecase }

// NewCommitterHandler returns the handler.
func NewCommitterHandler(commit usecase.CommitUsecase) *CommitterHandler {
	return &CommitterHandler{commit}
}

// Save takes one note.
func (h *CommitterHandler) Save(w http.ResponseWriter, r *http.Request) {
	var sub entity.Submission
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&sub) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	id, err := h.commit.Save(r.Context(), sub)
	switch {
	case errors.Is(err, errorlist.ErrRefused):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case err != nil:
		log.Print(err)
		http.Error(w, "could not save", http.StatusInternalServerError)
	default:
		fmt.Fprint(w, id)
	}
}
