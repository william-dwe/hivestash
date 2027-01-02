package adminpanel

import (
	"errors"
	"net/http"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// AssetHandler lists the assets and gives things one.
type AssetHandler struct{ assets usecase.AssetPanelUsecase }

// NewAssetHandler returns the handler.
func NewAssetHandler(assets usecase.AssetPanelUsecase) *AssetHandler { return &AssetHandler{assets} }

// Assets lists the assets of the config.
func (h *AssetHandler) Assets(w http.ResponseWriter, _ *http.Request) {
	reply(w, map[string][]string{"assets": append([]string{}, h.assets.Assets()...)})
}

type unassignedView struct {
	entity.AssetItem
	ID        string `json:"id"`
	Title     string `json:"title"`
	Sensitive bool   `json:"sensitive"`
	Reason    string `json:"reason,omitempty"`
	Blocked   bool   `json:"blocked"` // it has to be repaired first
}

// Unassigned lists what has no valid asset.
func (h *AssetHandler) Unassigned(w http.ResponseWriter, r *http.Request) {
	list, err := h.assets.Unassigned(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	out := []unassignedView{}
	for _, u := range list {
		out = append(out, unassignedView{AssetItem: u.AssetItem, ID: u.Document.ID, Title: u.Document.Title,
			Sensitive: u.Document.Sensitive, Reason: u.Reason, Blocked: u.Blocked})
	}
	reply(w, out)
}

// Movable says what the page view needs to move one item to another asset.
func (h *AssetHandler) Movable(w http.ResponseWriter, r *http.Request) {
	item, targets, err := h.assets.Movable(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, struct {
		entity.AssetItem
		Blocked bool                 `json:"blocked"`
		Reason  string               `json:"reason,omitempty"`
		Assets  []usecase.MoveTarget `json:"assets"`
	}{item.AssetItem, item.Blocked, item.Reason, targets})
}

// Assign gives the selected items an asset. Why one cannot have it is for the owner to read.
func (h *AssetHandler) Assign(w http.ResponseWriter, r *http.Request) {
	var in entity.AssetChange
	if !inputUpTo(w, r, &in, 2<<20) {
		return
	}
	err := h.assets.Assign(r.Context(), in)
	if why, ok := strings.CutPrefix(errorText(err), errorlist.ErrRefused.Error()+": "); ok && errors.Is(err, errorlist.ErrRefused) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusUnprocessableEntity)
		reply(w, map[string]string{"error": why})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, struct{}{})
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
