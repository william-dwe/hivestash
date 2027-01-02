package entity

import "slices"

// Document is a wiki page, a note or a skill.
type Document struct {
	Path, ID, Title, Type, Domain, Status, Verification string
	Labels, Aliases                                     []string
	Inbox, Sensitive                                    bool
	// Unreadable marks a file in wiki/ whose settings cannot be trusted, so its names may be unknown.
	// It is always sensitive.
	Unreadable bool
	// NamesUnclear marks any page whose id, title and aliases may not be all it is known by.
	NamesUnclear bool
	// Asset is the one asset the document belongs to. It is empty, and only the owner sees the
	// document, if that is missing or in doubt.
	Asset string
	// Relations are the pages a wiki page names in its relations.
	Relations []string
	Text      string // the whole file
	// Where a note came from; wiki pages and skills leave these empty.
	Source, Author, Date string
	// Version identifies the exact text; set where the owner reads one document.
	Version string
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
