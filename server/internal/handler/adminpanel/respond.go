// Package adminpanel is the JSON API the owner's web app uses.
package adminpanel

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, errorlist.ErrWrongPassword), errors.Is(err, errorlist.ErrNotSignedIn):
		status = http.StatusUnauthorized
	case errors.Is(err, errorlist.ErrLocked):
		status = http.StatusTooManyRequests
	case errors.Is(err, errorlist.ErrRefused):
		status = http.StatusUnprocessableEntity
	case errors.Is(err, errorlist.ErrBadKey), errors.Is(err, errorlist.ErrBadAsset):
		status = http.StatusBadRequest
	case errors.Is(err, errorlist.ErrNoSuchPage), errors.Is(err, errorlist.ErrNoSuchSkill):
		status = http.StatusNotFound
	case errors.Is(err, errorlist.ErrChanged), errors.Is(err, errorlist.ErrSkillChanged):
		status = http.StatusConflict
	case errors.Is(err, errorlist.ErrUncommitted):
		status = http.StatusLocked
	// A decision that got half way. The web app tells the two apart by what was asked.
	case errors.Is(err, errorlist.ErrNotRecorded), errors.Is(err, errorlist.ErrNotDeleted):
		status = http.StatusBadGateway
	}
	http.Error(w, http.StatusText(status), status)
}

func input(w http.ResponseWriter, r *http.Request, v any) bool { return inputUpTo(w, r, v, 4<<10) }

func inputUpTo(w http.ResponseWriter, r *http.Request, v any, most int64) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(v) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}
