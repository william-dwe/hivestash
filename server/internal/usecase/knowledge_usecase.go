package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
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
	// Skills lists the approved skills.
	Skills(ctx context.Context, agent entity.Agent) ([]entity.Skill, error)
	// Skill returns one approved skill by name.
	Skill(ctx context.Context, agent entity.Agent, name string) (entity.Skill, error)
}

type knowledgeUsecaseImpl struct {
	knowledge repository.HivestashDBReader
	search    repository.SearchIndexRepository
	rules     string
	earlier   []string
	approvals repository.SkillApprovalRepository
}

// KnowledgeUsecaseConfig wires a KnowledgeUsecase.
type KnowledgeUsecaseConfig struct {
	HivestashDBReader     repository.HivestashDBReader
	SearchIndexRepository repository.SearchIndexRepository
	Rules                 string // the generic rules every hivestash-db starts with
	// EarlierRules are the hashes of the rules earlier versions started a database with.
	EarlierRules []string
	// SkillApprovals is the owner's list. Nil serves no skill.
	SkillApprovals repository.SkillApprovalRepository
}

// NewKnowledgeUsecase returns the usecase.
func NewKnowledgeUsecase(c KnowledgeUsecaseConfig) KnowledgeUsecase {
	return &knowledgeUsecaseImpl{c.HivestashDBReader, c.SearchIndexRepository, c.Rules, c.EarlierRules, c.SkillApprovals}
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
	hidden, open := map[string]bool{}, map[string]bool{}
	unsure := false
	var out []entity.Document
	for _, d := range all {
		names := hidden
		if !d.Sensitive {
			out = append(out, d)
			names = open
		}
		unsure = unsure || d.Unreadable
		stem := strings.TrimSuffix(filepath.Base(d.Path), ".md")
		for _, n := range append([]string{d.ID, d.Title, stem}, d.Aliases...) {
			names[strings.ToLower(n)] = true
		}
	}
	// While the names of some hidden page are unknown, a name is shown only if an open page has it.
	hides := func(name string) bool {
		name = strings.ToLower(strings.TrimSpace(name))
		return hidden[name] || unsure && !open[name]
	}
	for i := range out {
		out[i].Text = redact(out[i], hidden, hides)
	}
	return out, nil
}

func redact(d entity.Document, hidden map[string]bool, hides func(string) bool) string {
	text := d.Text
	if !d.Inbox {
		text = strings.ReplaceAll(text, "\r\n", "\n") // as pages are parsed
	}
	text = linkRe.ReplaceAllStringFunc(text, func(l string) string {
		if hides(linkRe.FindStringSubmatch(l)[1]) {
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
		names := slices.Collect(maps.Keys(hidden))
		for _, n := range d.Relations {
			if hides(n) {
				names = append(names, n)
			}
		}
		// Longest first, so that a name inside another one does not leave the rest behind.
		slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
		for _, n := range names {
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
	// An untouched copy of earlier rules adds nothing.
	sum := sha256.Sum256([]byte(strings.ReplaceAll(own, "\r\n", "\n")))
	if own == "" || own == u.rules || slices.Contains(u.earlier, hex.EncodeToString(sum[:])) {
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
