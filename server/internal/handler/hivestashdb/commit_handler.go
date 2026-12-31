// Package hivestashdb serves the requests that change hivestash-db. The committer process runs it.
package hivestashdb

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

// CommitHandler serves POST /capture, on the socket the other containers reach.
type CommitHandler struct{ commit usecase.CommitUsecase }

// NewCommitHandler returns the handler.
func NewCommitHandler(commit usecase.CommitUsecase) *CommitHandler {
	return &CommitHandler{commit}
}

// Save takes one note.
func (h *CommitHandler) Save(w http.ResponseWriter, r *http.Request) {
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
