// Package socket serves what arrives on the committer's Unix socket.
package socket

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

// CommitHandler serves what asks for a commit, on the socket the other containers reach.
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

// Verify records the owner's verdict on a page.
func (h *CommitHandler) Verify(w http.ResponseWriter, r *http.Request) {
	var in entity.Verdict
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	err := h.commit.Verify(r.Context(), in.Path, in.Version, in.Verified)
	switch {
	case errors.Is(err, errorlist.ErrChanged):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, errorlist.ErrNoSuchPage):
		http.Error(w, err.Error(), http.StatusNotFound)
	case err != nil:
		log.Print(err)
		http.Error(w, "could not save", http.StatusInternalServerError)
	}
}
