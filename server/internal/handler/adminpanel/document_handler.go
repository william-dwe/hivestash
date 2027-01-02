package adminpanel

import (
	"net/http"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// DocumentHandler lists, shows and verifies documents.
type DocumentHandler struct{ panel usecase.AdminPanelUsecase }

// NewDocumentHandler returns the handler.
func NewDocumentHandler(panel usecase.AdminPanelUsecase) *DocumentHandler {
	return &DocumentHandler{panel}
}

type documentView struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Aliases   []string `json:"aliases,omitempty"`
	Type      string   `json:"type"`
	Domain    string   `json:"domain"`
	Path      string   `json:"path"`
	Verified  string   `json:"verification"`
	Sensitive bool     `json:"sensitive"`
	Asset     string   `json:"asset,omitempty"` // empty if it has no valid one
	Inbox     bool     `json:"inbox"`
	Snippet   string   `json:"snippet,omitempty"`
	Text      string   `json:"text,omitempty"`
	Source    string   `json:"source,omitempty"`
	Author    string   `json:"author,omitempty"`
	Date      string   `json:"date,omitempty"`
	Version   string   `json:"version,omitempty"`
}

func view(d entity.Document) documentView {
	return documentView{ID: d.ID, Title: d.Title, Aliases: d.Aliases, Type: d.Type, Domain: d.Domain, Path: d.Path,
		Verified: d.Verification, Sensitive: d.Sensitive, Asset: d.Asset, Inbox: d.Inbox,
		Source: d.Source, Author: d.Author, Date: d.Date}
}

// Pages lists or searches.
func (h *DocumentHandler) Pages(w http.ResponseWriter, r *http.Request) {
	hits, err := h.panel.Pages(r.Context(), r.URL.Query().Get("kind"), r.URL.Query().Get("q"))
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

// Page returns one document in full.
func (h *DocumentHandler) Page(w http.ResponseWriter, r *http.Request) {
	d, err := h.panel.Page(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, err)
		return
	}
	v := view(d)
	v.Text, v.Version = d.Text, d.Version
	reply(w, v)
}

// Verify records the owner's verdict on the version of a page they read.
func (h *DocumentHandler) Verify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID, Version string
		Verified    bool
	}
	if !input(w, r, &in) {
		return
	}
	if err := h.panel.Verify(r.Context(), in.ID, in.Version, in.Verified); err != nil {
		fail(w, err)
		return
	}
	reply(w, struct{}{})
}
