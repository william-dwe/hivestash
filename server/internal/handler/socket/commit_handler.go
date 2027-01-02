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
	limit, err := h.commit.NoteLimit()
	if err != nil {
		log.Print(err)
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	var sub entity.Submission
	err = json.NewDecoder(http.MaxBytesReader(w, r.Body, entity.RequestBytes(limit))).Decode(&sub)
	if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
		http.Error(w, fmt.Sprintf("%v: the request is too large; a note holds at most %d bytes", errorlist.ErrRefused, limit),
			http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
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

// Assign gives pages, notes and originals an asset.
func (h *CommitHandler) Assign(w http.ResponseWriter, r *http.Request) {
	var in entity.AssetChange
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	err := h.commit.Assign(r.Context(), in)
	switch {
	case errors.Is(err, errorlist.ErrChanged):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, errorlist.ErrRefused):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case err != nil:
		log.Print(err)
		http.Error(w, "could not save", http.StatusInternalServerError)
	}
}

// Skill commits or deletes a skill.
func (h *CommitHandler) Skill(w http.ResponseWriter, r *http.Request) {
	var in entity.SkillChange
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, entity.RequestBytes(entity.MaxSkillBytes))).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	err := h.commit.Skill(r.Context(), in)
	switch {
	case errors.Is(err, errorlist.ErrUncommitted):
		log.Print(err)
		http.Error(w, err.Error(), http.StatusLocked)
	case errors.Is(err, errorlist.ErrChanged):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, errorlist.ErrRefused):
		log.Print(err)
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case err != nil:
		log.Print(err)
		http.Error(w, "could not save", http.StatusInternalServerError)
	}
}
