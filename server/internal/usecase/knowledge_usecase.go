package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
)

var linkRe = regexp.MustCompile(`\[\[([^\]|#]+)([^\]]*)\]\]`)

// KnowledgeUsecase is what an agent may learn from the knowledge base.
type KnowledgeUsecase interface {
	Rules(agent entity.Agent) (string, error)
	Search(ctx context.Context, agent entity.Agent, query string, f entity.Filter) ([]entity.Hit, error)
	// Read finds a page by id, path or title, optionally one section of it.
	Read(agent entity.Agent, page, section string) (entity.Page, error)
}

type knowledgeUsecaseImpl struct {
	knowledge repository.KnowledgeDBReader
	search    repository.SearchIndexRepository
	rules     string
}

// KnowledgeUsecaseConfig wires a KnowledgeUsecase.
type KnowledgeUsecaseConfig struct {
	KnowledgeDBReader     repository.KnowledgeDBReader
	SearchIndexRepository repository.SearchIndexRepository
	Rules                 string // the generic rules every hivestash-db starts with
}

// NewKnowledgeUsecase returns the usecase.
func NewKnowledgeUsecase(c KnowledgeUsecaseConfig) KnowledgeUsecase {
	return &knowledgeUsecaseImpl{c.KnowledgeDBReader, c.SearchIndexRepository, c.Rules}
}

// visible returns the docs this agent may know about, with links to hidden ones removed.
func (u *knowledgeUsecaseImpl) visible(agent entity.Agent) ([]entity.Document, error) {
	all, err := u.knowledge.Docs()
	if err != nil {
		return nil, errorlist.ErrKnowledgeBase
	}
	if agent.CanSeeSensitive() {
		return all, nil
	}
	hidden := map[string]bool{}
	var out []entity.Document
	for _, d := range all {
		if !d.Sensitive {
			out = append(out, d)
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(d.Path), ".md")
		for _, n := range append([]string{d.ID, d.Title, stem}, d.Aliases...) {
			hidden[strings.ToLower(n)] = true
		}
	}
	for i := range out {
		out[i].Text = redact(out[i], hidden)
	}
	return out, nil
}

func redact(d entity.Document, hidden map[string]bool) string {
	text := linkRe.ReplaceAllStringFunc(d.Text, func(l string) string {
		if hidden[strings.ToLower(strings.TrimSpace(linkRe.FindStringSubmatch(l)[1]))] {
			return "[[hidden]]"
		}
		return l
	})
	// Frontmatter relations name pages without brackets.
	head, body, ok := strings.Cut(text, "\n---\n")
	if !ok || d.Inbox {
		return text
	}
	if _, rel, found := strings.Cut(head, "\nrelations:"); found {
		clean := rel
		for n := range hidden {
			if n != "" {
				clean = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(n)).ReplaceAllString(clean, "hidden")
			}
		}
		head = strings.Replace(head, rel, clean, 1)
	}
	return head + "\n---\n" + body
}

func (u *knowledgeUsecaseImpl) Rules(agent entity.Agent) (string, error) {
	if !agent.CanRead() {
		return "", errorlist.ErrCannotRead
	}
	own, err := u.knowledge.OwnRules()
	if err != nil {
		return "", errorlist.ErrKnowledgeBase
	}
	if own == "" || own == u.rules {
		return u.rules, nil
	}
	return u.rules + "\n# The owner's additions and overrides\n\n" + own, nil
}

func (u *knowledgeUsecaseImpl) Search(ctx context.Context, agent entity.Agent, query string, f entity.Filter) ([]entity.Hit, error) {
	if !agent.CanRead() {
		return nil, errorlist.ErrCannotRead
	}
	if len(strings.Fields(query)) == 0 {
		return nil, errorlist.ErrEmptyQuery
	}
	docs, err := u.visible(agent)
	if err != nil {
		return nil, err
	}
	docs = slices.DeleteFunc(docs, func(d entity.Document) bool { return !f.Matches(d) })
	return u.search.Search(ctx, docs, query)
}

func (u *knowledgeUsecaseImpl) Read(agent entity.Agent, page, name string) (entity.Page, error) {
	if !agent.CanRead() {
		return entity.Page{}, errorlist.ErrCannotRead
	}
	docs, err := u.visible(agent)
	if err != nil {
		return entity.Page{}, err
	}
	i := slices.IndexFunc(docs, func(d entity.Document) bool {
		return page != "" && (d.ID == page || d.Path == page || strings.EqualFold(d.Title, page))
	})
	if i < 0 {
		return entity.Page{}, errorlist.ErrNoSuchPage
	}
	d := docs[i]
	version := sha256.Sum256([]byte(d.Text))
	text := d.Text
	if name != "" {
		if text = section(text, name); text == "" {
			return entity.Page{}, errorlist.ErrNoSuchSection
		}
	}
	return entity.Page{Path: d.Path, Version: hex.EncodeToString(version[:8]), Text: text, Inbox: d.Inbox}, nil
}

// section returns a heading and everything under it.
func section(text, name string) string {
	var out []string
	level := 0
	for _, line := range strings.Split(text, "\n") {
		n := len(line) - len(strings.TrimLeft(line, "#"))
		if n > 0 && strings.HasPrefix(line[n:], " ") {
			if level > 0 && n <= level {
				break
			}
			if level == 0 && strings.EqualFold(strings.TrimSpace(line[n:]), name) {
				level = n
			}
		}
		if level > 0 {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
