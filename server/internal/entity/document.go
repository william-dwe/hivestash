package entity

import "slices"

// Document is a wiki page or an unprocessed inbox item, as search and read see it.
type Document struct {
	Path, ID, Title, Type, Domain, Status, Verification string
	Labels, Aliases                                     []string
	Inbox, Sensitive                                    bool
	Text                                                string // the whole file
}

// Hit is a search result.
type Hit struct {
	Document Document
	Snippet  string
}

// Filter narrows a search. Empty fields match anything.
type Filter struct {
	Domain, Type, Status, Verification string
	Labels                             []string // all of these
}

// Matches reports whether the document passes the filter.
func (f Filter) Matches(d Document) bool {
	return (f.Domain == "" || d.Domain == f.Domain) && (f.Type == "" || d.Type == f.Type) &&
		(f.Status == "" || d.Status == f.Status) && (f.Verification == "" || d.Verification == f.Verification) &&
		!slices.ContainsFunc(f.Labels, func(l string) bool { return !slices.Contains(d.Labels, l) })
}

// Page is a document, or part of one, as it is read.
type Page struct {
	Path, Version, Text string
	Inbox               bool
}
