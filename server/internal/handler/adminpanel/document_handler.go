package adminpanel

import (
	"net/http"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// DocumentHandler lists and shows documents.
type DocumentHandler struct{ panel usecase.AdminPanelUsecase }

// NewDocumentHandler returns the handler.
func NewDocumentHandler(panel usecase.AdminPanelUsecase) *DocumentHandler {
	return &DocumentHandler{panel}
}

type documentView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Domain    string `json:"domain"`
	Path      string `json:"path"`
	Verified  string `json:"verification"`
	Sensitive bool   `json:"sensitive"`
	Inbox     bool   `json:"inbox"`
	Snippet   string `json:"snippet,omitempty"`
	Text      string `json:"text,omitempty"`
}

func view(d entity.Document) documentView {
	return documentView{ID: d.ID, Title: d.Title, Type: d.Type, Domain: d.Domain, Path: d.Path,
		Verified: d.Verification, Sensitive: d.Sensitive, Inbox: d.Inbox}
}

// Pages lists or searches.
func (h *DocumentHandler) Pages(w http.ResponseWriter, r *http.Request) {
	hits, err := h.panel.Pages(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		fail(w, err)
		return
	}
	out := []documentView{}
	for _, hit := range hits {
		v := view(hit.Document)
		v.Snippet = hit.Snippet
		out = append(out, v)
	}
	reply(w, out)
}

// Skills lists the skills.
func (h *DocumentHandler) Skills(w http.ResponseWriter, _ *http.Request) {
	skills, err := h.panel.Skills()
	if err != nil {
		fail(w, err)
		return
	}
	out := []documentView{}
	for _, d := range skills {
		out = append(out, view(d))
	}
	reply(w, out)
}

// Page returns one document in full.
func (h *DocumentHandler) Page(w http.ResponseWriter, r *http.Request) {
	d, err := h.panel.Page(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, err)
		return
	}
	v := view(d)
	v.Text = d.Text
	reply(w, v)
}
