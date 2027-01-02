package adminpanel

import (
	"net/http"

	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// SkillHandler lists skills and takes the owner's decisions.
type SkillHandler struct{ skills usecase.SkillPanelUsecase }

// NewSkillHandler returns the handler.
func NewSkillHandler(skills usecase.SkillPanelUsecase) *SkillHandler { return &SkillHandler{skills} }

// Skills lists what waits and what agents can load.
func (h *SkillHandler) Skills(w http.ResponseWriter, r *http.Request) {
	list, err := h.skills.List(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, list)
}

// Review returns everything about one that waits.
func (h *SkillHandler) Review(w http.ResponseWriter, r *http.Request) {
	review, err := h.skills.Review(r.Context(), r.URL.Query().Get("id"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, review)
}

type decision struct {
	ID, Token, Name, Asset string
	Sensitive              bool
}

func (h *SkillHandler) decide(w http.ResponseWriter, r *http.Request, do func(decision) error) {
	var in decision
	if !input(w, r, &in) {
		return
	}
	if err := do(in); err != nil {
		fail(w, err)
		return
	}
	reply(w, struct{}{})
}

// Approve approves what the owner was shown.
func (h *SkillHandler) Approve(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, func(d decision) error { return h.skills.Approve(r.Context(), d.ID, d.Token, d.Asset, d.Sensitive) })
}

// Reject drops a proposal.
func (h *SkillHandler) Reject(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, func(d decision) error { return h.skills.Reject(r.Context(), d.ID, d.Token) })
}

// Remove withdraws and deletes a skill.
func (h *SkillHandler) Remove(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, func(d decision) error { return h.skills.Remove(r.Context(), d.Name) })
}
